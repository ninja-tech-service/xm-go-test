//go:build integration

package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ninja-tech-service/xm-go-test/internal/config"
	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

func newTestRepo(t *testing.T) *Repository {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://postgres:postgres@localhost:5432/companies?sslmode=disable"
	}

	pool, err := NewPool(context.Background(), config.PostgresConfig{URL: url, MaxConns: 5})
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	_, err = pool.Exec(context.Background(), "TRUNCATE companies, outbox")
	require.NoError(t, err)

	return NewRepository(pool)
}

func sampleCompany(name string) domain.Company {
	return domain.Company{
		ID:                uuid.New(),
		Name:              name,
		Description:       "a company",
		AmountOfEmployees: 42,
		Registered:        true,
		Type:              domain.TypeCorporations,
	}
}

func eventFor(c domain.Company, typ string) domain.OutboxEvent {
	return domain.OutboxEvent{
		ID:          uuid.New(),
		AggregateID: c.ID,
		Type:        typ,
		Payload:     []byte(`{"id":"` + c.ID.String() + `"}`),
	}
}

func countOutbox(t *testing.T, r *Repository) int {
	t.Helper()
	var n int
	err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM outbox").Scan(&n)
	require.NoError(t, err)
	return n
}

func TestCreateAndGet(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("Acme")

	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	got, err := repo.GetByID(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, c, got)
	assert.Equal(t, 1, countOutbox(t, repo))
}

func TestCreateEmptyDescription(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("NoDesc")
	c.Description = ""

	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	got, err := repo.GetByID(ctx, c.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Description)
}

func TestCreateDuplicateNameConflict(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c1 := sampleCompany("Dup")
	require.NoError(t, repo.Create(ctx, c1, eventFor(c1, domain.EventCompanyCreated)))

	c2 := sampleCompany("Dup")
	err := repo.Create(ctx, c2, eventFor(c2, domain.EventCompanyCreated))
	assert.ErrorIs(t, err, domain.ErrNameConflict)

	// The failed create must roll back its outbox row too.
	assert.Equal(t, 1, countOutbox(t, repo))
}

func TestGetNotFound(t *testing.T) {
	repo := newTestRepo(t)
	_, err := repo.GetByID(context.Background(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestUpdate(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("Before")
	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	c.Name = "After"
	c.AmountOfEmployees = 100
	c.Type = domain.TypeNonProfit
	require.NoError(t, repo.Update(ctx, c, eventFor(c, domain.EventCompanyUpdated)))

	got, err := repo.GetByID(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, "After", got.Name)
	assert.Equal(t, 100, got.AmountOfEmployees)
	assert.Equal(t, domain.TypeNonProfit, got.Type)
	assert.Equal(t, 2, countOutbox(t, repo))
}

func TestUpdateNotFound(t *testing.T) {
	repo := newTestRepo(t)
	c := sampleCompany("Ghost")
	err := repo.Update(context.Background(), c, eventFor(c, domain.EventCompanyUpdated))
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestUpdateDuplicateNameConflict(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	a := sampleCompany("First")
	b := sampleCompany("Second")
	require.NoError(t, repo.Create(ctx, a, eventFor(a, domain.EventCompanyCreated)))
	require.NoError(t, repo.Create(ctx, b, eventFor(b, domain.EventCompanyCreated)))

	b.Name = "First"
	err := repo.Update(ctx, b, eventFor(b, domain.EventCompanyUpdated))
	assert.ErrorIs(t, err, domain.ErrNameConflict)
}

func TestDelete(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	c := sampleCompany("Doomed")
	require.NoError(t, repo.Create(ctx, c, eventFor(c, domain.EventCompanyCreated)))

	require.NoError(t, repo.Delete(ctx, c.ID, eventFor(c, domain.EventCompanyDeleted)))

	_, err := repo.GetByID(ctx, c.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Equal(t, 2, countOutbox(t, repo))
}

func TestDeleteNotFound(t *testing.T) {
	repo := newTestRepo(t)
	c := sampleCompany("Nope")
	err := repo.Delete(context.Background(), c.ID, eventFor(c, domain.EventCompanyDeleted))
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
