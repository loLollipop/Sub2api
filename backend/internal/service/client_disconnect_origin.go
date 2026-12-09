package service

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
)

// ErrUpstreamContextCanceled marks upstream cancellation while the client is alive.
// It must not unwrap to context.Canceled, which handlers attribute to the client.
var ErrUpstreamContextCanceled = errors.New("upstream context canceled")

// isClientContextErrorMatch requires a confirmed client context termination of
// the same kind; an upstream cancellation alone says nothing about the client.
func isClientContextErrorMatch(ctx context.Context, c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var target error
	switch {
	case errors.Is(err, context.Canceled):
		target = context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		target = context.DeadlineExceeded
	default:
		return false
	}
	if ctx != nil && errors.Is(ctx.Err(), target) {
		return true
	}
	return c != nil && c.Request != nil && errors.Is(c.Request.Context().Err(), target)
}

func normalizeNonClientCancelError(err error) error {
	if errors.Is(err, context.Canceled) {
		return ErrUpstreamContextCanceled
	}
	return err
}
