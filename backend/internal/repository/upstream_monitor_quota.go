package repository

import (
	"encoding/json"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Only these observations cross the database boundary. In particular, neither
// credentials, base URLs, proxy settings nor the full extra document are selected.
const upstreamMonitorQuotaSQL = `jsonb_strip_nulls(jsonb_build_object(
    'can_query', a.type = 'apikey' AND (
        lower(trim(trailing '/' from trim(a.credentials->>'base_url'))) IN ('https://pro.stablefastai.com', 'https://pro.stablefastai.com/v1') OR
        (a.extra #>> '{upstream_billing_probe,status}' = 'ok' AND trim(a.credentials->>'base_url') ~ '^https://[^/@?#[:space:]]+(/[^?#[:space:]]*)?$'
            AND COALESCE(a.credentials->>'api_protocol','') <> 'adaptive')),
    'balances', CASE WHEN a.platform IN ('deepseek','kimi') AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') <> 'coding' THEN a.extra->(a.platform || '_balances') END,
    'balance', CASE WHEN a.platform IN ('deepseek','kimi') AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') <> 'coding' THEN a.extra->(a.platform || '_balance') END,
    'currency', CASE WHEN a.platform IN ('deepseek','kimi') AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') <> 'coding' THEN a.extra->(a.platform || '_balance_currency') END,
    'balance_at', CASE WHEN a.platform IN ('deepseek','kimi') AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') <> 'coding' THEN a.extra->(a.platform || '_balance_updated_at') END,
    'local_limit', CASE WHEN a.type IN ('apikey','bedrock','service_account') THEN a.extra->'quota_limit' END,
    'local_used', CASE WHEN a.type IN ('apikey','bedrock','service_account') THEN a.extra->'quota_used' END,
    'codex_5h', CASE WHEN a.platform = 'openai' AND a.type = 'oauth' AND a.parent_account_id IS NULL THEN a.extra->'codex_5h_used_percent' END,
    'codex_7d', CASE WHEN a.platform = 'openai' AND a.type = 'oauth' AND a.parent_account_id IS NULL THEN a.extra->'codex_7d_used_percent' END,
    'codex_at', a.extra->'codex_usage_updated_at', 'codex_reset_5h', a.extra->'codex_5h_reset_at', 'codex_reset_7d', a.extra->'codex_7d_reset_at',
    'claude_5h', CASE WHEN a.platform = 'anthropic' AND a.type IN ('oauth','setup-token') THEN a.extra->'session_window_utilization' END,
    'claude_weekly', CASE WHEN a.platform = 'anthropic' AND a.type IN ('oauth','setup-token') THEN a.extra->'passive_usage_7d_utilization' END,
    'claude_at', a.extra->'passive_usage_sampled_at', 'claude_reset_5h', a.session_window_end, 'claude_reset_weekly', a.extra->'passive_usage_7d_reset',
    'kimi_5h', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_5h_used_percent' END,
    'kimi_weekly', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_weekly_used_percent' END,
    'kimi_monthly', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_monthly_used_percent' END,
    'kimi_at', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_usage_updated_at' END,
    'kimi_reset_5h', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_5h_reset_at' END,
    'kimi_reset_weekly', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_weekly_reset_at' END,
    'kimi_reset_monthly', CASE WHEN a.platform = 'kimi' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'kimi_monthly_reset_at' END,
    'zhipu_5h', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_5h_used_percent' END,
    'zhipu_weekly', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_weekly_used_percent' END,
    'zhipu_monthly', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_monthly_used_percent' END,
    'zhipu_at', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_usage_updated_at' END,
    'zhipu_reset_5h', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_5h_reset_at' END,
    'zhipu_reset_weekly', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_weekly_reset_at' END,
    'zhipu_reset_monthly', CASE WHEN a.platform = 'zhipu' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'zhipu_monthly_reset_at' END,
    'minimax_5h', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_5h_used_percent' END,
    'minimax_weekly', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_weekly_used_percent' END,
    'minimax_monthly', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_monthly_used_percent' END,
    'minimax_at', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_usage_updated_at' END,
    'minimax_reset_5h', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_5h_reset_at' END,
    'minimax_reset_weekly', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_weekly_reset_at' END,
    'minimax_reset_monthly', CASE WHEN a.platform = 'minimax' AND a.type = 'apikey' AND a.credentials->>'account_mode' = 'coding' THEN a.extra->'minimax_monthly_reset_at' END
) || jsonb_build_object(
    'opencode_go_5h', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_5h_used_percent' END,
    'opencode_go_weekly', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_weekly_used_percent' END,
    'opencode_go_monthly', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_monthly_used_percent' END,
    'opencode_go_at', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_usage_updated_at' END,
    'opencode_go_reset_5h', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_5h_reset_at' END,
    'opencode_go_reset_weekly', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_weekly_reset_at' END,
    'opencode_go_reset_monthly', CASE WHEN a.platform = 'opencode_go' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','go') <> 'zen' THEN a.extra->'opencode_go_monthly_reset_at' END,
    'command_code_5h', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_5h_used_percent' END,
    'command_code_weekly', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_weekly_used_percent' END,
    'command_code_monthly', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_monthly_used_percent' END,
    'command_code_at', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_usage_updated_at' END,
    'command_code_reset_5h', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_5h_reset_at' END,
    'command_code_reset_weekly', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_weekly_reset_at' END,
    'command_code_reset_monthly', CASE WHEN a.platform = 'command_code' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.commandcode.ai/provider/v1') ~* '^https://api\.commandcode\.ai(:443)?(/|$)' THEN a.extra->'command_code_monthly_reset_at' END,
    'cline_5h', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_5h_used_percent' END,
    'cline_weekly', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_weekly_used_percent' END,
    'cline_monthly', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_monthly_used_percent' END,
    'cline_at', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_usage_updated_at' END,
    'cline_reset_5h', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_5h_reset_at' END,
    'cline_reset_weekly', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_weekly_reset_at' END,
    'cline_reset_monthly', CASE WHEN a.platform = 'cline' AND a.type = 'apikey' AND COALESCE(NULLIF(trim(a.credentials->>'base_url'),''),'https://api.cline.bot/api/v1') ~* '^https://api\.cline\.bot(:443)?(/|$)' THEN a.extra->'cline_monthly_reset_at' END,
    'cn_5h', CASE WHEN a.platform = 'deepseek' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') = 'coding' THEN a.extra->'deepseek_5h_used_percent' END,
    'cn_weekly', CASE WHEN a.platform = 'deepseek' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') = 'coding' THEN a.extra->'deepseek_weekly_used_percent' END,
    'cn_at', CASE WHEN a.platform = 'deepseek' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') = 'coding' THEN a.extra->'deepseek_usage_updated_at' END,
    'cn_reset_5h', CASE WHEN a.platform = 'deepseek' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') = 'coding' THEN a.extra->'deepseek_5h_reset_at' END,
    'cn_reset_weekly', CASE WHEN a.platform = 'deepseek' AND a.type = 'apikey' AND COALESCE(a.credentials->>'account_mode','') = 'coding' THEN a.extra->'deepseek_weekly_reset_at' END
))`

func observedNumber(raw json.RawMessage) (float64, bool) {
	var number *json.Number
	if len(raw) == 0 || json.Unmarshal(raw, &number) != nil || number == nil {
		return 0, false
	}
	value, err := number.Float64()
	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func observedTime(raw json.RawMessage) *time.Time {
	var stamp time.Time
	if json.Unmarshal(raw, &stamp) == nil && !stamp.IsZero() {
		return &stamp
	}
	var seconds int64
	if json.Unmarshal(raw, &seconds) == nil && seconds > 0 && seconds <= 253402300799 {
		stamp = time.Unix(seconds, 0).UTC()
		return &stamp
	}
	return nil
}

func decodeUpstreamMonitorQuota(raw []byte) *service.UpstreamMonitorQuota {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return nil
	}
	var quota service.UpstreamMonitorQuota
	_ = json.Unmarshal(fields["can_query"], &quota.CanQuery)
	if limit, ok := observedNumber(fields["local_limit"]); ok && limit > 0 {
		used, valid := observedNumber(fields["local_used"])
		if fields["local_used"] == nil || (valid && used >= 0) {
			remaining := max(0, limit-used)
			quota.LocalRemainingUSD = &remaining
		}
	}
	updated := observedTime(fields["balance_at"])
	seen := make(map[string]bool)
	addBalance := func(value, unit json.RawMessage) {
		amount, ok := observedNumber(value)
		var currency string
		if !ok || json.Unmarshal(unit, &currency) != nil || !service.ValidMonitorCurrency(currency) || seen[currency] {
			return
		}
		seen[currency] = true
		quota.Balances = append(quota.Balances, service.UpstreamBalance{Source: "wallet", Currency: currency, Amount: &amount, UpdatedAt: updated})
	}
	var entries []map[string]json.RawMessage
	_ = json.Unmarshal(fields["balances"], &entries)
	for _, entry := range entries {
		addBalance(entry["balance"], entry["currency"])
	}
	addBalance(fields["balance"], fields["currency"])
	for _, provider := range []string{"codex", "claude"} {
		windows := []string{"5h", "7d"}
		if provider == "claude" {
			windows = []string{"5h", "weekly"}
		}
		for _, window := range windows {
			used, ok := observedNumber(fields[provider+"_"+window])
			if !ok || used < 0 {
				continue
			}
			if provider == "claude" {
				used *= 100
			}
			quota.Windows = append(quota.Windows, service.UpstreamQuotaWindow{Window: window, RemainingPercent: max(0, 100-used), UpdatedAt: observedTime(fields[provider+"_at"]), ResetAt: observedTime(fields[provider+"_reset_"+window])})
		}
	}
	for _, provider := range []string{"kimi", "zhipu", "minimax", "opencode_go", "command_code", "cline"} {
		for _, window := range []string{"5h", "weekly", "monthly"} {
			used, ok := observedNumber(fields[provider+"_"+window])
			if !ok || used < 0 {
				continue
			}
			quota.Windows = append(quota.Windows, service.UpstreamQuotaWindow{
				Window:           window,
				RemainingPercent: max(0, 100-used),
				UpdatedAt:        observedTime(fields[provider+"_at"]),
				ResetAt:          observedTime(fields[provider+"_reset_"+window]),
			})
		}
	}
	for _, window := range []string{"5h", "weekly"} {
		used, ok := observedNumber(fields["cn_"+window])
		if !ok || used < 0 {
			continue
		}
		quota.Windows = append(quota.Windows, service.UpstreamQuotaWindow{
			Window:           window,
			RemainingPercent: max(0, 100-used),
			UpdatedAt:        observedTime(fields["cn_at"]),
			ResetAt:          observedTime(fields["cn_reset_"+window]),
		})
	}
	if !quota.CanQuery && len(quota.Balances) == 0 && len(quota.Windows) == 0 && quota.LocalRemainingUSD == nil {
		return nil
	}
	return &quota
}
