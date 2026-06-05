//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

func unpublishedCount(t *testing.T, r *Repository) int {
	t.Helper()
	var n int
	err := r.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM outbox WHERE published_at IS NULL").Scan(&n)
	require.NoError(t, err)
	return n
}

func TestPublishBatch_MarksPublished(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("Publishable")
	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	var captured []domain.OutboxEvent
	n, err := repo.PublishBatch(ctx, 10, func(_ context.Context, events []domain.OutboxEvent) error {
		captured = append(captured, events...)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	require.Len(t, captured, 1)
	assert.Equal(t, domain.EventCompanyCreated, captured[0].Type)
	assert.Equal(t, c.ID, captured[0].AggregateID)
	assert.False(t, captured[0].OccurredAt.IsZero())
	assert.Equal(t, 0, unpublishedCount(t, repo))

	// Nothing left to publish.
	n, err = repo.PublishBatch(ctx, 10, func(context.Context, []domain.OutboxEvent) error { return nil })
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestPublishBatch_RollsBackOnPublishError(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("Unsendable")
	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	n, err := repo.PublishBatch(ctx, 10, func(context.Context, []domain.OutboxEvent) error {
		return errors.New("broker unavailable")
	})
	require.Error(t, err)
	assert.Equal(t, 0, n)

	// Publish failed => the row must remain unpublished for a later retry.
	assert.Equal(t, 1, unpublishedCount(t, repo))
}
