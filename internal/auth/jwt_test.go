package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAndVerify(t *testing.T) {
	m := NewTokenManager("secret", time.Hour, "xm-companies")

	token, err := m.Generate("admin", time.Now())
	require.NoError(t, err)

	claims, err := m.Verify(token)
	require.NoError(t, err)
	assert.Equal(t, "admin", claims.Subject)
	assert.Equal(t, "xm-companies", claims.Issuer)
}

func TestVerifyExpired(t *testing.T) {
	m := NewTokenManager("secret", time.Hour, "xm-companies")

	// Issued two hours ago with a one-hour TTL => already expired.
	token, err := m.Generate("admin", time.Now().Add(-2*time.Hour))
	require.NoError(t, err)

	_, err = m.Verify(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerifyWrongSecret(t *testing.T) {
	signer := NewTokenManager("secret-a", time.Hour, "xm-companies")
	verifier := NewTokenManager("secret-b", time.Hour, "xm-companies")

	token, err := signer.Generate("admin", time.Now())
	require.NoError(t, err)

	_, err = verifier.Verify(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerifyTampered(t *testing.T) {
	m := NewTokenManager("secret", time.Hour, "xm-companies")
	token, err := m.Generate("admin", time.Now())
	require.NoError(t, err)

	_, err = m.Verify(token + "x")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerifyGarbage(t *testing.T) {
	m := NewTokenManager("secret", time.Hour, "xm-companies")
	_, err := m.Verify("not-a-jwt")
	assert.ErrorIs(t, err, ErrInvalidToken)
}
