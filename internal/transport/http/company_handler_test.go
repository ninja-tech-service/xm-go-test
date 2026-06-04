package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andersoncaylor/xm-companies/internal/domain"
	"github.com/andersoncaylor/xm-companies/internal/service"
)

type mockService struct {
	getFn    func(ctx context.Context, id uuid.UUID) (domain.Company, error)
	createFn func(ctx context.Context, in service.CreateInput) (domain.Company, error)
	patchFn  func(ctx context.Context, id uuid.UUID, in service.PatchInput) (domain.Company, error)
	deleteFn func(ctx context.Context, id uuid.UUID) error
}

func (m *mockService) Get(ctx context.Context, id uuid.UUID) (domain.Company, error) {
	return m.getFn(ctx, id)
}

func (m *mockService) Create(ctx context.Context, in service.CreateInput) (domain.Company, error) {
	return m.createFn(ctx, in)
}

func (m *mockService) Patch(ctx context.Context, id uuid.UUID, in service.PatchInput) (domain.Company, error) {
	return m.patchFn(ctx, id, in)
}

func (m *mockService) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}

func testRouter(svc CompanyService) http.Handler {
	return NewRouter(Deps{
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Companies: svc,
	})
}

func do(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func sampleCompany() domain.Company {
	return domain.Company{
		ID:                uuid.New(),
		Name:              "Acme",
		Description:       "a company",
		AmountOfEmployees: 10,
		Registered:        true,
		Type:              domain.TypeCorporations,
	}
}

func TestCreate_Created(t *testing.T) {
	c := sampleCompany()
	svc := &mockService{createFn: func(context.Context, service.CreateInput) (domain.Company, error) {
		return c, nil
	}}
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies",
		`{"name":"Acme","amount_of_employees":10,"registered":true,"type":"Corporations"}`)

	require.Equal(t, http.StatusCreated, rec.Code)
	var resp companyResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, c.ID.String(), resp.ID)
	assert.Equal(t, "Acme", resp.Name)
}

func TestCreate_InvalidJSON(t *testing.T) {
	svc := &mockService{}
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies", `{not json`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCreate_MissingRequired(t *testing.T) {
	svc := &mockService{}
	// missing name and registered
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies",
		`{"amount_of_employees":10,"type":"Corporations"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCreate_UnknownField(t *testing.T) {
	svc := &mockService{}
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies",
		`{"name":"Acme","amount_of_employees":10,"registered":true,"type":"Corporations","bogus":1}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCreate_NameTooLong(t *testing.T) {
	svc := &mockService{}
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies",
		`{"name":"ThisNameIsWayTooLong","amount_of_employees":10,"registered":true,"type":"Corporations"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCreate_Conflict(t *testing.T) {
	svc := &mockService{createFn: func(context.Context, service.CreateInput) (domain.Company, error) {
		return domain.Company{}, domain.ErrNameConflict
	}}
	rec := do(t, testRouter(svc), http.MethodPost, "/api/v1/companies",
		`{"name":"Acme","amount_of_employees":10,"registered":true,"type":"Corporations"}`)
	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestGet_OK(t *testing.T) {
	c := sampleCompany()
	svc := &mockService{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return c, nil
	}}
	rec := do(t, testRouter(svc), http.MethodGet, "/api/v1/companies/"+c.ID.String(), "")
	require.Equal(t, http.StatusOK, rec.Code)
	var resp companyResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, c.ID.String(), resp.ID)
}

func TestGet_BadUUID(t *testing.T) {
	svc := &mockService{}
	rec := do(t, testRouter(svc), http.MethodGet, "/api/v1/companies/not-a-uuid", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGet_NotFound(t *testing.T) {
	svc := &mockService{getFn: func(context.Context, uuid.UUID) (domain.Company, error) {
		return domain.Company{}, domain.ErrNotFound
	}}
	rec := do(t, testRouter(svc), http.MethodGet, "/api/v1/companies/"+uuid.New().String(), "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestPatch_OK(t *testing.T) {
	c := sampleCompany()
	c.Name = "Renamed"
	svc := &mockService{patchFn: func(context.Context, uuid.UUID, service.PatchInput) (domain.Company, error) {
		return c, nil
	}}
	rec := do(t, testRouter(svc), http.MethodPatch, "/api/v1/companies/"+c.ID.String(), `{"name":"Renamed"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	var resp companyResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "Renamed", resp.Name)
}

func TestPatch_InvalidInput(t *testing.T) {
	svc := &mockService{patchFn: func(context.Context, uuid.UUID, service.PatchInput) (domain.Company, error) {
		return domain.Company{}, domain.ErrInvalidInput
	}}
	rec := do(t, testRouter(svc), http.MethodPatch, "/api/v1/companies/"+uuid.New().String(), `{}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPatch_NameTooLong(t *testing.T) {
	svc := &mockService{}
	rec := do(t, testRouter(svc), http.MethodPatch, "/api/v1/companies/"+uuid.New().String(),
		`{"name":"ThisNameIsWayTooLong"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestDelete_NoContent(t *testing.T) {
	svc := &mockService{deleteFn: func(context.Context, uuid.UUID) error { return nil }}
	rec := do(t, testRouter(svc), http.MethodDelete, "/api/v1/companies/"+uuid.New().String(), "")
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestDelete_NotFound(t *testing.T) {
	svc := &mockService{deleteFn: func(context.Context, uuid.UUID) error { return domain.ErrNotFound }}
	rec := do(t, testRouter(svc), http.MethodDelete, "/api/v1/companies/"+uuid.New().String(), "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
