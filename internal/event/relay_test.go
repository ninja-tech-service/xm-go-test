package event

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

type fakeStore struct {
	batches [][]domain.OutboxEvent
	call    int
	err     error
	calls   int
}

func (f *fakeStore) PublishBatch(ctx context.Context, _ int, publish func(context.Context, []domain.OutboxEvent) error) (int, error) {
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	if f.call >= len(f.batches) {
		return 0, nil
	}
	b := f.batches[f.call]
	f.call++
	if err := publish(ctx, b); err != nil {
		return 0, err
	}
	return len(b), nil
}

type fakePublisher struct {
	published []domain.OutboxEvent
	err       error
}

func (p *fakePublisher) Publish(_ context.Context, events []domain.OutboxEvent) error {
	if p.err != nil {
		return p.err
	}
	p.published = append(p.published, events...)
	return nil
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func event(n int) []domain.OutboxEvent {
	out := make([]domain.OutboxEvent, n)
	for i := range out {
		out[i] = domain.OutboxEvent{ID: uuid.New(), AggregateID: uuid.New(), Type: domain.EventCompanyCreated}
	}
	return out
}

func TestDrainPublishesUntilEmpty(t *testing.T) {
	store := &fakeStore{batches: [][]domain.OutboxEvent{event(2), event(1)}}
	pub := &fakePublisher{}
	relay := NewRelay(store, pub, time.Second, 2, quietLogger())

	relay.drain(context.Background())

	assert.Len(t, pub.published, 3)
	// full batch (2) keeps looping; partial batch (1) ends; then it does not over-call.
	assert.Equal(t, 2, store.calls)
}

func TestDrainStopsOnError(t *testing.T) {
	store := &fakeStore{err: errors.New("db down")}
	pub := &fakePublisher{}
	relay := NewRelay(store, pub, time.Second, 10, quietLogger())

	relay.drain(context.Background())

	assert.Equal(t, 1, store.calls)
	assert.Empty(t, pub.published)
}

func TestRunStopsOnContextCancel(t *testing.T) {
	store := &fakeStore{}
	relay := NewRelay(store, &fakePublisher{}, 10*time.Millisecond, 10, quietLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		relay.Run(ctx)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		require.Fail(t, "relay did not stop on context cancel")
	}
}
