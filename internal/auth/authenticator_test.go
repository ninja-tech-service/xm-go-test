package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAuthenticatorValid(t *testing.T) {
	a := NewAuthenticator("admin", "secret")

	assert.True(t, a.Valid("admin", "secret"))
	assert.False(t, a.Valid("admin", "wrong"))
	assert.False(t, a.Valid("intruder", "secret"))
	assert.False(t, a.Valid("", ""))
}
