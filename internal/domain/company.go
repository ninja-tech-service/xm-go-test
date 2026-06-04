package domain

import (
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Type string

const (
	TypeCorporations       Type = "Corporations"
	TypeNonProfit          Type = "NonProfit"
	TypeCooperative        Type = "Cooperative"
	TypeSoleProprietorship Type = "Sole Proprietorship"
)

func (t Type) Valid() bool {
	switch t {
	case TypeCorporations, TypeNonProfit, TypeCooperative, TypeSoleProprietorship:
		return true
	default:
		return false
	}
}

const (
	MaxNameLength        = 15
	MaxDescriptionLength = 3000
)

type Company struct {
	ID                uuid.UUID
	Name              string
	Description       string
	AmountOfEmployees int
	Registered        bool
	Type              Type
}

func (c Company) Validate() error {
	switch {
	case c.Name == "":
		return fmt.Errorf("%w: name is required", ErrInvalidInput)
	case utf8.RuneCountInString(c.Name) > MaxNameLength:
		return fmt.Errorf("%w: name must be at most %d characters", ErrInvalidInput, MaxNameLength)
	case utf8.RuneCountInString(c.Description) > MaxDescriptionLength:
		return fmt.Errorf("%w: description must be at most %d characters", ErrInvalidInput, MaxDescriptionLength)
	case c.AmountOfEmployees < 0:
		return fmt.Errorf("%w: amount of employees cannot be negative", ErrInvalidInput)
	case !c.Type.Valid():
		return fmt.Errorf("%w: invalid company type", ErrInvalidInput)
	default:
		return nil
	}
}
