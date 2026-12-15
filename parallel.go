package httpclient

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/thalesfsp/concurrentloop"
)

// ParallelGet concurrently call GET on the given URLs.
//
// NOTE: Both `Content-shared.PackageName` and `Accept` are already set to `application/json`.
// Change it accordingly to the needs.
//
// WARN: IT'S THE CALLER'S RESPONSIBILITY TO CLOSE THE BODY.
//
//nolint:bodyclose
func (c *Client) ParallelGet(
	ctx context.Context,
	opts []Func,
	urls ...string,
) ([]*http.Response, concurrentloop.Errors) {
	return c.parallelGet(ctx, false, opts, urls...)
}

// ParallelGetFailFast concurrently calls GET on the given URLs and cancels
// remaining in-flight requests as soon as any request fails.
//
// WARN: IT'S THE CALLER'S RESPONSIBILITY TO CLOSE THE BODY.
//
//nolint:bodyclose
func (c *Client) ParallelGetFailFast(
	ctx context.Context,
	opts []Func,
	urls ...string,
) ([]*http.Response, concurrentloop.Errors) {
	return c.parallelGet(ctx, true, opts, urls...)
}

//nolint:bodyclose
func (c *Client) parallelGet(
	ctx context.Context,
	failFast bool,
	opts []Func,
	urls ...string,
) ([]*http.Response, concurrentloop.Errors) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, concurrentloop.Errors{err}
		}
	}

	if len(urls) == 0 {
		return []*http.Response{}, nil
	}

	runCtx := ctx

	var cancel context.CancelFunc

	if failFast && runCtx != nil {
		runCtx, cancel = context.WithCancel(runCtx)
		defer cancel()
	}

	// Map over integer indices rather than raw URLs so query tokens or
	// userinfo in URLs are never formatted into concurrentloop error strings.
	indices := make([]int, len(urls))
	for i := range indices {
		indices[i] = i
	}

	allResps := make([]*http.Response, len(urls))

	var (
		wg       sync.WaitGroup
		finished atomic.Bool
	)

	loopOpts := []concurrentloop.Func{
		concurrentloop.WithRedactItemInError(true),
		concurrentloop.WithWaitOnCancel(true),
	}

	if failFast {
		loopOpts = append(loopOpts, concurrentloop.WithFailFast(true))
	}

	responses, errs := concurrentloop.Map(
		runCtx,
		indices,
		func(workerCtx context.Context, idx int) (*http.Response, error) {
			wg.Add(1)
			defer wg.Done()

			resp, err := c.Get(workerCtx, urls[idx], opts...)
			if err != nil {
				if failFast && cancel != nil {
					cancel()
				}

				return nil, err
			}

			if finished.Load() {
				closeResponseBody(resp)

				return nil, workerCtx.Err()
			}

			allResps[idx] = resp

			return resp, nil
		},
		loopOpts...,
	)

	finished.Store(true)
	wg.Wait()
	closeUnkeptResponses(allResps, responses)

	return responses, errs
}

func closeResponseBody(r *http.Response) {
	if r != nil && r.Body != nil {
		_ = r.Body.Close()
	}
}

func closeUnkeptResponses(allResps, keptResps []*http.Response) {
	kept := make(map[*http.Response]struct{}, len(keptResps))

	for _, r := range keptResps {
		if r != nil {
			kept[r] = struct{}{}
		}
	}

	for _, r := range allResps {
		if r != nil {
			if _, ok := kept[r]; !ok {
				closeResponseBody(r)
			}
		}
	}
}
