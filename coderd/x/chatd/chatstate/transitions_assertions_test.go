package chatstate_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	coderdpubsub "github.com/coder/coder/v2/coderd/pubsub"
	"github.com/coder/coder/v2/coderd/x/chatd/chatprompt"
	"github.com/coder/coder/v2/codersdk"
)

// =============================================================================
// Snapshot baselines and shared assertion helpers used by every matrix
// case. captureBaseline records the chat's snapshot_version and the
// publisher's recorded channel count immediately before a transition
// runs; assertSnapshotBumpedOnce and assertNoMutationOrPublish use the
// baseline to verify either a single snapshot bump and one chat:update
// on success, or zero mutation and zero publishes on failure.
// =============================================================================

// activeHistoryIDs returns the ids of non-deleted history messages
// for the chat in row-id order. Useful for verifying CommitStep,
// EditMessage replacement, and PromoteQueuedMessage head insertion.
func activeHistoryIDs(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID) []int64 {
	t.Helper()
	msgs, err := f.DB.GetChatMessagesByChatID(ctx, database.GetChatMessagesByChatIDParams{
		ChatID: chatID,
	})
	require.NoError(t, err)
	out := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		if !m.Deleted {
			out = append(out, m.ID)
		}
	}
	return out
}

func requireChatMessageByID(ctx context.Context, t *testing.T, f *testFixture, id int64) database.ChatMessage {
	t.Helper()
	msg, err := f.DB.GetChatMessageByID(ctx, id)
	require.NoError(t, err)
	return msg
}

func requireQueuedMessageByID(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, id int64) database.ChatQueuedMessage {
	t.Helper()
	msg, err := f.DB.GetChatQueuedMessageByID(ctx, database.GetChatQueuedMessageByIDParams{
		ID:     id,
		ChatID: chatID,
	})
	require.NoError(t, err)
	return msg
}

func requireQueuedMessageDeleted(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, id int64) {
	t.Helper()
	_, err := f.DB.GetChatQueuedMessageByID(ctx, database.GetChatQueuedMessageByIDParams{
		ID:     id,
		ChatID: chatID,
	})
	require.Error(t, err)
}

func assertFetchedUserMessage(ctx context.Context, t *testing.T, f *testFixture, msg database.ChatMessage) database.ChatMessage {
	t.Helper()
	fetched := requireChatMessageByID(ctx, t, f, msg.ID)
	require.Equal(t, msg.ChatID, fetched.ChatID)
	require.Equal(t, database.ChatMessageRoleUser, fetched.Role)
	require.True(t, fetched.CreatedBy.Valid)
	require.Equal(t, f.User.ID, fetched.CreatedBy.UUID)
	require.True(t, fetched.ModelConfigID.Valid)
	require.Equal(t, f.Model.ID, fetched.ModelConfigID.UUID)
	require.Equal(t, chatprompt.CurrentContentVersion, fetched.ContentVersion)
	return fetched
}

func assertFetchedQueuedMessage(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, queued database.ChatQueuedMessage) database.ChatQueuedMessage {
	t.Helper()
	fetched := requireQueuedMessageByID(ctx, t, f, chatID, queued.ID)
	require.Equal(t, chatID, fetched.ChatID)
	require.Equal(t, f.User.ID, fetched.CreatedBy)
	require.True(t, fetched.ModelConfigID.Valid)
	require.Equal(t, f.Model.ID, fetched.ModelConfigID.UUID)
	require.NotEmpty(t, fetched.Content)
	return fetched
}

func newActiveMessageIDs(base snapshotBaseline, after []int64) []int64 {
	seen := make(map[int64]struct{}, len(base.historyIDs))
	for _, id := range base.historyIDs {
		seen[id] = struct{}{}
	}
	out := make([]int64, 0, len(after))
	for _, id := range after {
		if _, ok := seen[id]; !ok {
			out = append(out, id)
		}
	}
	return out
}

// assertToolResultForCallNoError asserts that msg is a tool-result
// message that resolves a tool call with id wantCallID, is_error=false,
// and that the result JSON matches wantResultJSON. Complements
// assertToolResultForCall in synthetic_cancellation_test.go which
// asserts is_error=true.
func assertToolResultForCallNoError(t *testing.T, msg database.ChatMessage, wantCallID, wantResultJSON string) {
	t.Helper()
	require.Equal(t, database.ChatMessageRoleTool, msg.Role)
	parts, err := chatprompt.ParseContent(msg)
	require.NoError(t, err)
	require.NotEmpty(t, parts)
	var found bool
	for _, p := range parts {
		if p.Type != codersdk.ChatMessagePartTypeToolResult {
			continue
		}
		require.Equal(t, wantCallID, p.ToolCallID, "tool-call id matches")
		require.False(t, p.IsError, "CompleteRequiresAction tool result must not be is_error")
		require.JSONEq(t, wantResultJSON, string(p.Result), "CompleteRequiresAction tool result JSON matches submitted output")
		found = true
	}
	require.True(t, found, "expected at least one tool-result part")
}

// assertChatMessageText asserts that the persisted content of msg
// decodes to a single text part with the supplied body. Used by
// matrix cases that need to verify the actual text submitted via
// SendMessage / EditMessage / CommitStep, or the text that was
// promoted out of the queue into history.
func assertChatMessageText(t *testing.T, msg database.ChatMessage, want string) {
	t.Helper()
	parts, err := chatprompt.ParseContent(msg)
	require.NoError(t, err, "parse chat message content")
	require.Len(t, parts, 1, "expected exactly one content part")
	require.Equal(t, codersdk.ChatMessagePartTypeText, parts[0].Type,
		"expected a text content part")
	require.Equal(t, want, parts[0].Text, "unexpected chat message text")
}

// assertQueuedMessageText asserts that the JSON content of queued
// decodes to a single text part with the supplied body. Used by
// matrix cases that need to verify the body inserted into
// chat_queued_messages via SendMessage.
func assertQueuedMessageText(t *testing.T, queued database.ChatQueuedMessage, want string) {
	t.Helper()
	var parts []codersdk.ChatMessagePart
	require.NoError(t, json.Unmarshal(queued.Content, &parts), "unmarshal queued content")
	require.Len(t, parts, 1, "expected exactly one queued content part")
	require.Equal(t, codersdk.ChatMessagePartTypeText, parts[0].Type,
		"expected a text content part")
	require.Equal(t, want, parts[0].Text, "unexpected queued message text")
}

// assertQueueBodiesInOrder fetches the queued messages for the chat
// in queue order and asserts each row's text body matches the
// supplied bodies. Used by matrix cases that need to verify the
// remaining queue content after a promote / finish-turn /
// finish-interruption.
func assertQueueBodiesInOrder(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, want []string) {
	t.Helper()
	rows, err := f.DB.GetChatQueuedMessagesByPosition(ctx, chatID)
	require.NoError(t, err)
	require.Len(t, rows, len(want), "queue length must match expected bodies")
	for i, r := range rows {
		assertQueuedMessageText(t, r, want[i])
	}
}

// snapshotBaseline records the chat's snapshot_version and the
// publisher's recorded channel count immediately before a transition
// runs. Tests use it to verify either a single snapshot bump and one
// chat:update on success, or zero mutation and zero publishes on
// failure.
type snapshotBaseline struct {
	exists         bool
	chat           database.Chat
	snapshot       int64
	historyVersion int64
	queueVersion   int64
	queueCount     int64
	queueIDs       []int64
	historyIDs     []int64
	channels       int
}

func captureBaseline(ctx context.Context, t *testing.T, f *testFixture, seeded seededChat) snapshotBaseline {
	t.Helper()
	base := snapshotBaseline{
		exists:   seeded.exists,
		channels: len(f.Pub.channels),
	}
	if !seeded.exists {
		return base
	}
	chat, err := f.DB.GetChatByID(ctx, seeded.chatID)
	require.NoError(t, err)
	base.chat = chat
	base.snapshot = chat.SnapshotVersion
	base.historyVersion = chat.HistoryVersion
	base.queueVersion = chat.QueueVersion
	base.queueIDs = queuedIDsByPosition(ctx, t, f, seeded.chatID)
	count, err := f.DB.CountChatQueuedMessages(ctx, seeded.chatID)
	require.NoError(t, err)
	base.queueCount = count
	base.historyIDs = activeHistoryIDs(ctx, t, f, seeded.chatID)
	return base
}

// assertSnapshotBumpedOnce asserts that one Update committed; that is,
// snapshot_version advanced by exactly one and the publisher saw at
// least one chat:update on the per-chat channel after the baseline.
func assertSnapshotBumpedOnce(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, base snapshotBaseline) {
	t.Helper()
	after, err := f.DB.GetChatByID(ctx, chatID)
	require.NoError(t, err)
	require.Equal(t, base.snapshot+1, after.SnapshotVersion, "snapshot_version must bump exactly once")
	channel := coderdpubsub.ChatStateUpdateChannel(chatID)
	found := false
	for _, c := range f.Pub.channels[base.channels:] {
		if c == channel {
			found = true
			break
		}
	}
	require.True(t, found, "expected one chat:update on %s after commit", channel)
}

// assertNoMutationOrPublish asserts a failed transition rolled back
// the automatic snapshot bump and published nothing.
func assertNoMutationOrPublish(ctx context.Context, t *testing.T, f *testFixture, chatID uuid.UUID, base snapshotBaseline) {
	t.Helper()
	require.Equal(t, base.channels, len(f.Pub.channels), "failed transition must not publish")
	if base.exists {
		after, err := f.DB.GetChatByID(ctx, chatID)
		require.NoError(t, err)
		require.Equal(t, base.snapshot, after.SnapshotVersion, "failed transition must not advance snapshot_version")
	}
}
