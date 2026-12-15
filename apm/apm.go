package apm

import (
	"context"

	"github.com/thalesfsp/httpclient/v3/tracing"
	"go.elastic.co/apm"
)

// Tracer implements tracing.Tracer using Elastic APM transaction and span
// identifiers found in the request context.
type Tracer struct{}

// LogFields extracts Elastic APM trace.id, transaction.id, and span.id fields
// from ctx when an APM transaction is present.
func (*Tracer) LogFields(ctx context.Context) map[string]any {
	tx := apm.TransactionFromContext(ctx)
	if tx == nil {
		return nil
	}

	traceContext := tx.TraceContext()

	f := map[string]any{
		"trace.id":       traceContext.Trace.String(),
		"transaction.id": traceContext.Span.String(),
	}

	if span := apm.SpanFromContext(ctx); span != nil {
		f["span.id"] = span.TraceContext().Span.String()
	}

	return f
}

// New returns an Elastic APM tracing.Tracer for httpclient.
func New() *Tracer {
	return &Tracer{}
}

// Enable installs New() as httpclient's global tracing.Tracer and returns the
// previously installed Tracer.
func Enable() tracing.Tracer {
	return tracing.Set(New())
}
