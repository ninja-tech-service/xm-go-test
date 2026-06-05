package http

import (
	"net/http"
	"time"

	"github.com/go-playground/validator/v10"

	"github.com/ninja-tech-service/xm-go-test/internal/auth"
)

type authHandler struct {
	tokens   *auth.TokenManager
	authn    *auth.Authenticator
	validate *validator.Validate
	now      func() time.Time
}

func newAuthHandler(tokens *auth.TokenManager, authn *auth.Authenticator) *authHandler {
	return &authHandler{
		tokens:   tokens,
		authn:    authn,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		now:      time.Now,
	}
}

type loginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type loginResponse struct {
	Token     string `json:"token"`
	TokenType string `json:"token_type"`
	ExpiresIn int    `json:"expires_in"`
}

func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.validate.Struct(req); err != nil {
		respondError(w, http.StatusBadRequest, validationMessage(err))
		return
	}

	if !h.authn.Valid(req.Username, req.Password) {
		respondError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := h.tokens.Generate(req.Username, h.now())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "could not issue token")
		return
	}

	respondJSON(w, http.StatusOK, loginResponse{
		Token:     token,
		TokenType: "Bearer",
		ExpiresIn: h.tokens.TTLSeconds(),
	})
}
