package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogin_Success(t *testing.T) {
	rec := do(t, testRouter(&mockService{}), http.MethodPost, "/api/v1/auth/login",
		`{"username":"admin","password":"secret"}`)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp loginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.Token)
	assert.Equal(t, "Bearer", resp.TokenType)
	assert.Positive(t, resp.ExpiresIn)

	// The issued token must be accepted by the auth middleware.
	_, err := testTokens.Verify(resp.Token)
	assert.NoError(t, err)
}

func TestLogin_BadCredentials(t *testing.T) {
	rec := do(t, testRouter(&mockService{}), http.MethodPost, "/api/v1/auth/login",
		`{"username":"admin","password":"wrong"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestLogin_MissingFields(t *testing.T) {
	rec := do(t, testRouter(&mockService{}), http.MethodPost, "/api/v1/auth/login",
		`{"username":"admin"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
