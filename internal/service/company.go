package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

type Repository interface {
	GetByID(ctx context.Context, id uuid.UUID) (domain.Company, error)
	Create(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error
	Update(ctx context.Context, c domain.Company, ev domain.OutboxEvent) error
	Delete(ctx context.Context, id uuid.UUID, ev domain.OutboxEvent) error
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

type CreateInput struct {
	Name              string
	Description       string
	AmountOfEmployees int
	Registered        bool
	Type              domain.Type
}

type PatchInput struct {
	Name              *string
	Description       *string
	AmountOfEmployees *int
	Registered        *bool
	Type              *domain.Type
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Company, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Create(ctx context.Context, in CreateInput) (domain.Company, error) {
	c := domain.Company{
		ID:                uuid.New(),
		Name:              in.Name,
		Description:       in.Description,
		AmountOfEmployees: in.AmountOfEmployees,
		Registered:        in.Registered,
		Type:              in.Type,
	}
	if err := c.Validate(); err != nil {
		return domain.Company{}, err
	}

	ev, err := newSnapshotEvent(domain.EventCompanyCreated, c)
	if err != nil {
		return domain.Company{}, err
	}
	if err := s.repo.Create(ctx, c, ev); err != nil {
		return domain.Company{}, err
	}
	return c, nil
}

func (s *Service) Patch(ctx context.Context, id uuid.UUID, in PatchInput) (domain.Company, error) {
	if in.empty() {
		return domain.Company{}, fmt.Errorf("%w: no fields to update", domain.ErrInvalidInput)
	}

	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Company{}, err
	}

	in.applyTo(&c)
	if err := c.Validate(); err != nil {
		return domain.Company{}, err
	}

	ev, err := newSnapshotEvent(domain.EventCompanyUpdated, c)
	if err != nil {
		return domain.Company{}, err
	}
	if err := s.repo.Update(ctx, c, ev); err != nil {
		return domain.Company{}, err
	}
	return c, nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	ev, err := newDeleteEvent(id)
	if err != nil {
		return err
	}
	return s.repo.Delete(ctx, id, ev)
}

func (in PatchInput) empty() bool {
	return in.Name == nil && in.Description == nil && in.AmountOfEmployees == nil &&
		in.Registered == nil && in.Type == nil
}

func (in PatchInput) applyTo(c *domain.Company) {
	if in.Name != nil {
		c.Name = *in.Name
	}
	if in.Description != nil {
		c.Description = *in.Description
	}
	if in.AmountOfEmployees != nil {
		c.AmountOfEmployees = *in.AmountOfEmployees
	}
	if in.Registered != nil {
		c.Registered = *in.Registered
	}
	if in.Type != nil {
		c.Type = *in.Type
	}
}

type companySnapshot struct {
	ID                uuid.UUID   `json:"id"`
	Name              string      `json:"name"`
	Description       string      `json:"description"`
	AmountOfEmployees int         `json:"amount_of_employees"`
	Registered        bool        `json:"registered"`
	Type              domain.Type `json:"type"`
}

func newSnapshotEvent(eventType string, c domain.Company) (domain.OutboxEvent, error) {
	payload, err := json.Marshal(companySnapshot{
		ID:                c.ID,
		Name:              c.Name,
		Description:       c.Description,
		AmountOfEmployees: c.AmountOfEmployees,
		Registered:        c.Registered,
		Type:              c.Type,
	})
	if err != nil {
		return domain.OutboxEvent{}, fmt.Errorf("marshal event payload: %w", err)
	}
	return event(eventType, c.ID, payload), nil
}

func newDeleteEvent(id uuid.UUID) (domain.OutboxEvent, error) {
	payload, err := json.Marshal(map[string]string{"id": id.String()})
	if err != nil {
		return domain.OutboxEvent{}, fmt.Errorf("marshal event payload: %w", err)
	}
	return event(domain.EventCompanyDeleted, id, payload), nil
}

func event(eventType string, aggregateID uuid.UUID, payload []byte) domain.OutboxEvent {
	return domain.OutboxEvent{
		ID:          uuid.New(),
		AggregateID: aggregateID,
		Type:        eventType,
		Payload:     payload,
	}
}
