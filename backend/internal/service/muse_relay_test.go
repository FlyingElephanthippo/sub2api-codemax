//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func museRelayTestAccount() *Account {
	account := museTestAccount()
	account.Credentials["media_provider"] = "muse-relay"
	return account
}

func TestIsMuseMediaAccountRequiresExplicitSupportedProvider(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider string
		platform string
		kind     string
		want     bool
	}{
		{"native", "muse", PlatformGrok, AccountTypeAPIKey, true},
		{"relay", "muse-relay", PlatformGrok, AccountTypeAPIKey, true},
		{"custom URL without provider", "", PlatformGrok, AccountTypeAPIKey, false},
		{"unknown provider", "muse-other", PlatformGrok, AccountTypeAPIKey, false},
		{"Grok provider", "grok", PlatformGrok, AccountTypeAPIKey, false},
		{"other platform", "muse-relay", PlatformOpenAI, AccountTypeAPIKey, false},
		{"OAuth account", "muse-relay", PlatformGrok, AccountTypeOAuth, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := grokMediaContentTestAccount()
			account.Platform, account.Type = tc.platform, tc.kind
			account.Credentials["media_provider"] = tc.provider
			require.Equal(t, tc.want, IsMuseMediaAccount(account))
		})
	}
	require.False(t, IsMuseMediaAccount(nil))
}

func TestForwardMuseRelayCreateUsesOnePostAndAcceptsTaskIDVariants(t *testing.T) {
	for _, idField := range []string{"id", "task_id", "request_id"} {
		for _, withStatus := range []bool{false, true} {
			name := idField + " without status"
			if withStatus {
				name = idField + " with status"
			}
			t.Run(name, func(t *testing.T) {
				response := map[string]any{idField: "task_123"}
				if withStatus {
					response["status"] = "queued"
				}
				responseBody, err := json.Marshal(response)
				require.NoError(t, err)
				upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(string(responseBody))}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
				c, rec := grokMediaContentTestContext(http.MethodPost, "https://api.example/v1/videos", nil)
				result, err := svc.ForwardGrokMedia(context.Background(), c, museRelayTestAccount(), GrokMediaEndpointVideosGenerations,
					"", []byte(`{"model":"muse-video","prompt":"a sunrise","seconds":"8"}`), "application/json")
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, rec.Code)
				require.Len(t, upstream.requests, 1)
				req := upstream.requests[0]
				require.Equal(t, http.MethodPost, req.Method)
				require.Equal(t, "https://relay.example/v1/videos", req.URL.String())
				require.Equal(t, "Bearer upstream-key", req.Header.Get("Authorization"))
				require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
				forwardBody, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				require.Equal(t, MuseVideoModel, gjson.GetBytes(forwardBody, "model").String())
				require.Equal(t, int64(8), gjson.GetBytes(forwardBody, "duration").Int())
				require.False(t, gjson.GetBytes(forwardBody, "seconds").Exists())
				require.Equal(t, "pending", gjson.Get(rec.Body.String(), "status").String())
				for _, field := range []string{"id", "task_id", "request_id"} {
					require.Equal(t, "task_123", gjson.Get(rec.Body.String(), field).String())
				}
				require.Equal(t, "task_123", result.ResponseID)
				require.Equal(t, MuseVideoModel, result.BillingModel)
				require.Equal(t, 8, result.VideoDurationSeconds)
				require.Zero(t, result.VideoCount)
			})
		}
	}
}

func TestForwardMuseNativeHTMLReadinessReportsProtocolError(t *testing.T) {
	for _, contentType := range []string{"text/html", "application/json"} {
		t.Run(contentType, func(t *testing.T) {
			upstream := &grokMediaContentUpstreamStub{response: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {contentType}},
				Body:       io.NopCloser(strings.NewReader("<!doctype html><html>Sub2API</html>")),
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(http.MethodPost, "https://api.example/v1/videos", nil)
			_, err := svc.ForwardGrokMedia(context.Background(), c, museTestAccount(), GrokMediaEndpointVideosGenerations,
				"", []byte(`{"model":"muse-video","prompt":"a sunrise","duration":6}`), "application/json")
			require.Error(t, err)
			require.Equal(t, http.StatusBadGateway, rec.Code)
			require.Equal(t, "muse_readiness_invalid", gjson.Get(rec.Body.String(), "error.code").String())
			require.Len(t, upstream.requests, 1)
			require.Equal(t, http.MethodGet, upstream.requests[0].Method)
			require.Equal(t, "https://relay.example/readyz", upstream.requests[0].URL.String())
		})
	}
}

func TestForwardMuseRelayDonePublishesProtectedContentPath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		url   string
	}{
		{"standard path fallback", "", ""},
		{"relative video URL", "video", "/v1/videos/task_123/content"},
		{"absolute video URL", "video", "https://relay.example/v1/videos/task_123/content"},
		{"top-level URL", "url", "/v1/videos/task_123/content"},
		{"result URL", "result", "https://relay.example/v1/videos/task_123/content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := map[string]any{"id": "task_123", "status": "done", "account": "private-account"}
			if tc.field == "url" {
				response["url"] = tc.url
			} else if tc.field != "" {
				response[tc.field] = map[string]string{"url": tc.url}
			}
			body, err := json.Marshal(response)
			require.NoError(t, err)
			upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(string(body))}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(http.MethodGet, "https://api.example/v1/videos/task_123", nil)
			result, err := svc.ForwardGrokMedia(museTestLookupContext(), c, museRelayTestAccount(), GrokMediaEndpointVideoStatus, "task_123", nil, "")
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Len(t, upstream.requests, 1)
			require.Equal(t, "https://relay.example/v1/videos/task_123", upstream.requests[0].URL.String())
			require.Equal(t, "done", gjson.Get(rec.Body.String(), "status").String())
			require.Equal(t, "/v1/videos/task_123/content", gjson.Get(rec.Body.String(), "video.url").String())
			require.Equal(t, "/v1/videos/task_123/content", gjson.Get(rec.Body.String(), "url").String())
			require.NotContains(t, rec.Body.String(), "relay.example")
			require.NotContains(t, rec.Body.String(), "private-account")
			require.Equal(t, 1, result.VideoCount)
			require.Equal(t, 8, result.VideoDurationSeconds)
			require.True(t, IsGrokVideoStatusBillable(rec.Body.Bytes()))
		})
	}
}

func TestForwardMuseRelayRejectsUnrelatedContentURLs(t *testing.T) {
	for _, rawURL := range []string{
		"https://external.example/v1/videos/task_123/content",
		"//external.example/v1/videos/task_123/content",
		"http://relay.example/v1/videos/task_123/content",
		"https://relay.example:444/v1/videos/task_123/content",
		"https://user:password@relay.example/v1/videos/task_123/content",
		"/v1/videos/another_task/content",
		"/v1/videos/task_123/content?token=secret",
		"/v1/videos/task_123/content?",
		"/v1/videos/task_123/content#fragment",
		"/v1/videos/task_123/content#",
		"/v1/videos/task_123/%63ontent",
		"/v1/videos/task_123/%2563ontent",
		"/v1/videos/task_123/content\\other",
		"/v1/videos/task_123/../another_task/content",
		"/v1/videos/task_123/content/",
		"/v1/media/output.mp4",
		"v1/videos/task_123/content",
	} {
		t.Run(rawURL, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{
				"id": "task_123", "status": "done", "video": map[string]string{"url": rawURL},
			})
			require.NoError(t, err)
			upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(string(body))}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(http.MethodGet, "https://api.example/v1/videos/task_123/content", nil)
			_, err = svc.ForwardGrokMedia(museTestLookupContext(), c, museRelayTestAccount(), GrokMediaEndpointVideoContent, "task_123", nil, "")
			require.Error(t, err)
			require.Equal(t, http.StatusBadGateway, rec.Code)
			require.Equal(t, "muse_invalid_response", gjson.Get(rec.Body.String(), "error.code").String())
			require.Len(t, upstream.requests, 1)
		})
	}
}

func TestForwardMuseRelayContentStreamsRangeAndUsesStandardPathFallback(t *testing.T) {
	for _, statusBody := range []string{
		`{"id":"task_123","status":"done"}`,
		`{"id":"task_123","status":"done","video":{"url":"/v1/videos/task_123/content"}}`,
	} {
		t.Run(statusBody, func(t *testing.T) {
			upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
				grokMediaContentStatusResponse(statusBody),
				{StatusCode: http.StatusPartialContent, Header: http.Header{
					"Content-Type": {"video/mp4"}, "Content-Range": {"bytes 0-4/10"},
					"Content-Length": {"5"}, "Accept-Ranges": {"bytes"}, "Set-Cookie": {"private-cookie"},
				}, Body: io.NopCloser(strings.NewReader("video"))},
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(http.MethodGet, "https://api.example/v1/videos/task_123/content", map[string]string{"Range": "bytes=0-4"})
			result, err := svc.ForwardGrokMedia(museTestLookupContext(), c, museRelayTestAccount(), GrokMediaEndpointVideoContent, "task_123", nil, "")
			require.NoError(t, err)
			require.Equal(t, http.StatusPartialContent, rec.Code)
			require.Equal(t, "video", rec.Body.String())
			require.Equal(t, "bytes 0-4/10", rec.Header().Get("Content-Range"))
			require.Equal(t, "5", rec.Header().Get("Content-Length"))
			require.Equal(t, "bytes", rec.Header().Get("Accept-Ranges"))
			require.Empty(t, rec.Header().Get("Set-Cookie"))
			require.Len(t, upstream.requests, 2)
			require.Equal(t, "https://relay.example/v1/videos/task_123/content", upstream.requests[1].URL.String())
			require.Equal(t, "bytes=0-4", upstream.requests[1].Header.Get("Range"))
			require.Equal(t, "*/*", upstream.requests[1].Header.Get("Accept"))
			for _, req := range upstream.requests {
				require.Equal(t, "Bearer upstream-key", req.Header.Get("Authorization"))
				require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
			}
			require.Equal(t, 1, result.VideoCount)
		})
	}
}

func TestForwardMuseRelayRejectsRedirectsAndHTML(t *testing.T) {
	for _, tc := range []struct {
		name      string
		endpoint  GrokMediaEndpoint
		response  *http.Response
		wantCount int
	}{
		{"create redirect", GrokMediaEndpointVideosGenerations, &http.Response{
			StatusCode: http.StatusFound, Header: http.Header{"Location": {"https://external.example"}},
			Body: io.NopCloser(strings.NewReader("")),
		}, 1},
		{"create HTML", GrokMediaEndpointVideosGenerations, &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/html"}},
			Body: io.NopCloser(strings.NewReader("<html>Login</html>")),
		}, 1},
		{"content redirect", GrokMediaEndpointVideoContent, &http.Response{
			StatusCode: http.StatusFound, Header: http.Header{"Location": {"https://external.example/video.mp4"}},
			Body: io.NopCloser(strings.NewReader("")),
		}, 2},
		{"content HTML", GrokMediaEndpointVideoContent, &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/html"}},
			Body: io.NopCloser(strings.NewReader("<html>Login</html>")),
		}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &grokMediaContentUpstreamStub{response: tc.response}
			requestID, contentType, method := "", "application/json", http.MethodPost
			var ctx context.Context = context.Background()
			body := []byte(`{"model":"muse-video","prompt":"a sunrise","duration":6}`)
			target := "https://api.example/v1/videos"
			if tc.endpoint == GrokMediaEndpointVideoContent {
				upstream.responses = []*http.Response{grokMediaContentStatusResponse(`{"id":"task_123","status":"done"}`), tc.response}
				ctx, requestID, contentType, method, body = museTestLookupContext(), "task_123", "", http.MethodGet, nil
				target += "/task_123/content"
			}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(method, target, nil)
			_, err := svc.ForwardGrokMedia(ctx, c, museRelayTestAccount(), tc.endpoint, requestID, body, contentType)
			require.Error(t, err)
			require.Equal(t, http.StatusBadGateway, rec.Code)
			require.Len(t, upstream.requests, tc.wantCount)
			require.NotContains(t, rec.Body.String(), "external.example")
			require.NotContains(t, rec.Body.String(), "<html>")
		})
	}
}

func TestForwardMuseRelayContentPreservesRangeNotSatisfiable(t *testing.T) {
	upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
		grokMediaContentStatusResponse(`{"id":"task_123","status":"done"}`),
		{StatusCode: http.StatusRequestedRangeNotSatisfiable, Header: http.Header{
			"Content-Type": {"text/plain"}, "Content-Length": {"11"},
			"Content-Range": {"bytes */100"}, "Accept-Ranges": {"bytes"},
		}, Body: io.NopCloser(strings.NewReader("bad-range!!"))},
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	c, rec := grokMediaContentTestContext(http.MethodGet, "https://api.example/v1/videos/task_123/content", map[string]string{"Range": "bytes=500-600"})
	result, err := svc.ForwardGrokMedia(museTestLookupContext(), c, museRelayTestAccount(), GrokMediaEndpointVideoContent, "task_123", nil, "")
	require.NoError(t, err)
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, rec.Code)
	require.Equal(t, "bad-range!!", rec.Body.String())
	require.Equal(t, "text/plain", rec.Header().Get("Content-Type"))
	require.Equal(t, "11", rec.Header().Get("Content-Length"))
	require.Equal(t, "bytes */100", rec.Header().Get("Content-Range"))
	require.Equal(t, "bytes", rec.Header().Get("Accept-Ranges"))
	require.Len(t, upstream.requests, 2)
	require.Equal(t, "bytes=500-600", upstream.requests[1].Header.Get("Range"))
	require.Equal(t, "https://relay.example/v1/videos/task_123/content", upstream.requests[1].URL.String())
	require.Equal(t, 1, result.VideoCount)
}

func TestForwardMuseRelayLookupRequiresStatusAndNormalizesExpired(t *testing.T) {
	for _, tc := range []struct {
		name       string
		response   string
		wantStatus int
		wantState  string
	}{
		{"missing status", `{"id":"task_123"}`, http.StatusBadGateway, ""},
		{"expired task", `{"request_id":"task_123","status":"expired"}`, http.StatusOK, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(tc.response)}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			c, rec := grokMediaContentTestContext(http.MethodGet, "https://api.example/v1/videos/task_123", nil)
			result, err := svc.ForwardGrokMedia(museTestLookupContext(), c, museRelayTestAccount(), GrokMediaEndpointVideoStatus, "task_123", nil, "")
			require.Equal(t, tc.wantStatus, rec.Code)
			require.Len(t, upstream.requests, 1)
			if tc.wantState == "" {
				require.Error(t, err)
				require.Equal(t, "muse_invalid_response", gjson.Get(rec.Body.String(), "error.code").String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantState, gjson.Get(rec.Body.String(), "status").String())
			require.Equal(t, "muse_generation_failed", gjson.Get(rec.Body.String(), "error.code").String())
			require.Zero(t, result.VideoCount)
		})
	}
}
