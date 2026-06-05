package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	swgui "github.com/swaggest/swgui/v5emb"

	"github.com/ninja-tech-service/xm-go-test/internal/apidocs"
	"github.com/ninja-tech-service/xm-go-test/internal/auth"
)

type ReadinessFunc func(context.Context) error

type Deps struct {
	Logger    *slog.Logger
	Ready     ReadinessFunc
	Companies CompanyService
	Tokens    *auth.TokenManager
	Authn     *auth.Authenticator
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(requestLogger(d.Logger))
	r.Use(middleware.Recoverer)

	r.Get("/healthz", liveHandler)
	r.Get("/readyz", readyHandler(d.Ready))

	r.Get("/openapi.yaml", specHandler)
	r.Mount("/swagger", swgui.New("XM Companies API", "/openapi.yaml", "/swagger/"))

	authH := newAuthHandler(d.Tokens, d.Authn)
	r.Post("/api/v1/auth/login", authH.login)

	companies := newCompanyHandler(d.Companies, d.Logger)
	r.Route("/api/v1/companies", func(r chi.Router) {
		r.Get("/{id}", companies.get)

		r.Group(func(r chi.Router) {
			r.Use(requireAuth(d.Tokens))
			r.Post("/", companies.create)
			r.Patch("/{id}", companies.patch)
			r.Delete("/{id}", companies.delete)
		})
	})

	return r
}

func specHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(apidocs.OpenAPISpec)
}

func liveHandler(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func readyHandler(ready ReadinessFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ready != nil {
			if err := ready(r.Context()); err != nil {
				respondJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
				return
			}
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
