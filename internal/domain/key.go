package domain

import (
	"time"

	"github.com/google/uuid"
)

// User represents a user from Keycloak
type User struct {
	ID       string `json:"id" db:"keycloak_id"`
	Username string `json:"username" db:"username"`
	Email    string `json:"email,omitempty" db:"email"`
}

// Key represents an SSH public key
type Key struct {
	ID          uuid.UUID `json:"id" db:"id"`
	ContourID   uuid.UUID `json:"contour_id" db:"contour_id"`
	UserID      string    `json:"user_id" db:"keycloak_id"`
	Username    string    `json:"username" db:"username"`
	PublicKey   string    `json:"public_key" db:"public_key"`
	Name        string    `json:"name,omitempty" db:"key_name"`
	Fingerprint string    `json:"fingerprint" db:"fingerprint"`
	CreatedAt   time.Time `json:"created_at" db:"uploaded_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty" db:"updated_at"`
}

// Validate validates the key structure
func (k *Key) Validate() error {
	if k.PublicKey == "" {
		return ErrInvalidKey
	}
	if k.Username == "" {
		return ErrInvalidUser
	}
	if k.ContourID == uuid.Nil {
		return ErrInvalidContour
	}
	return nil
}

// Contour represents an environment/namespace grouping
type Contour struct {
	ID          uuid.UUID `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description,omitempty" db:"description"`
	CreatedBy   string    `json:"created_by" db:"created_by"`
	IsActive    bool      `json:"is_active" db:"is_active"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty" db:"updated_at"`
}

// Validate validates the contour
func (c *Contour) Validate() error {
	if c.Name == "" {
		return ErrInvalidContourName
	}
	if c.CreatedBy == "" {
		return ErrInvalidUser
	}
	return nil
}

// Response structures for API
type KeyResponse struct {
	ID          string    `json:"id"`
	ContourID   string    `json:"contour_id"`
	Username    string    `json:"username"`
	PublicKey   string    `json:"public_key"`
	Name        string    `json:"name,omitempty"`
	Fingerprint string    `json:"fingerprint"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

type ContourResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedBy   string    `json:"created_by"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

type ExportFormat int

const (
	ExportJSON ExportFormat = iota
	ExportAuthorizedKeys
	ExportYAML
)

// Domain errors
var (
	ErrInvalidKey         = NewDomainError("invalid public key")
	ErrInvalidUser        = NewDomainError("invalid user")
	ErrInvalidContour     = NewDomainError("invalid contour")
	ErrInvalidContourName = NewDomainError("contour name is required")
	ErrKeyAlreadyExists   = NewDomainError("key already exists")
	ErrAlreadyExists      = NewDomainError("already exists")
	ErrNotFound           = NewDomainError("not found")
	ErrUnauthorized       = NewDomainError("unauthorized")
)

type DomainError struct {
	Message string
}

func (e *DomainError) Error() string {
	return e.Message
}

// Is enables errors.Is matching for wrapped DomainErrors.
func (e *DomainError) Is(target error) bool {
	t, ok := target.(*DomainError)
	return ok && t.Message == e.Message
}

func NewDomainError(msg string) *DomainError {
	return &DomainError{Message: msg}
}
