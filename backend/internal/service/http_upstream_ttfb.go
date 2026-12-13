package service

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

type upstreamTTFBKey struct{}

// TraceHTTPUpstreamAttempt attaches a fresh measurement to one wire request.
// The final response carries its own sample across redirects and retries.
func TraceHTTPUpstreamAttempt(req *http.Request) *http.Request {
	var firstByte atomic.Pointer[int]
	started := time.Now()
	ctx := httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GotFirstResponseByte: func() {
			ms := int(time.Since(started).Milliseconds())
			firstByte.CompareAndSwap(nil, &ms)
		},
	})
	return req.WithContext(context.WithValue(ctx, upstreamTTFBKey{}, &firstByte))
}

func upstreamTTFBMs(resp *http.Response) *int {
	if resp == nil || resp.Request == nil || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil
	}
	firstByte, _ := resp.Request.Context().Value(upstreamTTFBKey{}).(*atomic.Pointer[int])
	if firstByte == nil {
		return nil
	}
	return firstByte.Load()
}
