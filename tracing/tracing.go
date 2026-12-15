package tracing

import (
	"context"
	"sync/atomic"
)

// Tracer provides log-correlation fields for HTTP requests.
type Tracer interface {
	LogFields(ctx context.Context) map[string]any
}

// Func adapts a function to the Tracer interface.
type Func func(ctx context.Context) map[string]any

// LogFields implements Tracer.
func (f Func) LogFields(ctx context.Context) map[string]any {
	if f == nil {
		return nil
	}

	return f(ctx)
}

type holder struct {
	tracer Tracer
}

type noopTracer struct{}

func (noopTracer) LogFields(context.Context) map[string]any {
	return nil
}

var current atomic.Pointer[holder]

// Noop returns a Tracer that produces no correlation fields.
func Noop() Tracer {
	return noopTracer{}
}

// Get returns the installed Tracer, or the no-op Tracer if none is installed.
func Get() Tracer {
	if h := current.Load(); h != nil && h.tracer != nil {
		return h.tracer
	}

	return noopTracer{}
}

// Set installs t as the active Tracer and returns the previously active Tracer.
// Passing nil clears the installed Tracer.
func Set(t Tracer) Tracer {
	var prev *holder
	if t == nil {
		prev = current.Swap(nil)
	} else {
		prev = current.Swap(&holder{tracer: t})
	}

	if prev == nil || prev.tracer == nil {
		return noopTracer{}
	}

	return prev.tracer
}

// IsInstalled reports whether a Tracer has been explicitly installed via Set.
func IsInstalled() bool {
	h := current.Load()

	return h != nil && h.tracer != nil
}
