package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestUpstreamRemainingScopeAndUnits(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		body, source string
		stableFast   bool
		amount       float64
	}{
		{`{"code":0,"data":{"balance":"0"}}`, "wallet", true, 0},
		{`{"balance":-2.75}`, "wallet", true, -2.75},
		{`{"mode":"unrestricted","unit":"USD","balance":23.14,"remaining":23.14}`, "wallet", false, 23.14},
		{`{"mode":"quota_limited","remaining":30,"quota":{"unit":"USD","remaining":4.25}}`, "key_quota", false, 4.25},
		{`{"mode":"unrestricted","unit":"USD","subscription":{},"remaining":0}`, "subscription", false, 0},
	} {
		value, err := parseUpstreamRemaining([]byte(tc.body), tc.stableFast, now)
		require.NoError(t, err)
		require.Equal(t, tc.source, value.Source)
		require.Equal(t, tc.amount, *value.Amount)
		require.Equal(t, "USD", value.Currency)
		require.Equal(t, now, *value.UpdatedAt)
	}
	unlimited, err := parseUpstreamRemaining([]byte(`{"mode":"unrestricted","unit":"USD","subscription":{},"remaining":-1}`), false, now)
	require.NoError(t, err)
	require.True(t, unlimited.Unlimited)
	require.Nil(t, unlimited.Amount)
	for _, invalid := range []string{
		`{"remaining":7}`, `{"balance":15}`, `{"code":100,"data":{"balance":0}}`,
		`{"mode":"unrestricted","balance":0}`, `{"mode":"quota_limited","quota":{"remaining":5,"unit":"tokens"}}`,
		`{"mode":"unrestricted","unit":"USD","subscription":true,"remaining":3}`, `{"mode":"unrestricted","unit":"USD","balance":1e999}`,
	} {
		_, err := parseUpstreamRemaining([]byte(invalid), false, now)
		require.Error(t, err)
	}

	rateLimits, err := parseUpstreamRemaining([]byte(`{"mode":"quota_limited","rate_limits":[{"window":"5h","limit":10,"remaining":2.5,"reset_at":"2026-12-09T17:00:00Z"},{"window":"7d","limit":30,"remaining":25}]}`), false, now)
	require.NoError(t, err)
	require.Equal(t, "key_quota", rateLimits.Source)
	require.Len(t, rateLimits.Windows, 2)
	require.Equal(t, 25.0, rateLimits.Windows[0].RemainingPercent)
	require.Equal(t, 2.5, *rateLimits.Windows[0].Remaining)
	require.Equal(t, 30.0, *rateLimits.Windows[1].Limit)
	require.Empty(t, rateLimits.Currency)
	require.Empty(t, rateLimits.Windows[0].Unit)

	combined, err := parseUpstreamRemaining([]byte(`{"mode":"quota_limited","unit":"USD","quota":{"unit":"USD","remaining":4.25},"rate_limits":[{"window":"5h","unit":"tokens","limit":10,"remaining":2.5},{"window":"1d","limit":30,"remaining":25}]}`), false, now)
	require.NoError(t, err)
	require.Equal(t, "key_quota", combined.Source)
	require.Equal(t, "USD", combined.Currency)
	require.Equal(t, 4.25, *combined.Amount)
	require.Len(t, combined.Windows, 2)
	require.Equal(t, "tokens", combined.Windows[0].Unit)
	require.Empty(t, combined.Windows[1].Unit)
	require.Equal(t, 25.0, combined.Windows[0].RemainingPercent)

	// A missing quota currency must not hide otherwise valid window data.
	windowOnly, err := parseUpstreamRemaining([]byte(`{"mode":"quota_limited","quota":{"remaining":4},"rate_limits":[{"window":"1d","limit":10,"remaining":5}]}`), false, now)
	require.NoError(t, err)
	require.Nil(t, windowOnly.Amount)
	require.Len(t, windowOnly.Windows, 1)
}

type remainingHTTPStub struct {
	HTTPUpstream
	request *http.Request
	status  int
	body    string
}

func (s *remainingHTTPStub) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	s.request = req
	return &http.Response{StatusCode: s.status, Body: io.NopCloser(strings.NewReader(s.body))}, nil
}

func TestUpstreamRemainingTransport(t *testing.T) {
	up := &remainingHTTPStub{status: 200, body: `{"balance":0,"usage":{"marker":"private-field"}}`}
	svc := &AccountTestService{cfg: &config.Config{}, httpUpstream: up}
	account := &Account{ID: 42, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://pro.stablefastai.com/v1/"}}
	value, err := svc.QueryUpstreamRemaining(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "https://pro.stablefastai.com/v1/usage", up.request.URL.String())
	require.Equal(t, http.MethodGet, up.request.Method)
	require.Equal(t, "Bearer fixture", up.request.Header.Get("Authorization"))
	require.True(t, HTTPUpstreamRedirectsDisabled(up.request.Context()))
	require.True(t, HTTPUpstreamPublicHostsOnly(up.request.Context()))
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private-field")
	up.status, up.body = 302, "private-response"
	_, err = svc.QueryUpstreamRemaining(context.Background(), account)
	require.ErrorIs(t, err, errRemainingUnavailable)
	require.NotContains(t, err.Error(), "private-response")
	up.status = 404
	_, err = svc.QueryUpstreamRemaining(context.Background(), account)
	require.ErrorIs(t, err, errRemainingUnsupported)
	for _, raw := range []string{"http://pro.stablefastai.com", "https://pro.stablefastai.com.example.test", "https://pro.stablefastai.com@other.test", "https://pro.stablefastai.com/v1?foo=bar", "https://other.example.test"} {
		up.request = nil
		account.Credentials["base_url"] = raw
		_, err := svc.QueryUpstreamRemaining(context.Background(), account)
		require.Error(t, err)
		require.Nil(t, up.request)
	}
	account.Extra = map[string]any{UpstreamBillingProbeExtraKey: map[string]any{"status": "ok"}}
	up.status, up.body = 200, `{"mode":"quota_limited","quota":{"remaining":6,"unit":"USD"}}`
	value, err = svc.QueryUpstreamRemaining(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "key_quota", value.Source)
	require.Equal(t, "https://other.example.test/v1/usage", up.request.URL.String())
}
