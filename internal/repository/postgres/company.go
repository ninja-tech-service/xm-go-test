package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

const uniqueViolation = "23505"

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (domain.Company, error) {
	const q = `
		SELECT id, name, description, amount_of_employees, registered, type
		FROM companies WHERE id = $1`

	var (
		c    domain.Company
		desc *string
	)
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&c.ID, &c.Name, &desc, &c.AmountOfEmployees, &c.Registered, &c.Type,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Company{}, domain.ErrNotFound
		}
		return domain.Company{}, fmt.Errorf("get company: %w", err)
	}
	if desc != nil {
		c.Description = *desc
	}
	return c, nil
}

func (r *Repository) Create(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			INSERT INTO companies (id, name, description, amount_of_employees, registered, type)
			VALUES ($1, $2, $3, $4, $5, $6)`

		if _, err := tx.Exec(ctx, q,
			c.ID, c.Name, descriptionArg(c.Description), c.AmountOfEmployees, c.Registered, c.Type,
		); err != nil {
			return mapWriteErr(err)
		}
		return insertOutbox(ctx, tx, ev)
	})
}

func (r *Repository) Update(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			UPDATE companies
			SET name = $2, description = $3, amount_of_employees = $4, registered = $5, type = $6, updated_at = now()
			WHERE id = $1`

		tag, err := tx.Exec(ctx, q,
			c.ID, c.Name, descriptionArg(c.Description), c.AmountOfEmployees, c.Registered, c.Type,
		)
		if err != nil {
			return mapWriteErr(err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return insertOutbox(ctx, tx, ev)
	})
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID, ev domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM companies WHERE id = $1`, id)
		if err != nil {
			return fmt.Errorf("delete company: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return insertOutbox(ctx, tx, ev)
	})
}

func (r *Repository) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func insertOutbox(ctx context.Context, tx pgx.Tx, ev domain.OutboxEvent) error {
	const q = `
		INSERT INTO outbox (id, aggregate_id, event_type, payload)
		VALUES ($1, $2, $3, $4)`

	if _, err := tx.Exec(ctx, q, ev.ID, ev.AggregateID, ev.Type, ev.Payload); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func mapWriteErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return domain.ErrNameConflict
	}
	return fmt.Errorf("write company: %w", err)
}

func descriptionArg(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
