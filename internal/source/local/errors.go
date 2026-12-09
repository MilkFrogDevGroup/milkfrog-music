package local

import (
	"context"
	"errors"
	"fmt"
	"os"

	"milkfrog-music/internal/source"
)

func sourceErr(op string, code source.ErrorCode, retryable bool, err error) *source.SourceError {
	return &source.SourceError{Source: source.SourceLocal, Op: op, Code: code, Retryable: retryable, Err: err}
}

func unsupportedErr(op, what string) error {
	return sourceErr(op, source.CodeUnsupported, false, fmt.Errorf("%s is not supported", what))
}

func notFoundErr(op, what string) error {
	return sourceErr(op, source.CodeNotFound, false, errors.New(what))
}

func configErr(op string, err error) error {
	return sourceErr(op, source.CodeConfig, false, err)
}

func canceledErr(op string, err error) error {
	return sourceErr(op, source.CodeCanceled, false, err)
}

func openErr(op string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return canceledErr(op, err)
	case errors.Is(err, context.DeadlineExceeded):
		return sourceErr(op, source.CodeTemporary, true, err)
	case errors.Is(err, os.ErrNotExist):
		return sourceErr(op, source.CodeUnavailable, false, err)
	case errors.Is(err, os.ErrPermission):
		return sourceErr(op, source.CodeForbidden, false, err)
	default:
		return sourceErr(op, source.CodeUnavailable, false, err)
	}
}
