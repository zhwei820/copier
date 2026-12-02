package copier

import (
	"errors"
	"strings"
)

var (
	ErrInvalidCopyDestination        = errors.New("copy destination must be non-nil and addressable")
	ErrInvalidCopyFrom               = errors.New("copy from must be non-nil and addressable")
	ErrMapKeyNotMatch                = errors.New("map's key type doesn't match")
	ErrNotSupported                  = errors.New("not supported")
	ErrFieldNameTagStartNotUpperCase = errors.New("copier field name tag must be start upper case")
)

// FieldError reports where in a nested value a copy failed. Path looks like
// "Orders[3].Address.City"; errors.Is and errors.As see through to Err.
type FieldError struct {
	Path string
	Err  error
}

func (e *FieldError) Error() string { return e.Path + ": " + e.Err.Error() }

func (e *FieldError) Unwrap() error { return e.Err }

// wrapPath prefixes err's path with segment, a field name or an "[index]".
func wrapPath(segment string, err error) error {
	if err == nil {
		return nil
	}
	fe, ok := err.(*FieldError)
	if !ok {
		return &FieldError{Path: segment, Err: err}
	}
	if strings.HasPrefix(fe.Path, "[") {
		return &FieldError{Path: segment + fe.Path, Err: fe.Err}
	}
	return &FieldError{Path: segment + "." + fe.Path, Err: fe.Err}
}
