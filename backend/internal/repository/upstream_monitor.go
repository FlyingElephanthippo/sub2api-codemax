package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// GROUPING SETS computes site-wide percentiles from the same underlying samples
// as the account rows. An average of account percentiles would skew the result.
const upstreamMonitorSQL = `
WITH samples AS (
    SELECT account_id, input_tokens, cache_read_tokens, cache_creation_tokens,
           output_tokens, duration_ms, first_token_ms, upstream_ttfb_ms,
           CASE WHEN request_type BETWEEN 1 AND 5 THEN request_type
                WHEN openai_ws_mode THEN 3 WHEN stream THEN 2 ELSE 1 END AS effective_type,
           COALESCE(image_count, 0) = 0 AND COALESCE(image_output_tokens, 0) = 0
             AND COALESCE(video_count, 0) = 0 AND COALESCE(billing_mode, '') NOT IN ('image', 'video') AS is_text
    FROM usage_logs WHERE created_at >= $1 AND created_at < $2
), measured AS (
    SELECT *, is_text AND upstream_ttfb_ms >= 0
                  AND (duration_ms IS NULL OR upstream_ttfb_ms <= duration_ms) AS has_ttfb,
              is_text AND effective_type IN (2, 3) AND first_token_ms >= 0
                  AND (duration_ms IS NULL OR first_token_ms <= duration_ms) AS has_ttft,
              is_text AND effective_type IN (1, 2, 3, 4) AND output_tokens > 0 AND duration_ms > 0 AS has_tps
    FROM samples
), stats AS (
    SELECT account_id, GROUPING(account_id) = 1 AS is_total, COUNT(*) AS requests,
           SUM(input_tokens) AS input_tokens, SUM(cache_read_tokens) AS cache_read_tokens,
           SUM(cache_creation_tokens) AS cache_write_tokens,
           COUNT(*) FILTER (WHERE has_ttfb) AS ttfb_samples,
           percentile_cont(ARRAY[0.5, 0.95]) WITHIN GROUP (ORDER BY upstream_ttfb_ms)
               FILTER (WHERE has_ttfb) AS ttfb_ms,
           COUNT(*) FILTER (WHERE has_ttft) AS ttft_samples,
           percentile_cont(ARRAY[0.5, 0.95]) WITHIN GROUP (ORDER BY first_token_ms)
               FILTER (WHERE has_ttft) AS ttft_ms,
           COUNT(*) FILTER (WHERE has_tps) AS tps_samples,
           (SUM(output_tokens) FILTER (WHERE has_tps))::double precision * 1000 /
               NULLIF(SUM(duration_ms) FILTER (WHERE has_tps), 0) AS output_tps
    FROM measured GROUP BY GROUPING SETS ((account_id), ())
)
SELECT COALESCE(s.is_total, false), COALESCE(a.id, s.account_id, 0),
       COALESCE(a.name, ''), COALESCE(a.platform, ''), a.id IS NULL OR a.deleted_at IS NOT NULL,
       CASE WHEN a.id IS NOT NULL AND a.deleted_at IS NULL THEN (` + upstreamMonitorQuotaSQL + `) END,
       COALESCE(s.requests, 0), COALESCE(s.input_tokens, 0), COALESCE(s.cache_read_tokens, 0),
       COALESCE(s.cache_write_tokens, 0), s.cache_read_tokens::double precision /
           NULLIF(s.input_tokens + s.cache_read_tokens + s.cache_write_tokens, 0),
       COALESCE(s.ttfb_samples, 0), s.ttfb_ms[1], s.ttfb_ms[2],
       COALESCE(s.ttft_samples, 0), s.ttft_ms[1], s.ttft_ms[2], COALESCE(s.tps_samples, 0), s.output_tps
FROM stats s FULL JOIN accounts a ON a.id = s.account_id
WHERE a.deleted_at IS NULL OR s.account_id IS NOT NULL
ORDER BY COALESCE(s.is_total, false) DESC, COALESCE(s.requests, 0) DESC, COALESCE(a.id, s.account_id)`

func (r *usageLogRepository) GetUpstreamMetrics(ctx context.Context, start, end time.Time) ([]service.UpstreamAccount, service.UpstreamMetrics, error) {
	var totals service.UpstreamMetrics
	rows, err := r.sql.QueryContext(ctx, upstreamMonitorSQL, start, end)
	if err != nil {
		return nil, totals, err
	}
	defer func() { _ = rows.Close() }()

	accounts := make([]service.UpstreamAccount, 0)
	for rows.Next() {
		var row service.UpstreamAccount
		var isTotal bool
		var quota []byte
		err := rows.Scan(&isTotal, &row.AccountID, &row.Name, &row.Platform, &row.Deleted, &quota,
			&row.Requests, &row.InputTokens, &row.CacheReadTokens, &row.CacheWriteTokens, &row.CacheHitRate,
			&row.TTFBSamples, &row.TTFBP50Ms, &row.TTFBP95Ms,
			&row.TTFTSamples, &row.TTFTP50Ms, &row.TTFTP95Ms, &row.TPSSamples, &row.OutputTPS)
		if err != nil {
			return nil, totals, err
		}
		if isTotal {
			totals = row.UpstreamMetrics
			continue
		}
		row.Quota = decodeUpstreamMonitorQuota(quota)
		accounts = append(accounts, row)
	}
	return accounts, totals, rows.Err()
}
