package event

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/ninja-tech-service/xm-go-test/internal/domain"
)

type Publisher struct {
	writer *kafka.Writer
}

func NewPublisher(brokers []string, topic string) *Publisher {
	return &Publisher{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafka.Hash{},
			RequiredAcks:           kafka.RequireAll,
			AllowAutoTopicCreation: true,
		},
	}
}

type message struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	CompanyID  string          `json:"company_id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

func (p *Publisher) Publish(ctx context.Context, events []domain.OutboxEvent) error {
	msgs := make([]kafka.Message, 0, len(events))
	for _, ev := range events {
		value, err := json.Marshal(message{
			EventID:    ev.ID.String(),
			EventType:  ev.Type,
			CompanyID:  ev.AggregateID.String(),
			OccurredAt: ev.OccurredAt,
			Payload:    ev.Payload,
		})
		if err != nil {
			return fmt.Errorf("marshal kafka message: %w", err)
		}
		msgs = append(msgs, kafka.Message{
			Key:   []byte(ev.AggregateID.String()),
			Value: value,
		})
	}

	if err := p.writer.WriteMessages(ctx, msgs...); err != nil {
		return fmt.Errorf("write kafka messages: %w", err)
	}
	return nil
}

func (p *Publisher) Close() error {
	return p.writer.Close()
}
