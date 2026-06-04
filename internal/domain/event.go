package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	EventCompanyCreated = "company.created"
	EventCompanyUpdated = "company.updated"
	EventCompanyDeleted = "company.deleted"
)

// OutboxEvent is a domain event persisted transactionally alongside the
// mutation that produced it, then published to the message broker by the relay.
type OutboxEvent struct {
	ID          uuid.UUID
	AggregateID uuid.UUID
	Type        string
	Payload     []byte
	OccurredAt  time.Time
}
