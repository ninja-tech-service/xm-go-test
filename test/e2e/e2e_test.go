//go:build integration

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ninja-tech-service/xm-go-test/internal/auth"
	"github.com/ninja-tech-service/xm-go-test/internal/config"
	"github.com/ninja-tech-service/xm-go-test/internal/event"
	"github.com/ninja-tech-service/xm-go-test/internal/repository/postgres"
	"github.com/ninja-tech-service/xm-go-test/internal/service"
	httptransport "github.com/ninja-tech-service/xm-go-test/internal/transport/http"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type harness struct {
	baseURL string
	client  *http.Client
	brokers []string
	topic   string
}

func setup(t *testing.T) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())

	dbURL := env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/companies?sslmode=disable")
	brokers := []string{env("KAFKA_BROKERS", "localhost:9092")}
	topic := env("KAFKA_TOPIC", "companies.events")

	pool, err := postgres.NewPool(ctx, config.PostgresConfig{URL: dbURL, MaxConns: 5})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "TRUNCATE companies, outbox")
	require.NoError(t, err)

	repo := postgres.NewRepository(pool)
	svc := service.NewService(repo)
	tokens := auth.NewTokenManager("e2e-secret", time.Hour, "xm-go-test")
	authn := auth.NewAuthenticator("admin", "admin")

	publisher := event.NewPublisher(brokers, topic)
	relay := event.NewRelay(repo, publisher, 200*time.Millisecond, 100,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	go relay.Run(ctx)

	router := httptransport.NewRouter(httptransport.Deps{
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ready:     repo.Ping,
		Companies: svc,
		Tokens:    tokens,
		Authn:     authn,
	})
	srv := httptest.NewServer(router)

	t.Cleanup(func() {
		cancel()
		srv.Close()
		_ = publisher.Close()
		pool.Close()
	})

	return &harness{baseURL: srv.URL, client: srv.Client(), brokers: brokers, topic: topic}
}

func (h *harness) req(t *testing.T, method, path, token, body string) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = bytes.NewBufferString(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, h.baseURL+path, r)
	require.NoError(t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := h.client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, data
}

func (h *harness) login(t *testing.T) string {
	t.Helper()
	status, data := h.req(t, http.MethodPost, "/api/v1/auth/login", "",
		`{"username":"admin","password":"admin"}`)
	require.Equal(t, http.StatusOK, status)
	var out struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(data, &out))
	require.NotEmpty(t, out.Token)
	return out.Token
}

func TestEndToEnd_CompanyLifecycleAndEvents(t *testing.T) {
	h := setup(t)
	token := h.login(t)

	// Unauthenticated mutation is rejected.
	status, _ := h.req(t, http.MethodPost, "/api/v1/companies", "",
		`{"name":"NoAuthCo","amount_of_employees":1,"registered":true,"type":"Corporations"}`)
	require.Equal(t, http.StatusUnauthorized, status)

	// Create.
	status, data := h.req(t, http.MethodPost, "/api/v1/companies", token,
		`{"name":"E2ECo","description":"hello","amount_of_employees":12,"registered":true,"type":"Corporations"}`)
	require.Equal(t, http.StatusCreated, status)
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(data, &created))
	require.NotEmpty(t, created.ID)
	id := created.ID

	// Get (public).
	status, _ = h.req(t, http.MethodGet, "/api/v1/companies/"+id, "", "")
	require.Equal(t, http.StatusOK, status)

	// Duplicate name => 409.
	status, _ = h.req(t, http.MethodPost, "/api/v1/companies", token,
		`{"name":"E2ECo","amount_of_employees":3,"registered":false,"type":"NonProfit"}`)
	require.Equal(t, http.StatusConflict, status)

	// Partial patch: only employees; name/registered preserved.
	status, data = h.req(t, http.MethodPatch, "/api/v1/companies/"+id, token, `{"amount_of_employees":50}`)
	require.Equal(t, http.StatusOK, status)
	var patched struct {
		Name              string `json:"name"`
		AmountOfEmployees int    `json:"amount_of_employees"`
		Registered        bool   `json:"registered"`
	}
	require.NoError(t, json.Unmarshal(data, &patched))
	assert.Equal(t, "E2ECo", patched.Name)
	assert.Equal(t, 50, patched.AmountOfEmployees)
	assert.True(t, patched.Registered)

	// Delete then confirm gone.
	status, _ = h.req(t, http.MethodDelete, "/api/v1/companies/"+id, token, "")
	require.Equal(t, http.StatusNoContent, status)
	status, _ = h.req(t, http.MethodGet, "/api/v1/companies/"+id, "", "")
	require.Equal(t, http.StatusNotFound, status)

	// All three mutations must surface on Kafka for this company.
	types := h.collectEventTypes(t, id, 3)
	assert.Contains(t, types, "company.created")
	assert.Contains(t, types, "company.updated")
	assert.Contains(t, types, "company.deleted")
}

func (h *harness) collectEventTypes(t *testing.T, companyID string, want int) map[string]bool {
	t.Helper()
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     h.brokers,
		Topic:       h.topic,
		StartOffset: kafka.FirstOffset,
		MaxWait:     200 * time.Millisecond,
	})
	defer func() { _ = reader.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	types := make(map[string]bool)
	for len(types) < want {
		msg, err := reader.ReadMessage(ctx)
		require.NoError(t, err, "timed out collecting kafka events")

		var envelope struct {
			EventType string `json:"event_type"`
			CompanyID string `json:"company_id"`
		}
		require.NoError(t, json.Unmarshal(msg.Value, &envelope))
		if envelope.CompanyID == companyID {
			types[envelope.EventType] = true
		}
	}
	return types
}
