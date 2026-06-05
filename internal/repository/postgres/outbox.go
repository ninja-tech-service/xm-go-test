package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

// PublishBatch claims up to limit unpublished outbox rows (skipping rows locked
// by other relay instances), hands them to publish, and marks them published —
// all in one transaction. If publish fails the transaction rolls back, leaving
// the rows for a later retry. Returns the number of events published.
func (r *Repository) PublishBatch(
	ctx context.Context,
	limit int,
	publish func(context.Context, []domain.OutboxEvent) error,
) (int, error) {
	var published int

	err := r.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, aggregate_id, event_type, payload, occurred_at
			FROM outbox
			WHERE published_at IS NULL
			ORDER BY occurred_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED`

		rows, err := tx.Query(ctx, q, limit)
		if err != nil {
			return fmt.Errorf("query outbox: %w", err)
		}

		var (
			events []domain.OutboxEvent
			ids    []string
		)
		for rows.Next() {
			var ev domain.OutboxEvent
			if err := rows.Scan(&ev.ID, &ev.AggregateID, &ev.Type, &ev.Payload, &ev.OccurredAt); err != nil {
				rows.Close()
				return fmt.Errorf("scan outbox row: %w", err)
			}
			events = append(events, ev)
			ids = append(ids, ev.ID.String())
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate outbox rows: %w", err)
		}
		if len(events) == 0 {
			return nil
		}

		if err := publish(ctx, events); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx,
			`UPDATE outbox SET published_at = now() WHERE id = ANY($1::uuid[])`, ids,
		); err != nil {
			return fmt.Errorf("mark outbox published: %w", err)
		}

		published = len(events)
		return nil
	})

	return published, err
}
