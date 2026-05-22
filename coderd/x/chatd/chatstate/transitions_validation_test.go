package chatstate_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/x/chatd/chatprompt"
	"github.com/coder/coder/v2/coderd/x/chatd/chatstate"
	"github.com/coder/coder/v2/codersdk"
	"github.com/coder/coder/v2/testutil"
)

// =============================================================================
// Input-specific rejection cases.
//
// These tests cover the same matrix rows as TestTransitionMatrix_AllCombinations
// but exercise legal source states with invalid transition inputs. They are
// intentionally outside the matrix entry point so the matrix focus stays on
// positive cases and generated disallowed cases.
// =============================================================================

type setArchivedWrongDirectionCase struct {
	from        chatstate.ExecutionState
	wantArchive bool
	label       string
}

func setArchivedWrongDirectionCases() []setArchivedWrongDirectionCase {
	return []setArchivedWrongDirectionCase{
		// Non-archived states with archived=false: no-op.
		{from: chatstate.StateW, wantArchive: false, label: "W_to_W"},
		{from: chatstate.StateE0, wantArchive: false, label: "E0_to_E0"},
		{from: chatstate.StateE1, wantArchive: false, label: "E1_to_E1"},
		// Archived states with archived=true: no-op.
		{from: chatstate.StateXW, wantArchive: true, label: "XW_to_XW"},
		{from: chatstate.StateXE0, wantArchive: true, label: "XE0_to_XE0"},
		{from: chatstate.StateXE1, wantArchive: true, label: "XE1_to_XE1"},
	}
}

var invalidBusyBehaviors = []chatstate.BusyBehavior{
	chatstate.BusyBehavior(""),
	chatstate.BusyBehavior("not-a-real-mode"),
}

func runSetArchivedWrongDirectionCase(t *testing.T, tc setArchivedWrongDirectionCase) {
	t.Helper()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	seeded := seedState(t, f, tc.from)
	require.Equal(t, tc.from, f.classify(ctx, t, seeded.chatID))

	base := captureBaseline(ctx, t, f, seeded)

	m := chatstate.NewChatMachine(f.DB, f.Pub, seeded.chatID, chatstate.Options{})
	err := m.Update(ctx, func(tx *chatstate.Tx) error {
		_, serr := tx.SetArchived(chatstate.SetArchivedInput{Archived: tc.wantArchive})
		return serr
	})
	require.Error(t, err, "SetArchived must reject when Archived matches the current value")
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed,
		"SetArchived must wrap ErrTransitionNotAllowed")
	var te *chatstate.TransitionError
	require.ErrorAs(t, err, &te,
		"SetArchived must return a typed TransitionError")
	require.Equal(t, chatstate.TransitionSetArchived, te.Transition)
	require.Equal(t, tc.from, te.From, "TransitionError records the loaded from-state")

	require.Equal(t, tc.from, f.classify(ctx, t, seeded.chatID),
		"rejected SetArchived must leave the chat in the same state")
	assertNoMutationOrPublish(ctx, t, f, seeded.chatID, base)
}

func runInvalidBusyBehaviorCase(t *testing.T, from chatstate.ExecutionState, bb chatstate.BusyBehavior) {
	t.Helper()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	seeded := seedState(t, f, from)
	require.Equal(t, from, f.classify(ctx, t, seeded.chatID),
		"seed must land in %s", from)
	base := captureBaseline(ctx, t, f, seeded)

	m := chatstate.NewChatMachine(f.DB, f.Pub, seeded.chatID, chatstate.Options{})
	err := m.Update(ctx, func(tx *chatstate.Tx) error {
		_, serr := tx.SendMessage(chatstate.SendMessageInput{
			Message:      userTextMessage("invalid-bb", f.User.ID, f.Model.ID),
			BusyBehavior: bb,
		})
		return serr
	})
	require.Error(t, err, "SendMessage must reject invalid BusyBehavior")
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed,
		"SendMessage rejection must wrap ErrTransitionNotAllowed")
	var te *chatstate.TransitionError
	require.ErrorAs(t, err, &te,
		"SendMessage must return a typed TransitionError")
	require.Equal(t, chatstate.TransitionSendMessage, te.Transition)
	require.Equal(t, from, te.From,
		"TransitionError records the source state")

	require.Equal(t, from, f.classify(ctx, t, seeded.chatID),
		"rejected SendMessage must leave the chat in the same state")
	assertNoMutationOrPublish(ctx, t, f, seeded.chatID, base)
}

type completeRequiresActionRejectCase struct {
	name    string
	results func(seeded seededChat) []chatstate.ToolResultInput
}

func completeRequiresActionRejectCases() []completeRequiresActionRejectCase {
	valid := func(id string) chatstate.ToolResultInput {
		return chatstate.ToolResultInput{
			ToolCallID: id,
			Output:     json.RawMessage(`{"ok":true}`),
		}
	}
	return []completeRequiresActionRejectCase{
		{
			name:    "missing_required_tool_result",
			results: func(seeded seededChat) []chatstate.ToolResultInput { return nil },
		},
		{
			name: "extra_tool_result",
			results: func(seeded seededChat) []chatstate.ToolResultInput {
				return []chatstate.ToolResultInput{valid(seeded.pendingToolCallID), valid("call_extra")}
			},
		},
		{
			name: "duplicate_tool_call_id",
			results: func(seeded seededChat) []chatstate.ToolResultInput {
				return []chatstate.ToolResultInput{valid(seeded.pendingToolCallID), valid(seeded.pendingToolCallID)}
			},
		},
		{
			name: "mismatched_tool_call_id",
			results: func(seeded seededChat) []chatstate.ToolResultInput {
				return []chatstate.ToolResultInput{valid("call_mismatch")}
			},
		},
		{
			name: "invalid_json_output",
			results: func(seeded seededChat) []chatstate.ToolResultInput {
				return []chatstate.ToolResultInput{{ToolCallID: seeded.pendingToolCallID, Output: json.RawMessage(`{`)}}
			},
		},
	}
}

func runCompleteRequiresActionRejectCase(t *testing.T, tc completeRequiresActionRejectCase) {
	t.Helper()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	seeded := seedAOrA1(t, f, 0, "reject_complete_requires_action")
	require.Equal(t, chatstate.StateA0, f.classify(ctx, t, seeded.chatID))
	base := captureBaseline(ctx, t, f, seeded)

	m := chatstate.NewChatMachine(f.DB, f.Pub, seeded.chatID, chatstate.Options{})
	err := m.Update(ctx, func(tx *chatstate.Tx) error {
		_, cerr := tx.CompleteRequiresAction(chatstate.CompleteRequiresActionInput{
			CreatedBy:     f.User.ID,
			ModelConfigID: f.Model.ID,
			Results:       tc.results(seeded),
		})
		return cerr
	})
	require.Error(t, err)
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed)
	var te *chatstate.TransitionError
	require.ErrorAs(t, err, &te)
	require.Equal(t, chatstate.TransitionCompleteRequiresAction, te.Transition)
	require.Equal(t, chatstate.StateA0, te.From)
	assertNoMutationOrPublish(ctx, t, f, seeded.chatID, base)
}

// TestTransitionInputValidation groups every input-specific rejection
// test. The matrix coverage entry point in
// TestTransitionMatrix_AllCombinations intentionally focuses on
// positive cases and generated disallowed cases; rejection cases that
// exercise legal matrix rows with invalid inputs live here so the
// matrix entry point stays focused.
func TestTransitionInputValidation(t *testing.T) {
	t.Parallel()

	t.Run("SetArchived_wrong_direction", func(t *testing.T) {
		t.Parallel()
		for _, tc := range setArchivedWrongDirectionCases() {
			tc := tc
			t.Run(tc.label, func(t *testing.T) {
				t.Parallel()
				runSetArchivedWrongDirectionCase(t, tc)
			})
		}
	})

	t.Run("SendMessage_invalid_busy_behavior", func(t *testing.T) {
		t.Parallel()
		for _, from := range chatstate.AllowedInputStates(chatstate.TransitionSendMessage) {
			from := from
			for _, bb := range invalidBusyBehaviors {
				bb := bb
				label := from.String() + "/" + string(bb)
				if bb == "" {
					label = from.String() + "/empty"
				}
				t.Run(label, func(t *testing.T) {
					t.Parallel()
					runInvalidBusyBehaviorCase(t, from, bb)
				})
			}
		}
	})

	t.Run("CompleteRequiresAction_invalid_results", func(t *testing.T) {
		t.Parallel()
		for _, tc := range completeRequiresActionRejectCases() {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				runCompleteRequiresActionRejectCase(t, tc)
			})
		}
	})
}

// TestSendMessageQueueCapRejectsQueueAppend seeds a chat with the
// maximum queued messages and asserts that the next SendMessage in
// a queue-appending state returns chatstate.ErrMessageQueueFull and
// rolls back without persisting another queued row.
func TestSendMessageQueueCapRejectsQueueAppend(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	created := createTestChat(t, f)
	m := chatstate.NewChatMachine(f.DB, f.Pub, created.Chat.ID, chatstate.Options{})

	// createTestChat lands the chat in R0; SendMessage in R0 with
	// BusyBehaviorQueue queues. Fill the queue to MaxQueueSize.
	for i := 0; i < chatstate.MaxQueueSize; i++ {
		sendQueuedMessage(t, f, m, "filler")
	}
	count, err := f.DB.CountChatQueuedMessages(ctx, created.Chat.ID)
	require.NoError(t, err)
	require.EqualValues(t, chatstate.MaxQueueSize, count)
	chatBefore := f.readChat(ctx, t, created.Chat.ID)

	// The next queue append must fail with ErrMessageQueueFull and a
	// typed wrapper that exposes the cap.
	err = m.Update(ctx, func(tx *chatstate.Tx) error {
		_, serr := tx.SendMessage(chatstate.SendMessageInput{
			Message:      userTextMessage("overflow", f.User.ID, f.Model.ID),
			BusyBehavior: chatstate.BusyBehaviorQueue,
		})
		return serr
	})
	require.Error(t, err)
	require.ErrorIs(t, err, chatstate.ErrMessageQueueFull,
		"queue-append over the cap returns ErrMessageQueueFull")
	var typed *chatstate.MessageQueueFullError
	require.ErrorAs(t, err, &typed, "ErrMessageQueueFull is carried as a typed error")
	require.EqualValues(t, chatstate.MaxQueueSize, typed.Max)

	// The transaction rolled back: queue size, snapshot version,
	// and queue version are unchanged.
	countAfter, err := f.DB.CountChatQueuedMessages(ctx, created.Chat.ID)
	require.NoError(t, err)
	require.EqualValues(t, chatstate.MaxQueueSize, countAfter,
		"queue size must not change when the cap rejects the append")
	chatAfter := f.readChat(ctx, t, created.Chat.ID)
	require.Equal(t, chatBefore.SnapshotVersion, chatAfter.SnapshotVersion,
		"failed queue append must not bump snapshot_version")
	require.Equal(t, chatBefore.QueueVersion, chatAfter.QueueVersion,
		"failed queue append must not bump queue_version")
}

// TestEditMessageNonUserReturnsSentinel asserts that editing a
// non-user message returns chatstate.ErrEditedMessageNotUser via
// the TransitionError cause chain, and still matches the generic
// transition sentinel.
func TestEditMessageNonUserReturnsSentinel(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	created := createTestChat(t, f)
	m := chatstate.NewChatMachine(f.DB, f.Pub, created.Chat.ID, chatstate.Options{})

	// Insert an assistant message via CommitStep so we have a
	// non-user message to target.
	var assistantID int64
	require.NoError(t, m.Update(ctx, func(tx *chatstate.Tx) error {
		assistant := userTextMessage("assistant", f.User.ID, f.Model.ID)
		assistant.Role = database.ChatMessageRoleAssistant
		step, err := tx.CommitStep(chatstate.CommitStepInput{
			Messages: []chatstate.Message{assistant},
		})
		if err != nil {
			return err
		}
		require.Len(t, step.InsertedMessages, 1)
		assistantID = step.InsertedMessages[0].ID
		return nil
	}))

	rawContent, err := chatprompt.MarshalParts([]codersdk.ChatMessagePart{
		codersdk.ChatMessageText("new content"),
	})
	require.NoError(t, err)

	editErr := m.Update(ctx, func(tx *chatstate.Tx) error {
		_, eerr := tx.EditMessage(chatstate.EditMessageInput{
			MessageID: assistantID,
			CreatedBy: f.User.ID,
			Content:   rawContent,
		})
		return eerr
	})
	require.Error(t, editErr)
	require.ErrorIs(t, editErr, chatstate.ErrEditedMessageNotUser,
		"non-user edit returns ErrEditedMessageNotUser via TransitionError cause")
	require.ErrorIs(t, editErr, chatstate.ErrTransitionNotAllowed,
		"ErrEditedMessageNotUser still matches the generic transition sentinel")
}
