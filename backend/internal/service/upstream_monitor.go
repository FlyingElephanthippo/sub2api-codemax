package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// UpstreamMetrics contains only aggregates. Missing measurements are null, while
// zero measured tokens or a zero cache-hit rate retain their numerical meaning.
type UpstreamMetrics struct {
	Requests         int64    `json:"requests"`
	InputTokens      int64    `json:"input_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	CacheHitRate     *float64 `json:"cache_hit_rate"`
	TTFTSamples      int64    `json:"ttft_samples"`
	TTFTP50Ms        *float64 `json:"ttft_p50_ms"`
	TTFTP95Ms        *float64 `json:"ttft_p95_ms"`
	TPSSamples       int64    `json:"tps_samples"`
	TTFBSamples      int64    `json:"ttfb_samples"`
	TTFBP50Ms        *float64 `json:"ttfb_p50_ms"`
	TTFBP95Ms        *float64 `json:"ttfb_p95_ms"`
	OutputTPS        *float64 `json:"output_tps"`
}

type UpstreamAccount struct {
	AccountID int64                 `json:"account_id"`
	Name      string                `json:"name"`
	Platform  string                `json:"platform"`
	Deleted   bool                  `json:"deleted"`
	Quota     *UpstreamMonitorQuota `json:"quota,omitempty"`
	UpstreamMetrics
}

type UpstreamMonitor struct {
	Window      string            `json:"window"`
	WindowStart time.Time         `json:"window_start"`
	AsOf        time.Time         `json:"as_of"`
	Totals      UpstreamMetrics   `json:"totals"`
	Accounts    []UpstreamAccount `json:"accounts"`
}

func (s *UsageService) GetUpstreamMonitor(ctx context.Context, window string) (*UpstreamMonitor, error) {
	var duration time.Duration
	switch window {
	case "1h":
		duration = time.Hour
	case "6h":
		duration = 6 * time.Hour
	case "24h":
		duration = 24 * time.Hour
	case "7d":
		duration = 7 * 24 * time.Hour
	default:
		return nil, infraerrors.BadRequest("INVALID_WINDOW", "window must be 1h, 6h, 24h or 7d")
	}
	end := time.Now().UTC()
	start := end.Add(-duration)
	accounts, totals, err := s.usageRepo.GetUpstreamMetrics(ctx, start, end)
	if err != nil {
		return nil, err
	}
	return &UpstreamMonitor{Window: window, WindowStart: start, AsOf: end, Totals: totals, Accounts: accounts}, nil
}
