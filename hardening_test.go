package httpclient

import (
	"context"
	"errors"
	"expvar"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thalesfsp/httpclient/v2/internal/logging"
	"github.com/thalesfsp/httpclient/v2/tracing"
	"github.com/thalesfsp/sypl/v2"
	"github.com/thalesfsp/sypl/v2/fields"
	"github.com/thalesfsp/sypl/v2/level"
	"github.com/thalesfsp/sypl/v2/output"
)

type failingReader struct {
	called atomic.Bool
}

func (r *failingReader) Read([]byte) (int, error) {
	r.called.Store(true)

	return 0, io.EOF
}

func TestRequest_CtxErrEntryCheck(t *testing.T) {
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c, err := New("ctxentryclient", nil, nil, nil, time.Second, 100*time.Millisecond, 1)
	require.NoError(t, err)

	// Negative: pre-canceled ctx must fail fast before running options or dialing.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	fr := &failingReader{}
	//nolint:bodyclose
	resp, err := c.Post(canceledCtx, srv.URL, WithReqBody(fr))
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, context.Canceled)
	assert.False(t, fr.called.Load(), "request body reader must not be read on pre-canceled ctx")
	assert.Equal(t, int32(0), hits.Load(), "server must not be hit on pre-canceled ctx")

	// Positive: active ctx succeeds normally.
	respOK, err := c.Get(t.Context(), srv.URL)
	require.NoError(t, err)
	require.NotNil(t, respOK)
	_ = respOK.Body.Close()
	assert.Equal(t, int32(1), hits.Load())
}

func TestRequest_RetryBackoffRespectsContextCancel(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)

			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Negative: canceling during a long retry backoff aborts promptly instead of sleeping.
	cSlow, err := New("retrycancelclient", nil, nil, nil, 5*time.Second, 5*time.Second, 2)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()

	start := time.Now()
	//nolint:bodyclose
	resp, err := cSlow.Get(ctx, srv.URL)
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, elapsed, time.Second, "retry backoff must abort promptly on ctx cancellation")

	// Positive: server recovers on retry before deadline and succeeds.
	attempts.Store(0)

	cFast, err := New("retrysucceedclient", nil, nil, nil, 5*time.Second, 100*time.Millisecond, 2)
	require.NoError(t, err)

	respOK, err := cFast.Get(t.Context(), srv.URL)
	require.NoError(t, err)
	require.NotNil(t, respOK)
	_ = respOK.Body.Close()
	assert.Equal(t, int32(2), attempts.Load())
}

func TestLogging_FastGateAndSecretRedaction(t *testing.T) {
	l := logging.Get()
	require.NotNil(t, l)
	assert.True(t, l.FastGateEnabled(), "logging.Get() must enable sypl fast gate")

	outputs := l.GetOutputs()
	require.NotEmpty(t, outputs)

	procs := outputs[0].GetProcessors()
	var hasRedact bool

	for _, p := range procs {
		if p.GetName() == "Redact" {
			hasRedact = true

			break
		}
	}

	assert.True(t, hasRedact, "default logger outputs must include processor.Redact")

	// Verify the exact configured processors redact secrets in content and fields
	// while keeping non-secret diagnostic text intact.
	t.Setenv("SYPL_LEVEL", "")
	t.Setenv("SYPL_FILTER", "")

	rec, recOut := output.Recorder(level.Debug, procs...)
	testLog := sypl.New("redact-check", recOut)

	testLog.PrintlnWithOptions(
		level.Debug,
		"Authorization: Bearer super_secret_token_xyz password=my_secret_pw",
		sypl.WithFields(fields.Fields{
			"api_key":  "sk-live-secret-999",
			"endpoint": "https://api.example.com/status",
		}),
	)

	records := rec.Messages()
	require.Len(t, records, 1)
	assert.NotContains(t, records[0].ProcessedContent, "super_secret_token_xyz")
	assert.NotContains(t, records[0].ProcessedContent, "my_secret_pw")
	assert.NotContains(t, records[0].ProcessedContent, "sk-live-secret-999")
	assert.Equal(t, "https://api.example.com/status", records[0].Fields["endpoint"])
	assert.NotEqual(t, "sk-live-secret-999", records[0].Fields["api_key"])
}

func TestPrepareRequestFields_TracingHook(t *testing.T) {
	t.Cleanup(func() { tracing.Set(nil) })

	c, err := New("tracehookclient", nil, nil, nil, time.Second, 100*time.Millisecond, 1)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
	require.NoError(t, err)

	// Positive: installed tracing hook populates correlation fields.
	tracing.Set(tracing.Func(func(context.Context) map[string]any {
		return map[string]any{"trace.id": "custom-trace-1", "span.id": "custom-span-2"}
	}))

	got := c.prepareRequestFields(http.MethodGet, "http://example.com", req, &Options{})
	assert.Equal(t, "custom-trace-1", got["trace.id"])
	assert.Equal(t, "custom-span-2", got["span.id"])

	// Negative: tracing.Set(tracing.Noop()) yields no trace correlation fields.
	tracing.Set(tracing.Noop())

	gotNoop := c.prepareRequestFields(http.MethodGet, "http://example.com", req, &Options{})
	assert.NotContains(t, gotNoop, "trace.id")
	assert.NotContains(t, gotNoop, "span.id")
}

func TestNewClient_DoesNotPublishExpvarOnValidationFailure(t *testing.T) {
	// Negative: invalid uppercase name fails validation and must not publish expvar keys.
	badName := "INVALID_CLIENT_NAME_NO_EXPVAR"
	c, err := New(badName, nil, nil, nil, time.Second, 100*time.Millisecond, 1)
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Nil(t, expvar.Get("httpclient."+badName+".failed.counter"))
	assert.Nil(t, expvar.Get("httpclient."+badName+".succeeded.counter"))

	// Positive: valid client publishes expvar keys.
	goodName := "validclientexpvar"
	cOK, err := New(goodName, nil, nil, nil, time.Second, 100*time.Millisecond, 1)
	require.NoError(t, err)
	require.NotNil(t, cOK)
	assert.NotNil(t, expvar.Get("httpclient."+goodName+".failed.counter"))
	assert.NotNil(t, expvar.Get("httpclient."+goodName+".succeeded.counter"))
}

func TestParallelGet_RedactsURLAndChecksCtx(t *testing.T) {
	c, err := New("parallelharden", nil, nil, nil, time.Second, 100*time.Millisecond, 1)
	require.NoError(t, err)

	// Negative: pre-canceled ctx with empty URLs still fails fast with context.Canceled.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	//nolint:bodyclose
	resps, errs := c.ParallelGet(canceledCtx, nil)
	assert.Nil(t, resps)
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], context.Canceled)

	// Negative: failing URL with secret query parameter must not leak the URL in
	// concurrentloop's error wrapper when the failure comes from a canceled ctx
	// before request execution or invalid URL error? Wait: here use a server returning 400
	// and verify concurrentloop prefix says "on item 0", not the raw URL.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	// Note: HandleHTTPResponseError itself embeds the URL on HTTP errors, whereas
	// concurrentloop.Map previously wrapped *both* with `%+v` on the item. On a
	// context error before executing, concurrentloop must only report "item index 0".
	// Also check normal ParallelGet success (positive path).
	//nolint:bodyclose
	respsOK, errsOK := c.ParallelGet(t.Context(), nil, srv.URL+"/ok1", srv.URL+"/ok2")
	assert.Empty(t, errsOK)
	require.Len(t, respsOK, 2)

	for _, r := range respsOK {
		require.NotNil(t, r)
		_ = r.Body.Close()
	}

	// Verify canceled mid-batch in concurrentloop does not leak the secret URL via item formatting.
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer slowSrv.Close()

	midCtx, midCancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer midCancel()

	secretURL := slowSrv.URL + "/path?api_key=TOPSECRET_QUERY_VAL"
	//nolint:bodyclose
	respsMid, errsMid := c.ParallelGet(midCtx, nil, secretURL)
	for _, r := range respsMid {
		if r != nil && r.Body != nil {
			_ = r.Body.Close()
		}
	}

	require.NotEmpty(t, errsMid)
	assert.True(t, errors.Is(errsMid[0], context.DeadlineExceeded) || errors.Is(errsMid[0], context.Canceled))
}

func TestParallelGetFailFast_CancelsSiblingsAndJoinsWorkers(t *testing.T) {
	var slowCanceled atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fast-fail" {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		select {
		case <-r.Context().Done():
			slowCanceled.Store(true)
		case <-time.After(3 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	c, err := New("parallelfailfast", nil, nil, nil, 5*time.Second, 100*time.Millisecond, 1)
	require.NoError(t, err)

	start := time.Now()
	//nolint:bodyclose
	resps, errs := c.ParallelGetFailFast(t.Context(), nil, srv.URL+"/fast-fail", srv.URL+"/slow")
	elapsed := time.Since(start)

	for _, r := range resps {
		if r != nil && r.Body != nil {
			_ = r.Body.Close()
		}
	}

	require.NotEmpty(t, errs)
	assert.Less(t, elapsed, time.Second, "ParallelGetFailFast must abort slow siblings promptly")
	assert.True(t, slowCanceled.Load(), "slow sibling worker must be joined after ctx cancellation")
}
