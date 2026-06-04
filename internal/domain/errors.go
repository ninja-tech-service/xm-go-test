package domain

import "errors"

var (
	ErrNotFound     = errors.New("company not found")
	ErrNameConflict = errors.New("company name already exists")
	ErrInvalidInput = errors.New("invalid input")
)
