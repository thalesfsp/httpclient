package httpclient

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCorePackages_LinkNoElasticAPM(t *testing.T) {
	// Positive control: core httpclient package is present in dependency list.
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "github.com/thalesfsp/httpclient/v3/...").CombinedOutput()
	require.NoError(t, err, "go list failed: %s", out)

	deps := strings.Split(strings.TrimSpace(string(out)), "\n")
	assert.Contains(t, deps, "github.com/thalesfsp/httpclient/v3")

	// Negative control: core must not link go.elastic.co/apm or customerror v1.
	for _, dep := range deps {
		assert.False(t, strings.HasPrefix(dep, "go.elastic.co/apm"),
			"httpclient core must not link Elastic APM (%s); use github.com/thalesfsp/httpclient/apm/v3", dep)
		assert.NotEqual(t, "github.com/thalesfsp/"+"customerror", dep,
			"httpclient core must not link customerror v1")
	}

	// Negative control: no Elastic goroutines started at init.
	buf := make([]byte, 1<<20)
	stacks := string(buf[:runtime.Stack(buf, true)])
	assert.NotContains(t, stacks, "go.elastic.co")
}
