package chatstate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/x/chatd/chatstate"
	"github.com/coder/coder/v2/testutil"
)

// =============================================================================
// CreateChat tests.
//
// CreateChat is the only transition that originates from StateN and it
// is not exercised through ChatMachine.Update, so it lives outside
// TestTransitionMatrix_AllCombinations.
// =============================================================================

// TestTransitionCreate_NToR0 verifies that CreateChat lands a fresh
// chat in R0 with snapshot_version 1, the initial user message
// recorded at revision 1, queue_version still 0, and the post-commit
// publish requesting an ownership hint plus a chat:update.
func TestTransitionCreate_NToR0(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	res := createTestChat(t, f)

	require.Equal(t, database.ChatStatusRunning, res.Chat.Status)
	require.False(t, res.Chat.Archived)
	require.Equal(t, int64(1), res.Chat.SnapshotVersion, "snapshot_version starts at 1")
	require.Equal(t, int64(1), res.Chat.HistoryVersion, "history_version set by trigger after initial insert")
	require.Equal(t, int64(0), res.Chat.QueueVersion, "queue_version stays 0 when no queue rows")
	require.Equal(t, int64(0), res.Chat.GenerationAttempt)
	require.NotEmpty(t, res.InitialMessages)
	require.Equal(t, int64(1), res.InitialMessages[0].Revision)
	require.Equal(t, chatstate.StateR0, f.classify(ctx, t, res.Chat.ID))
	require.True(t, f.Pub.hasOwnership(), "newly created chat is runnable and unowned")
	f.Pub.expectChatUpdate(t, res.Chat.ID, 1)
}

// TestCreateChat_RejectsEmptyInitialMessages verifies that CreateChat
// rejects an empty InitialMessages slice with ErrTransitionNotAllowed
// and does not publish anything.
func TestCreateChat_RejectsEmptyInitialMessages(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	_, err := chatstate.CreateChat(ctx, f.DB, f.Pub, chatstate.CreateChatInput{
		OrganizationID:    f.Org.ID,
		OwnerID:           f.User.ID,
		LastModelConfigID: f.Model.ID,
		ClientType:        database.ChatClientTypeApi,
		Title:             "t",
		InitialMessages:   nil,
	})
	require.Error(t, err)
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed)
	require.Empty(t, f.Pub.channels, "rejected create must not publish")
}

// TestCreateChat_RejectsFinalNonUserMessage verifies that CreateChat
// rejects an InitialMessages slice whose final entry is not a user
// message.
func TestCreateChat_RejectsFinalNonUserMessage(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	assistant := userTextMessage("oops", f.User.ID, f.Model.ID)
	assistant.Role = database.ChatMessageRoleAssistant
	_, err := chatstate.CreateChat(ctx, f.DB, f.Pub, chatstate.CreateChatInput{
		OrganizationID:    f.Org.ID,
		OwnerID:           f.User.ID,
		LastModelConfigID: f.Model.ID,
		Title:             "t",
		ClientType:        database.ChatClientTypeApi,
		InitialMessages:   []chatstate.Message{assistant},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed)
}

func TestCreateChat_RejectsNonFinalUserMessage(t *testing.T) {
	t.Parallel()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	_, err := chatstate.CreateChat(ctx, f.DB, f.Pub, chatstate.CreateChatInput{
		OrganizationID:    f.Org.ID,
		OwnerID:           f.User.ID,
		LastModelConfigID: f.Model.ID,
		Title:             "t",
		ClientType:        database.ChatClientTypeApi,
		InitialMessages: []chatstate.Message{
			userTextMessage("context user", f.User.ID, f.Model.ID),
			userTextMessage("final user", f.User.ID, f.Model.ID),
		},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed)
	require.Empty(t, f.Pub.channels, "rejected create must not publish")
}
