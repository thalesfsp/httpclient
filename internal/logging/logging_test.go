package logging

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thalesfsp/httpclient/v3/tracing"
	"github.com/thalesfsp/sypl/v2/fields"
)

func TestGet_IsSingleton(t *testing.T) {
	a := Get()
	b := Get()
	require.NotNil(t, a)
	assert.Same(t, a, b, "Get must return the same logger instance")
	assert.NotNil(t, a.GetOutputs())
}

func TestToAPM_NilFieldsWithoutTracer(t *testing.T) {
	// Default no-op tracer → fields returned without trace keys.
	f := ToAPM(context.Background(), nil)
	require.NotNil(t, f)
	assert.NotContains(t, f, "trace.id")
	assert.NotContains(t, f, "transaction.id")
}

func TestToAPM_PreservesExistingFields(t *testing.T) {
	in := fields.Fields{"k": "v"}
	out := ToAPM(context.Background(), in)
	assert.Equal(t, "v", out["k"])
}

func TestToAPM_WithInstalledTracer(t *testing.T) {
	t.Cleanup(func() { tracing.Set(nil) })

	tracing.Set(tracing.Func(func(context.Context) map[string]any {
		return map[string]any{
			"trace.id":       "t-1",
			"transaction.id": "tx-1",
			"span.id":        "s-1",
		}
	}))

	f := ToAPM(context.Background(), nil)
	assert.Equal(t, "t-1", f["trace.id"])
	assert.Equal(t, "tx-1", f["transaction.id"])
	assert.Equal(t, "s-1", f["span.id"])
}
