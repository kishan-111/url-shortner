package apierrors

import "fmt"

// ValidationError is returned when request input fails validation (HTTP 422).
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// ConflictError is returned when an alias is already in use (HTTP 409).
type ConflictError struct {
	Alias string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("alias '%s' is already taken", e.Alias)
}

// NotFoundError is returned when a short code cannot be resolved (HTTP 404).
type NotFoundError struct {
	Code string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("short code '%s' not found", e.Code)
}

// StorageError wraps unexpected persistence-layer failures (HTTP 500).
type StorageError struct {
	Cause error
}

func (e *StorageError) Error() string {
	return "storage error"
}

func (e *StorageError) Unwrap() error {
	return e.Cause
}
