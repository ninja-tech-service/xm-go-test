package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

type mockRepo struct {
	getFn    func(ctx context.Context, id uuid.UUID) (domain.Company, error)
	createFn func(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error
	updateFn func(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error
	deleteFn func(ctx context.Context, id uuid.UUID, ev domain.OutboxEvent) error

	lastCompany domain.Company
	lastEvent   domain.OutboxEvent
	getCalls    int
	createCalls int
	updateCalls int
	deleteCalls int
}

func (m *mockRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Company, error) {
	m.getCalls++
	if m.getFn != nil {
		return m.getFn(ctx, id)
	}
	return domain.Company{}, nil
}

func (m *mockRepo) Create(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error {
	m.createCalls++
	m.lastCompany, m.lastEvent = c, ev
	if m.createFn != nil {
		return m.createFn(ctx, c, ev)
	}
	return nil
}

func (m *mockRepo) Update(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error {
	m.updateCalls++
	m.lastCompany, m.lastEvent = c, ev
	if m.updateFn != nil {
		return m.updateFn(ctx, c, ev)
	}
	return nil
}

func (m *mockRepo) Delete(ctx context.Context, id uuid.UUID, ev domain.OutboxEvent) error {
	m.deleteCalls++
	m.lastEvent = ev
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, ev)
	}
	return nil
}

func validCreateInput() CreateInput {
	return CreateInput{
		Name:              "Acme",
		Description:       "a company",
		AmountOfEmployees: 10,
		Registered:        true,
		Type:              domain.TypeCorporations,
	}
}

func ptr[T any](v T) *T { return &v }

func TestCreate_Success(t *testing.T) {
	repo := &mockRepo{}
	svc := NewService(repo)

	got, err := svc.Create(context.Background(), validCreateInput())
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, got.ID)
	assert.Equal(t, "Acme", got.Name)
	assert.Equal(t, domain.TypeCorporations, got.Type)
	assert.Equal(t, 1, repo.createCalls)

	assert.Equal(t, domain.EventCompanyCreated, repo.lastEvent.Type)
	assert.Equal(t, got.ID, repo.lastEvent.AggregateID)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(repo.lastEvent.Payload, &payload))
	assert.Equal(t, "Acme", payload["name"])
}

func TestCreate_ValidationErrors(t *testing.T) {
	long := ""
	for i := 0; i < 16; i++ {
		long += "x"
	}

	cases := map[string]func(CreateInput) CreateInput{
		"empty name":         func(in CreateInput) CreateInput { in.Name = ""; return in },
		"name too long":      func(in CreateInput) CreateInput { in.Name = long; return in },
		"invalid type":       func(in CreateInput) CreateInput { in.Type = "Bogus"; return in },
		"negative employees": func(in CreateInput) CreateInput { in.AmountOfEmployees = -1; return in },
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &mockRepo{}
			svc := NewService(repo)

			_, err := svc.Create(context.Background(), mutate(validCreateInput()))
			assert.ErrorIs(t, err, domain.ErrInvalidInput)
			assert.Equal(t, 0, repo.createCalls)
		})
	}
}

func TestCreate_RepoConflictPropagates(t *testing.T) {
	repo := &mockRepo{createFn: func(context.Context, domain.Company, domain.OutboxEvent) error {
		return domain.ErrNameConflict
	}}
	svc := NewService(repo)

	_, err := svc.Create(context.Background(), validCreateInput())
	assert.ErrorIs(t, err, domain.ErrNameConflict)
}

func TestGet_Passthrough(t *testing.T) {
	want := domain.Company{ID: uuid.New(), Name: "X", Type: domain.TypeNonProfit}
	repo := &mockRepo{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return want, nil
	}}
	svc := NewService(repo)

	got, err := svc.Get(context.Background(), want.ID)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestPatch_PartialUpdate(t *testing.T) {
	existing := domain.Company{
		ID:                uuid.New(),
		Name:              "Before",
		Description:       "keep me",
		AmountOfEmployees: 5,
		Registered:        true,
		Type:              domain.TypeCorporations,
	}
	repo := &mockRepo{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return existing, nil
	}}
	svc := NewService(repo)

	got, err := svc.Patch(context.Background(), existing.ID, PatchInput{Name: ptr("After")})
	require.NoError(t, err)

	assert.Equal(t, "After", got.Name)
	assert.Equal(t, "keep me", got.Description)
	assert.Equal(t, 5, got.AmountOfEmployees)
	assert.True(t, got.Registered)
	assert.Equal(t, 1, repo.updateCalls)
	assert.Equal(t, domain.EventCompanyUpdated, repo.lastEvent.Type)
}

func TestPatch_ZeroValueDistinctFromOmitted(t *testing.T) {
	existing := domain.Company{ID: uuid.New(), Name: "Acme", Registered: true, AmountOfEmployees: 9, Type: domain.TypeCorporations}
	repo := &mockRepo{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return existing, nil
	}}
	svc := NewService(repo)

	got, err := svc.Patch(context.Background(), existing.ID, PatchInput{
		Registered:        ptr(false),
		AmountOfEmployees: ptr(0),
	})
	require.NoError(t, err)
	assert.False(t, got.Registered)
	assert.Equal(t, 0, got.AmountOfEmployees)
	assert.Equal(t, "Acme", got.Name)
}

func TestPatch_Empty(t *testing.T) {
	repo := &mockRepo{}
	svc := NewService(repo)

	_, err := svc.Patch(context.Background(), uuid.New(), PatchInput{})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
	assert.Equal(t, 0, repo.getCalls)
	assert.Equal(t, 0, repo.updateCalls)
}

func TestPatch_NotFound(t *testing.T) {
	repo := &mockRepo{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return domain.Company{}, domain.ErrNotFound
	}}
	svc := NewService(repo)

	_, err := svc.Patch(context.Background(), uuid.New(), PatchInput{Name: ptr("New")})
	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Equal(t, 0, repo.updateCalls)
}

func TestPatch_InvalidAfterMerge(t *testing.T) {
	existing := domain.Company{ID: uuid.New(), Name: "Acme", Type: domain.TypeCorporations}
	repo := &mockRepo{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return existing, nil
	}}
	svc := NewService(repo)

	_, err := svc.Patch(context.Background(), existing.ID, PatchInput{Type: ptr(domain.Type("Bogus"))})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
	assert.Equal(t, 0, repo.updateCalls)
}

func TestPatch_RepoConflictPropagates(t *testing.T) {
	existing := domain.Company{ID: uuid.New(), Name: "Acme", Type: domain.TypeCorporations}
	repo := &mockRepo{
		getFn: func(context.Context, uuid.UUID) (domain.Company, error) { return existing, nil },
		updateFn: func(context.Context, domain.Company, domain.OutboxEvent) error {
			return domain.ErrNameConflict
		},
	}
	svc := NewService(repo)

	_, err := svc.Patch(context.Background(), existing.ID, PatchInput{Name: ptr("Taken")})
	assert.ErrorIs(t, err, domain.ErrNameConflict)
}

func TestDelete_Success(t *testing.T) {
	id := uuid.New()
	repo := &mockRepo{}
	svc := NewService(repo)

	err := svc.Delete(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, 1, repo.deleteCalls)
	assert.Equal(t, domain.EventCompanyDeleted, repo.lastEvent.Type)
	assert.Equal(t, id, repo.lastEvent.AggregateID)
}

func TestDelete_NotFound(t *testing.T) {
	repo := &mockRepo{deleteFn: func(context.Context, uuid.UUID, domain.OutboxEvent) error {
		return domain.ErrNotFound
	}}
	svc := NewService(repo)

	err := svc.Delete(context.Background(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
