package tracing

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTracing_DefaultAndSet(t *testing.T) {
	t.Cleanup(func() { Set(nil) })

	// Negative: before Set, IsInstalled is false and Noop/Get yield nil fields.
	assert.False(t, IsInstalled())
	assert.Nil(t, Noop().LogFields(context.Background()))
	assert.Nil(t, Get().LogFields(context.Background()))

	// Negative: nil Func implements Tracer safely and returns nil.
	var nilFn Func
	assert.Nil(t, nilFn.LogFields(context.Background()))

	// Positive: installing a custom Func sets IsInstalled and returns fields.
	custom := Func(func(context.Context) map[string]any {
		return map[string]any{"trace.id": "t-123", "span.id": "s-456"}
	})
	prev := Set(custom)
	assert.Nil(t, prev.LogFields(context.Background()))
	assert.True(t, IsInstalled())

	got := Get().LogFields(context.Background())
	require.NotNil(t, got)
	assert.Equal(t, "t-123", got["trace.id"])
	assert.Equal(t, "s-456", got["span.id"])

	// Positive: Set(Noop()) stays explicitly installed while producing no fields.
	prev2 := Set(Noop())
	assert.Equal(t, map[string]any{"trace.id": "t-123", "span.id": "s-456"}, prev2.LogFields(context.Background()))
	assert.True(t, IsInstalled())
	assert.Nil(t, Get().LogFields(context.Background()))

	// Negative: Set(nil) clears IsInstalled back to false.
	Set(nil)
	assert.False(t, IsInstalled())
	assert.Nil(t, Get().LogFields(context.Background()))
}

func TestTracing_ConcurrentGetSet(t *testing.T) {
	t.Cleanup(func() { Set(nil) })

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			if id%2 == 0 {
				Set(Func(func(context.Context) map[string]any {
					return map[string]any{"worker": id}
				}))
			} else {
				_ = Get().LogFields(context.Background())
				_ = IsInstalled()
			}
		}(i)
	}

	wg.Wait()
}
