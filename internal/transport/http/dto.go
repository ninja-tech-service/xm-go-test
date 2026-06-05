package http

import (
	"github.com/ninja-tech-service/xm-go-test/internal/domain"
	"github.com/ninja-tech-service/xm-go-test/internal/service"
)

type createRequest struct {
	Name              string      `json:"name" validate:"required,max=15"`
	Description       string      `json:"description" validate:"max=3000"`
	AmountOfEmployees *int        `json:"amount_of_employees" validate:"required"`
	Registered        *bool       `json:"registered" validate:"required"`
	Type              domain.Type `json:"type" validate:"required"`
}

func (r createRequest) toInput() service.CreateInput {
	return service.CreateInput{
		Name:              r.Name,
		Description:       r.Description,
		AmountOfEmployees: *r.AmountOfEmployees,
		Registered:        *r.Registered,
		Type:              r.Type,
	}
}

type patchRequest struct {
	Name              *string      `json:"name" validate:"omitempty,max=15"`
	Description       *string      `json:"description" validate:"omitempty,max=3000"`
	AmountOfEmployees *int         `json:"amount_of_employees"`
	Registered        *bool        `json:"registered"`
	Type              *domain.Type `json:"type"`
}

func (r patchRequest) toInput() service.PatchInput {
	return service.PatchInput{
		Name:              r.Name,
		Description:       r.Description,
		AmountOfEmployees: r.AmountOfEmployees,
		Registered:        r.Registered,
		Type:              r.Type,
	}
}

type companyResponse struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	AmountOfEmployees int    `json:"amount_of_employees"`
	Registered        bool   `json:"registered"`
	Type              string `json:"type"`
}

func toResponse(c domain.Company) companyResponse {
	return companyResponse{
		ID:                c.ID.String(),
		Name:              c.Name,
		Description:       c.Description,
		AmountOfEmployees: c.AmountOfEmployees,
		Registered:        c.Registered,
		Type:              string(c.Type),
	}
}
