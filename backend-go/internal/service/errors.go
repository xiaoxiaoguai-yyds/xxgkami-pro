package service

import "fmt"

// AppError is a business error with an explicit HTTP status code.
type AppError struct {
	Code    int
	Message string
}

func (e *AppError) Error() string { return e.Message }

func NewAppError(code int, message string) *AppError { return &AppError{Code: code, Message: message} }

func Errf(code int, format string, args ...any) *AppError {
	return &AppError{Code: code, Message: fmt.Sprintf(format, args...)}
}
