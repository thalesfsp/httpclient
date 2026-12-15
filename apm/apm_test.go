package apm

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thalesfsp/httpclient/v3/tracing"
	"go.elastic.co/apm"
)

func TestTracer_LogFields(t *testing.T) {
	t.Cleanup(func() { tracing.Set(nil) })

	// Negative: context without transaction yields nil fields.
	assert.Nil(t, New().LogFields(context.Background()))

	// Positive: Enable installs Tracer and extracts transaction/span IDs.
	prev := Enable()
	assert.Nil(t, prev.LogFields(context.Background()))
	assert.True(t, tracing.IsInstalled())

	tracer, err := apm.NewTracer("httpclient-apm-test", "0.0.0")
	require.NoError(t, err)
	defer tracer.Close()

	tx := tracer.StartTransaction("tx", "test")
	defer tx.End()

	ctx := apm.ContextWithTransaction(context.Background(), tx)
	span, ctx := apm.StartSpan(ctx, "span", "custom")
	defer span.End()

	got := tracing.Get().LogFields(ctx)
	require.NotNil(t, got)
	assert.Contains(t, got, "trace.id")
	assert.Contains(t, got, "transaction.id")
	assert.Contains(t, got, "span.id")
}
