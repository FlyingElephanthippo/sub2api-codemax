package repository

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpstreamMonitorQuotaProjection(t *testing.T) {
	raw := []byte(`{"can_query":true,"local_limit":100,"local_used":120,"balances":[{"balance":0,"currency":"CNY"},{"balance":"-1.25","currency":"USD","private":"marker"},{"balance":3,"currency":"bad currency"}],"balance":9,"currency":"CNY","balance_at":"2026-12-09T12:00:00Z","claude_weekly":0.25,"claude_reset_weekly":1900000000,"claude_at":"invalid"}`)
	q := decodeUpstreamMonitorQuota(raw)
	require.NotNil(t, q)
	require.True(t, q.CanQuery)
	require.Zero(t, *q.LocalRemainingUSD)
	require.Len(t, q.Balances, 2)
	require.Zero(t, *q.Balances[0].Amount)
	require.Equal(t, -1.25, *q.Balances[1].Amount)
	require.NotNil(t, q.Balances[0].UpdatedAt)
	require.Len(t, q.Windows, 1)
	require.Equal(t, "weekly", q.Windows[0].Window)
	require.Equal(t, 75.0, q.Windows[0].RemainingPercent)
	require.NotNil(t, q.Windows[0].ResetAt)
	require.Nil(t, q.Windows[0].UpdatedAt)
	encoded, err := json.Marshal(q)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "marker")
	for _, bad := range []string{`null`, `[]`, `{}`, `{"local_limit":10,"local_used":"bad"}`, `{"balances":"bad","codex_5h":{},"balance":1e999,"currency":"USD"}`} {
		require.Nil(t, decodeUpstreamMonitorQuota([]byte(bad)))
	}
	limitOnly := decodeUpstreamMonitorQuota([]byte(`{"local_limit":10}`))
	require.Equal(t, 10.0, *limitOnly.LocalRemainingUSD)
}

func TestUpstreamMonitorQuotaProjectionIncludesCodingPlanWindows(t *testing.T) {
	fields := map[string]any{}
	providers := []string{"kimi", "zhipu", "minimax", "opencode_go", "command_code", "cline"}
	for _, provider := range providers {
		fields[provider+"_5h"] = 40
		fields[provider+"_weekly"] = 65
		fields[provider+"_monthly"] = 25
		fields[provider+"_at"] = "2026-12-09T12:00:00Z"
		fields[provider+"_reset_5h"] = "2026-12-09T17:00:00Z"
		fields[provider+"_reset_weekly"] = "2026-12-15T00:00:00Z"
		fields[provider+"_reset_monthly"] = "2027-01-01T00:00:00Z"
	}
	raw, err := json.Marshal(fields)
	require.NoError(t, err)
	q := decodeUpstreamMonitorQuota(raw)
	require.NotNil(t, q)
	require.Len(t, q.Windows, len(providers)*3)
	for index, provider := range providers {
		for windowIndex, window := range []string{"5h", "weekly", "monthly"} {
			quotaWindow := q.Windows[index*3+windowIndex]
			require.Equal(t, window, quotaWindow.Window, provider)
			require.Equal(t, map[string]float64{"5h": 60, "weekly": 35, "monthly": 75}[window], quotaWindow.RemainingPercent, provider)
			require.NotNil(t, quotaWindow.UpdatedAt, provider)
			require.NotNil(t, quotaWindow.ResetAt, provider)
		}
	}
}

func TestUpstreamMonitorQuotaProjectionPreservesDeepSeekCodingPlanWindows(t *testing.T) {
	q := decodeUpstreamMonitorQuota([]byte(`{"cn_5h":40,"cn_weekly":65,"cn_at":"2026-12-09T12:00:00Z","cn_reset_5h":"2026-12-09T17:00:00Z","cn_reset_weekly":"2026-12-15T00:00:00Z"}`))
	require.NotNil(t, q)
	require.Len(t, q.Windows, 2)
	require.Equal(t, "5h", q.Windows[0].Window)
	require.Equal(t, 60.0, q.Windows[0].RemainingPercent)
	require.Equal(t, "weekly", q.Windows[1].Window)
	require.Equal(t, 35.0, q.Windows[1].RemainingPercent)
	require.NotNil(t, q.Windows[0].UpdatedAt)
	require.NotNil(t, q.Windows[1].ResetAt)
}

func TestUpstreamMonitorQuotaSQLProjectsOnlySupportedCodingPlanSnapshots(t *testing.T) {
	for _, provider := range []string{"kimi", "zhipu", "minimax", "opencode_go", "command_code", "cline"} {
		for _, suffix := range []string{"5h_used_percent", "weekly_used_percent", "monthly_used_percent", "usage_updated_at", "5h_reset_at", "weekly_reset_at", "monthly_reset_at"} {
			require.Contains(t, upstreamMonitorQuotaSQL, fmt.Sprintf("%s_%s", provider, suffix))
		}
	}
	require.Contains(t, upstreamMonitorQuotaSQL, "'claude_weekly'")
	require.Contains(t, upstreamMonitorQuotaSQL, "'passive_usage_7d_utilization'")
	require.Contains(t, upstreamMonitorQuotaSQL, "'cn_5h'")
	require.Contains(t, upstreamMonitorQuotaSQL, "'cn_weekly'")
	require.Contains(t, upstreamMonitorQuotaSQL, "a.platform = 'command_code'")
	require.Contains(t, upstreamMonitorQuotaSQL, "a.platform = 'cline'")
}
