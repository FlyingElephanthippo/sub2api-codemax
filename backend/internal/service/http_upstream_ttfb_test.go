package service

import (
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPUpstreamTTFBObservedBeforeBody(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_ = http.NewResponseController(w).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	var calls atomic.Int32
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
		GotFirstResponseByte: func() { calls.Add(1) },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err := srv.Client().Do(TraceHTTPUpstreamAttempt(req))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, int32(1), calls.Load())
	ms := upstreamTTFBMs(resp)
	require.NotNil(t, ms)
	require.GreaterOrEqual(t, *ms, 0)
}

func TestHTTPUpstreamTTFBIsScopedToSuccessfulAttempt(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	failed := &http.Response{StatusCode: http.StatusBadGateway, Request: TraceHTTPUpstreamAttempt(req)}
	httptrace.ContextClientTrace(failed.Request.Context()).GotFirstResponseByte()
	require.Nil(t, upstreamTTFBMs(failed))
	require.Nil(t, upstreamTTFBMs(nil))
	require.Nil(t, upstreamTTFBMs(&http.Response{StatusCode: http.StatusOK, Request: req}))

	response := &http.Response{StatusCode: http.StatusOK, Request: TraceHTTPUpstreamAttempt(req)}
	require.Nil(t, upstreamTTFBMs(response))
	trace := httptrace.ContextClientTrace(response.Request.Context())
	trace.GotFirstResponseByte()
	first := upstreamTTFBMs(response)
	require.NotNil(t, first)
	trace.GotFirstResponseByte()
	require.Same(t, first, upstreamTTFBMs(response))
}
