package chatworker

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"golang.org/x/xerrors"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/coderd/database"
	dbpubsub "github.com/coder/coder/v2/coderd/database/pubsub"
	"github.com/coder/quartz"
)

const (
	defaultAcquisitionInterval   = 30 * time.Second
	defaultAcquisitionBatchSize  = int32(10)
	defaultRunnerSyncInterval    = 15 * time.Second
	defaultHeartbeatInterval     = 9 * time.Second
	defaultHeartbeatCleanupEvery = 30 * time.Second
	defaultHeartbeatStaleSeconds = int32(30)
	defaultStateChannelSize      = 64
)

// Pubsub is the chat worker pubsub dependency.
type Pubsub interface {
	Publish(event string, message []byte) error
	SubscribeWithErr(event string, listener dbpubsub.ListenerWithErr) (func(), error)
}

// TaskStarter starts runner-owned side-effect tasks.
type TaskStarter interface {
	StartGeneration(context.Context, TaskStartInput) error
	StartInterrupt(context.Context, TaskStartInput) error
	StartRequiresActionTimeout(context.Context, TaskStartInput) error
	StartAbandon(context.Context, TaskStartInput) error
}

// TaskStartInput describes one runner task invocation.
type TaskStartInput struct {
	TaskID                   uuid.UUID
	ChatID                   uuid.UUID
	WorkerID                 uuid.UUID
	RunnerID                 uuid.UUID
	HistoryVersion           int64
	GenerationAttempt        int64
	Status                   database.ChatStatus
	RequiresActionDeadlineAt sql.NullTime
}

// Options configures a Worker.
type Options struct {
	WorkerID uuid.UUID

	Store       database.Store
	Pubsub      Pubsub
	Logger      slog.Logger
	Clock       quartz.Clock
	TaskStarter TaskStarter

	AcquisitionInterval        time.Duration
	AcquisitionBatchSize       int32
	RunnerSyncInterval         time.Duration
	HeartbeatInterval          time.Duration
	HeartbeatCleanupInterval   time.Duration
	HeartbeatStaleSeconds      int32
	StateChannelSize           int
	RunnerManagerChannelSize   int
	AcquisitionWakeChannelSize int
}

func (o Options) withDefaults() (Options, error) {
	if o.Store == nil {
		return Options{}, xerrors.New("chatworker: store is required")
	}
	if o.Pubsub == nil {
		return Options{}, xerrors.New("chatworker: pubsub is required")
	}
	if o.TaskStarter == nil {
		return Options{}, xerrors.New("chatworker: task starter is required")
	}
	if o.WorkerID == uuid.Nil {
		return Options{}, xerrors.New("chatworker: worker ID is required")
	}
	if o.Clock == nil {
		o.Clock = quartz.NewReal()
	}
	if o.AcquisitionInterval <= 0 {
		o.AcquisitionInterval = defaultAcquisitionInterval
	}
	if o.AcquisitionBatchSize <= 0 {
		o.AcquisitionBatchSize = defaultAcquisitionBatchSize
	}
	if o.RunnerSyncInterval <= 0 {
		o.RunnerSyncInterval = defaultRunnerSyncInterval
	}
	if o.HeartbeatInterval <= 0 {
		o.HeartbeatInterval = defaultHeartbeatInterval
	}
	if o.HeartbeatCleanupInterval <= 0 {
		o.HeartbeatCleanupInterval = defaultHeartbeatCleanupEvery
	}
	if o.HeartbeatStaleSeconds <= 0 {
		o.HeartbeatStaleSeconds = defaultHeartbeatStaleSeconds
	}
	if o.StateChannelSize <= 0 {
		o.StateChannelSize = defaultStateChannelSize
	}
	if o.RunnerManagerChannelSize <= 0 {
		o.RunnerManagerChannelSize = defaultStateChannelSize
	}
	if o.AcquisitionWakeChannelSize <= 0 {
		o.AcquisitionWakeChannelSize = 1
	}
	return o, nil
}
