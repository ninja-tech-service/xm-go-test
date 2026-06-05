package event

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

type Store interface {
	PublishBatch(ctx context.Context, limit int, publish func(context.Context, []domain.OutboxEvent) error) (int, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, events []domain.OutboxEvent) error
}

type Relay struct {
	store     Store
	publisher EventPublisher
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

func NewRelay(store Store, publisher EventPublisher, interval time.Duration, batchSize int, log *slog.Logger) *Relay {
	return &Relay{
		store:     store,
		publisher: publisher,
		interval:  interval,
		batchSize: batchSize,
		log:       log,
	}
}

func (r *Relay) Run(ctx context.Context) {
	r.log.Info("outbox relay started", slog.Duration("interval", r.interval))
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.log.Info("outbox relay stopped")
			return
		case <-ticker.C:
			r.drain(ctx)
		}
	}
}

// drain publishes batches until the outbox is empty or an error/cancellation occurs.
func (r *Relay) drain(ctx context.Context) {
	for {
		n, err := r.store.PublishBatch(ctx, r.batchSize, r.publisher.Publish)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				r.log.Error("outbox relay batch failed", slog.Any("error", err))
			}
			return
		}
		if n > 0 {
			r.log.Info("published outbox events", slog.Int("count", n))
		}
		if n < r.batchSize {
			return
		}
	}
}
