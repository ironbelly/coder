package chatstate_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/x/chatd/chatprompt"
	"github.com/coder/coder/v2/coderd/x/chatd/chatstate"
	"github.com/coder/coder/v2/codersdk"
	"github.com/coder/coder/v2/testutil"
)

// =============================================================================
// Matrix harness: spec types, scenario labels, appliers, case runners,
// and the single entry point that walks the production transition
// matrix to confirm every allowed combination has positive coverage
// and every disallowed combination surfaces the right sentinel error.
// =============================================================================

// scenario is a typed, semantic label that distinguishes positive
// matrix cases that share the same (transition, from, want) key.
// Empty scenario is fine when no label is needed. The constants
// below enumerate every label used by matrixCases().
type scenario string

const (
	// scenarioQueue marks SendMessage cases driven by
	// BusyBehaviorQueue.
	scenarioQueue scenario = "queue"
	// scenarioInterrupt marks SendMessage cases driven by
	// BusyBehaviorInterrupt.
	scenarioInterrupt scenario = "interrupt"
	// scenarioMulti marks cases seeded with multiple queued
	// messages so the post-mutation queue stays non-empty.
	scenarioMulti scenario = "multi"
	// scenarioHeadTarget marks multi-queued PromoteQueuedMessage
	// cases that target the queue head. For R1/I1 head-target is
	// reorder-only: no rows are updated, so queue order and
	// queue_version are unchanged. For E1/A1 head-target still
	// pops the head into history.
	scenarioHeadTarget scenario = "head_target"
	// scenarioNonHead marks multi-queued PromoteQueuedMessage cases
	// that target a non-head queued message so the target moves to
	// the head and queue_version advances.
	scenarioNonHead scenario = "non_head"
	// scenarioWithQueue marks ReconcileInvalidState cases seeded
	// with a non-empty queue.
	scenarioWithQueue scenario = "with_queue"
	// scenarioRejectNonDynamicOutstandingToolCall marks the
	// FinishInterruption case that exercises the precondition
	// rejecting outstanding non-dynamic tool calls.
	scenarioRejectNonDynamicOutstandingToolCall scenario = "reject_non_dynamic_outstanding_tool_call"
)

// =============================================================================
// Matrix lookup helpers
// =============================================================================

func transitionAllowed(tr chatstate.Transition, from chatstate.ExecutionState) bool {
	return slices.Contains(chatstate.AllowedExecutionTransitionsFrom(from), tr)
}

// expectedErrorForDisallowed returns the sentinel chatstate package
// returns when a transition is attempted from a state where the
// matrix forbids it. N (missing chat) becomes ErrChatNotFound;
// Invalid becomes ErrInvalidState (except for ReconcileInvalidState
// which is allowed); everything else becomes ErrTransitionNotAllowed.
func expectedErrorForDisallowed(tr chatstate.Transition, from chatstate.ExecutionState) error {
	switch from {
	case chatstate.StateN:
		if tr == chatstate.TransitionCreateChat {
			// CreateChat is not exercised through ChatMachine.Update,
			// so this branch is unused in practice. Returning the
			// not-allowed sentinel keeps the helper total.
			return chatstate.ErrTransitionNotAllowed
		}
		return chatstate.ErrChatNotFound
	case chatstate.StateInvalid:
		if tr == chatstate.TransitionReconcileInvalidState {
			return nil
		}
		return chatstate.ErrInvalidState
	}
	return chatstate.ErrTransitionNotAllowed
}

// =============================================================================
// Transition appliers
//
// Each transition has one default applier that exercises it with
// inputs derived from the seeded chat. Positive case specs reuse these
// appliers unless a case needs a different input shape (for example,
// SendMessage queue versus interrupt from the same source state).
// The disallowed coverage path also uses these defaults.
// =============================================================================

func applySetArchived(t *testing.T, f *testFixture, tx *chatstate.Tx, seeded seededChat, from chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	_ = f
	_ = seeded
	_ = result
	// Archived states unarchive, others archive. For disallowed
	// states the value does not matter; the transition fails first.
	archived := true
	switch from {
	case chatstate.StateXW, chatstate.StateXE0, chatstate.StateXE1:
		archived = false
	}
	_, err := tx.SetArchived(chatstate.SetArchivedInput{Archived: archived})
	return err
}

func applySendMessageQueue(t *testing.T, f *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.sendMessage, err = tx.SendMessage(chatstate.SendMessageInput{
		Message:      userTextMessage("sm-queue", f.User.ID, f.Model.ID),
		BusyBehavior: chatstate.BusyBehaviorQueue,
	})
	return err
}

func applySendMessageInterrupt(t *testing.T, f *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.sendMessage, err = tx.SendMessage(chatstate.SendMessageInput{
		Message:      userTextMessage("sm-interrupt", f.User.ID, f.Model.ID),
		BusyBehavior: chatstate.BusyBehaviorInterrupt,
	})
	return err
}

func applyEditMessage(t *testing.T, f *testFixture, tx *chatstate.Tx, seeded seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	content := mustMarshalParts(t, []codersdk.ChatMessagePart{codersdk.ChatMessageText("edited")})
	var err error
	result.editMessage, err = tx.EditMessage(chatstate.EditMessageInput{
		MessageID: seeded.initialUserMessageID,
		CreatedBy: f.User.ID,
		Content:   content,
	})
	return err
}

func applyDeleteQueuedMessage(t *testing.T, _ *testFixture, tx *chatstate.Tx, seeded seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var targetQueueID int64
	if len(seeded.queuedMessageIDs) > 0 {
		targetQueueID = seeded.queuedMessageIDs[0]
	}
	var err error
	result.deleteQueuedMessage, err = tx.DeleteQueuedMessage(chatstate.DeleteQueuedMessageInput{
		QueuedMessageID: targetQueueID,
	})
	return err
}

func applyPromoteQueuedMessage(t *testing.T, _ *testFixture, tx *chatstate.Tx, seeded seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var targetQueueID int64
	if len(seeded.queuedMessageIDs) > 0 {
		targetQueueID = seeded.queuedMessageIDs[0]
	}
	var err error
	result.promoteQueuedMessage, err = tx.PromoteQueuedMessage(chatstate.PromoteQueuedMessageInput{
		QueuedMessageID: targetQueueID,
	})
	return err
}

func applyInterrupt(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.interrupt, err = tx.Interrupt(chatstate.InterruptInput{Reason: "test"})
	return err
}

func applyCompleteRequiresAction(t *testing.T, f *testFixture, tx *chatstate.Tx, seeded seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var results []chatstate.ToolResultInput
	if seeded.pendingToolCallID != "" {
		results = []chatstate.ToolResultInput{{
			ToolCallID: seeded.pendingToolCallID,
			Output:     json.RawMessage(`{"ok":true}`),
			IsError:    false,
		}}
	}
	var err error
	result.completeRequiresAction, err = tx.CompleteRequiresAction(chatstate.CompleteRequiresActionInput{
		CreatedBy:     f.User.ID,
		ModelConfigID: f.Model.ID,
		Results:       results,
	})
	return err
}

func applyRecordGenerationAttempt(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.recordGenerationAttempt, err = tx.RecordGenerationAttempt(chatstate.RecordGenerationAttemptInput{})
	return err
}

func applyCommitStep(t *testing.T, f *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	assistant := userTextMessage("assistant", f.User.ID, f.Model.ID)
	assistant.Role = database.ChatMessageRoleAssistant
	var err error
	result.commitStep, err = tx.CommitStep(chatstate.CommitStepInput{
		Messages: []chatstate.Message{assistant},
	})
	return err
}

func applyEnterRequiresAction(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.enterRequiresAction, err = tx.EnterRequiresAction(chatstate.EnterRequiresActionInput{})
	return err
}

func applyFinishInterruption(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.finishInterruption, err = tx.FinishInterruption(chatstate.FinishInterruptionInput{})
	return err
}

func applyFinishTurn(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.finishTurn, err = tx.FinishTurn(chatstate.FinishTurnInput{})
	return err
}

func applyFinishError(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.finishError, err = tx.FinishError(chatstate.FinishErrorInput{
		LastError: pqtype.NullRawMessage{
			RawMessage: json.RawMessage(`{"message":"finish-error"}`),
			Valid:      true,
		},
	})
	return err
}

func applyCancelRequiresAction(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.cancelRequiresAction, err = tx.CancelRequiresAction(chatstate.CancelRequiresActionInput{
		Reason: "cancel from test",
	})
	return err
}

func applyReconcileInvalidState(t *testing.T, _ *testFixture, tx *chatstate.Tx, _ seededChat, _ chatstate.ExecutionState, result *transitionCaseResult) error {
	t.Helper()
	var err error
	result.reconcileInvalidState, err = tx.ReconcileInvalidState(chatstate.ReconcileInvalidStateInput{})
	return err
}

// defaultApplier returns the canonical applier for tr. Used by the
// disallowed coverage path where the input shape does not matter
// because the transition fails before the inputs are consumed.
func defaultApplier(tr chatstate.Transition) applierFn {
	switch tr {
	case chatstate.TransitionSetArchived:
		return applySetArchived
	case chatstate.TransitionSendMessage:
		return applySendMessageQueue
	case chatstate.TransitionEditMessage:
		return applyEditMessage
	case chatstate.TransitionDeleteQueuedMessage:
		return applyDeleteQueuedMessage
	case chatstate.TransitionPromoteQueuedMessage:
		return applyPromoteQueuedMessage
	case chatstate.TransitionInterrupt:
		return applyInterrupt
	case chatstate.TransitionCompleteRequiresAction:
		return applyCompleteRequiresAction
	case chatstate.TransitionRecordGenerationAttempt:
		return applyRecordGenerationAttempt
	case chatstate.TransitionCommitStep:
		return applyCommitStep
	case chatstate.TransitionEnterRequiresAction:
		return applyEnterRequiresAction
	case chatstate.TransitionFinishInterruption:
		return applyFinishInterruption
	case chatstate.TransitionFinishTurn:
		return applyFinishTurn
	case chatstate.TransitionFinishError:
		return applyFinishError
	case chatstate.TransitionCancelRequiresAction:
		return applyCancelRequiresAction
	case chatstate.TransitionReconcileInvalidState:
		return applyReconcileInvalidState
	}
	return nil
}

// mustMarshalParts is a tiny test helper that fails the test on
// marshal error rather than forcing every call site to handle it.
func mustMarshalParts(t *testing.T, parts []codersdk.ChatMessagePart) pqtype.NullRawMessage {
	t.Helper()
	raw, err := chatprompt.MarshalParts(parts)
	require.NoError(t, err)
	return raw
}

// =============================================================================
// Case-level transition matrix spec.
//
// Each entry in matrixCases is one positive (transition, from, want)
// triple. The coverage key is (transition, from, want); scenario is a
// readability-and-semantic suffix for the subtest name that
// distinguishes multiple cases sharing the same coverage key.
// Disallowed combinations are enumerated separately from
// AllowedExecutionTransitionsFrom and AllowedExecutionTransitionOutputs.
// =============================================================================

type transitionCaseResult struct {
	sendMessage             chatstate.SendMessageResult
	editMessage             chatstate.EditMessageResult
	deleteQueuedMessage     chatstate.DeleteQueuedMessageResult
	promoteQueuedMessage    chatstate.PromoteQueuedMessageResult
	interrupt               chatstate.InterruptResult
	completeRequiresAction  chatstate.CompleteRequiresActionResult
	recordGenerationAttempt chatstate.RecordGenerationAttemptResult
	commitStep              chatstate.CommitStepResult
	enterRequiresAction     chatstate.EnterRequiresActionResult
	finishInterruption      chatstate.FinishInterruptionResult
	finishTurn              chatstate.FinishTurnResult
	finishError             chatstate.FinishErrorResult
	cancelRequiresAction    chatstate.CancelRequiresActionResult
	reconcileInvalidState   chatstate.ReconcileInvalidStateResult
}

type applierFn func(t *testing.T, f *testFixture, tx *chatstate.Tx, seeded seededChat, from chatstate.ExecutionState, result *transitionCaseResult) error

type assertFn func(ctx context.Context, t *testing.T, f *testFixture, seeded seededChat, base snapshotBaseline, result transitionCaseResult)

// seederFn produces a seededChat for a case. Cases that omit a custom
// seeder use seedState by default. Custom seeders are required when
// the case needs more than one queued message, an Invalid chat with a
// non-empty queue, or a transition that needs a fresh A0/A1 seed.
type seederFn func(t *testing.T, f *testFixture, from chatstate.ExecutionState) seededChat

type transitionCaseSpec struct {
	transition chatstate.Transition
	from       chatstate.ExecutionState
	want       chatstate.ExecutionState
	// scenario is a semantic label appended to the subtest name
	// when the same (transition, from, want) key needs to run more
	// than once. It is not part of the coverage key but is part of
	// the duplicate-detection key.
	scenario scenario

	seed          seederFn
	apply         applierFn
	assert        assertFn
	assertFailure func(ctx context.Context, t *testing.T, f *testFixture, seeded seededChat, base snapshotBaseline, err error)
}

// caseKey is the unit of coverage for positive cases. scenario is
// intentionally not part of the key so cases with different scenarios
// can still satisfy the same coverage cell.
type caseKey struct {
	transition chatstate.Transition
	from       chatstate.ExecutionState
	want       chatstate.ExecutionState
}

// fullCaseKey extends caseKey with scenario. Used for duplicate
// detection: two cases must not share the same full key.
type fullCaseKey struct {
	transition chatstate.Transition
	from       chatstate.ExecutionState
	want       chatstate.ExecutionState
	scenario   scenario
}

// queueShape selects the seed variant for transition case builders.
// A typed enum is used instead of a bool to avoid the revive
// flag-parameter rule and to make call sites self-documenting.
type queueShape int

const (
	// queueShapeDefault routes through seedState, which produces the
	// canonical single-queued seed for queue-bearing states and the
	// empty queue for non-queue states.
	queueShapeDefault queueShape = iota
	// queueShapeMulti routes through seedStateMultiQueued (or
	// seedInvalidWithQueue for ReconcileInvalidState) so the
	// post-mutation queue can remain non-empty.
	queueShapeMulti
)

func (s queueShape) isMulti() bool { return s == queueShapeMulti }

func (s transitionCaseSpec) key() caseKey {
	return caseKey{transition: s.transition, from: s.from, want: s.want}
}

func (s transitionCaseSpec) fullKey() fullCaseKey {
	return fullCaseKey{
		transition: s.transition,
		from:       s.from,
		want:       s.want,
		scenario:   s.scenario,
	}
}

func (s transitionCaseSpec) subtestName() string {
	name := fmt.Sprintf("%s/%s_to_%s", s.transition, s.from, s.want)
	if s.scenario != "" {
		name += "/" + string(s.scenario)
	}
	return name
}

// disallowedCaseKey is the unit of coverage for negative cases.
type disallowedCaseKey struct {
	transition chatstate.Transition
	from       chatstate.ExecutionState
}

// remainingExcluding returns ids with the entry at exclude removed.
// The order of the surviving entries is preserved.
func remainingExcluding(ids []int64, exclude int) []int64 {
	out := make([]int64, 0, len(ids))
	for i, id := range ids {
		if i == exclude {
			continue
		}
		out = append(out, id)
	}
	return out
}

// remainingBodiesExcluding returns bodies with the entry at exclude
// removed. The order of the surviving entries is preserved.
func remainingBodiesExcluding(bodies []string, exclude int) []string {
	out := make([]string, 0, len(bodies))
	for i, b := range bodies {
		if i == exclude {
			continue
		}
		out = append(out, b)
	}
	return out
}

// =============================================================================
// Test runner
// =============================================================================

// runPositiveCase seeds the chat, runs the transition, and asserts the
// post-state plus case-specific effects.
func runPositiveCase(t *testing.T, spec transitionCaseSpec) {
	t.Helper()
	require.NotNil(t, spec.apply, "case %s missing apply", spec.subtestName())
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)

	seeder := spec.seed
	if seeder == nil {
		seeder = seedState
	}
	seeded := seeder(t, f, spec.from)
	if seeded.exists {
		require.Equal(t, spec.from, f.classify(ctx, t, seeded.chatID),
			"seed must land in %s", spec.from)
	}
	base := captureBaseline(ctx, t, f, seeded)

	m := chatstate.NewChatMachine(f.DB, f.Pub, seeded.chatID, chatstate.Options{})
	var result transitionCaseResult
	err := m.Update(ctx, func(tx *chatstate.Tx) error {
		return spec.apply(t, f, tx, seeded, spec.from, &result)
	})
	if spec.assertFailure != nil {
		spec.assertFailure(ctx, t, f, seeded, base, err)
		return
	}
	require.NoError(t, err, "%s from %s must succeed", spec.transition, spec.from)
	assertSnapshotBumpedOnce(ctx, t, f, seeded.chatID, base)
	require.Equal(t, spec.want, f.classify(ctx, t, seeded.chatID),
		"%s: %s -> %s", spec.transition, spec.from, spec.want)
	if spec.assert != nil {
		spec.assert(ctx, t, f, seeded, base, result)
	}
}

// runDisallowedCase seeds the chat, runs the transition with default
// inputs, and asserts that the chatstate package surfaces the right
// sentinel error and rolled the snapshot bump back.
func runDisallowedCase(t *testing.T, tr chatstate.Transition, from chatstate.ExecutionState) {
	t.Helper()
	f := newTestFixture(t)
	ctx := testutil.Context(t, testutil.WaitShort)
	seeded := seedState(t, f, from)
	if seeded.exists {
		require.Equal(t, from, f.classify(ctx, t, seeded.chatID),
			"disallowed seed must land in %s", from)
	}
	base := captureBaseline(ctx, t, f, seeded)

	applier := defaultApplier(tr)
	require.NotNil(t, applier, "no default applier for transition %s", tr)
	m := chatstate.NewChatMachine(f.DB, f.Pub, seeded.chatID, chatstate.Options{})
	var result transitionCaseResult
	err := m.Update(ctx, func(tx *chatstate.Tx) error {
		return applier(t, f, tx, seeded, from, &result)
	})

	if tr == chatstate.TransitionReconcileInvalidState && from != chatstate.StateN {
		// ReconcileInvalidState does not use requireFromAllowed.
		// It hits loadState successfully, sees the state is not
		// Invalid, and returns a TransitionError directly.
		require.Error(t, err)
		var te *chatstate.TransitionError
		require.ErrorAs(t, err, &te,
			"reconcile from non-invalid state must return TransitionError")
		require.Equal(t, chatstate.TransitionReconcileInvalidState, te.Transition)
		require.ErrorIs(t, err, chatstate.ErrTransitionNotAllowed)
		assertNoMutationOrPublish(ctx, t, f, seeded.chatID, base)
		return
	}

	expectErr := expectedErrorForDisallowed(tr, from)
	require.Error(t, err)
	require.ErrorIs(t, err, expectErr)
	assertNoMutationOrPublish(ctx, t, f, seeded.chatID, base)
}

// TestTransitionMatrix_AllCombinations is the single entry point for
// the case-level transition matrix coverage. Each positive case in
// matrixCases() is one (transition, from, want) triple with a focused
// effect assertion. Disallowed combinations are enumerated from
// transition.go to confirm every non-CreateChat (transition, from)
// pair outside the allowed set surfaces the right sentinel error.
//
// After all parallel subtests complete the test verifies that the
// positive coverage matches AllowedExecutionTransitionOutputs (no
// missing key, no unexpected key) and that every disallowed
// (transition, from) pair was exercised exactly once.
//
// Input-specific rejection tests live in TestTransitionInputValidation
// and are intentionally not part of this matrix entry point so the
// matrix focus stays on positive cases and generated disallowed cases.
func TestTransitionMatrix_AllCombinations(t *testing.T) {
	t.Parallel()

	cases := matrixCases()

	// Detect duplicate full keys and duplicate subtest names. The
	// coverage key intentionally ignores scenario, so two cases may
	// share the same (transition, from, want) only when their
	// scenarios differ.
	seenFullKeys := make(map[fullCaseKey]string, len(cases))
	seenNames := make(map[string]struct{}, len(cases))
	for _, tc := range cases {
		full := tc.fullKey()
		name := tc.subtestName()
		if prev, ok := seenFullKeys[full]; ok {
			t.Fatalf("duplicate matrix case %+v: previous %s, new %s", full, prev, name)
		}
		seenFullKeys[full] = name
		if _, ok := seenNames[name]; ok {
			t.Fatalf("duplicate matrix subtest name %s", name)
		}
		seenNames[name] = struct{}{}
	}

	// Build the expected positive set from the matrix in
	// transition.go. CreateChat is intentionally excluded because
	// it is not exercised via ChatMachine.Update.
	expectedPositive := make(map[caseKey]struct{})
	for _, from := range chatstate.AllExecutionStates {
		for _, tr := range chatstate.AllowedExecutionTransitionsFrom(from) {
			if tr == chatstate.TransitionCreateChat {
				continue
			}
			for _, to := range chatstate.AllowedExecutionTransitionOutputs(from, tr) {
				expectedPositive[caseKey{transition: tr, from: from, want: to}] = struct{}{}
			}
		}
	}

	// Build the expected disallowed set: for each non-CreateChat
	// transition, every state where the transition is not allowed.
	expectedDisallowed := make(map[disallowedCaseKey]struct{})
	for _, tr := range chatstate.AllExecutionTransitions {
		if tr == chatstate.TransitionCreateChat {
			continue
		}
		for _, from := range chatstate.AllExecutionStates {
			if transitionAllowed(tr, from) {
				continue
			}
			expectedDisallowed[disallowedCaseKey{transition: tr, from: from}] = struct{}{}
		}
	}

	// Validate that every case in matrixCases describes a
	// (transition, from, want) combination that the matrix actually
	// admits. This guards against typos in matrixCases wiring up
	// nonsense cases that happen to compile.
	for _, tc := range cases {
		if tc.assertFailure != nil {
			continue
		}
		key := tc.key()
		_, ok := expectedPositive[key]
		require.True(t, ok,
			"case %s is not in the allowed (transition, from, want) set", tc.subtestName())
	}

	// actualPositive and actualDisallowed are mutated under mu from
	// parallel subtests. The final comparison runs in t.Cleanup,
	// which fires only after every parallel child finishes.
	var mu sync.Mutex
	actualPositive := make(map[caseKey]struct{}, len(expectedPositive))
	actualDisallowed := make(map[disallowedCaseKey]struct{}, len(expectedDisallowed))

	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for k := range expectedPositive {
			if _, ok := actualPositive[k]; !ok {
				t.Errorf("matrix coverage: missing positive case %+v", k)
			}
		}
		for k := range actualPositive {
			if _, ok := expectedPositive[k]; !ok {
				t.Errorf("matrix coverage: unexpected positive case %+v", k)
			}
		}
		for k := range expectedDisallowed {
			if _, ok := actualDisallowed[k]; !ok {
				t.Errorf("matrix coverage: missing disallowed case %+v", k)
			}
		}
		for k := range actualDisallowed {
			if _, ok := expectedDisallowed[k]; !ok {
				t.Errorf("matrix coverage: unexpected disallowed case %+v", k)
			}
		}
	})

	// Positive cases: one parallel subtest per case.
	t.Run("positive", func(t *testing.T) {
		t.Parallel()
		for _, tc := range cases {
			tc := tc
			t.Run(tc.subtestName(), func(t *testing.T) {
				t.Parallel()
				if tc.assertFailure == nil {
					mu.Lock()
					actualPositive[tc.key()] = struct{}{}
					mu.Unlock()
				}
				runPositiveCase(t, tc)
			})
		}
	})

	// Negative cases: one parallel subtest per (transition, from)
	// pair where the transition is not allowed. Iterate over
	// transitions in canonical order, and within each transition
	// iterate states in canonical AllExecutionStates order, so
	// subtest names are stable.
	t.Run("disallowed", func(t *testing.T) {
		t.Parallel()
		// Sort disallowed keys for deterministic subtest names.
		// AllExecutionTransitions and AllExecutionStates are
		// already canonical, so iterate in their order.
		for _, tr := range chatstate.AllExecutionTransitions {
			tr := tr
			if tr == chatstate.TransitionCreateChat {
				continue
			}
			t.Run(string(tr), func(t *testing.T) {
				t.Parallel()
				for _, from := range chatstate.AllExecutionStates {
					from := from
					if transitionAllowed(tr, from) {
						continue
					}
					t.Run(string(from), func(t *testing.T) {
						t.Parallel()
						mu.Lock()
						actualDisallowed[disallowedCaseKey{transition: tr, from: from}] = struct{}{}
						mu.Unlock()
						runDisallowedCase(t, tr, from)
					})
				}
			})
		}
	})
}
