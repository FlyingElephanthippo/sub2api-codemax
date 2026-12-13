package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Provider wallets, key allowances and locally configured budgets have different scopes.
type UpstreamMonitorQuota struct {
	CanQuery          bool                  `json:"can_query"`
	Balances          []UpstreamBalance     `json:"balances,omitempty"`
	Windows           []UpstreamQuotaWindow `json:"windows,omitempty"`
	LocalRemainingUSD *float64              `json:"local_remaining_usd,omitempty"`
}

type UpstreamBalance struct {
	Source    string                `json:"source"`
	Amount    *float64              `json:"amount"`
	Unlimited bool                  `json:"unlimited,omitempty"`
	Currency  string                `json:"currency"`
	UpdatedAt *time.Time            `json:"updated_at,omitempty"`
	Windows   []UpstreamQuotaWindow `json:"windows,omitempty"`
}

type UpstreamQuotaWindow struct {
	Window           string     `json:"window"`
	Unit             string     `json:"unit,omitempty"`
	Remaining        *float64   `json:"remaining,omitempty"`
	Limit            *float64   `json:"limit,omitempty"`
	RemainingPercent float64    `json:"remaining_percent"`
	UpdatedAt        *time.Time `json:"updated_at,omitempty"`
	ResetAt          *time.Time `json:"reset_at,omitempty"`
}

type upstreamRateLimit struct {
	Window    string       `json:"window"`
	Unit      string       `json:"unit"`
	Limit     *json.Number `json:"limit"`
	Remaining *json.Number `json:"remaining"`
	ResetAt   *time.Time   `json:"reset_at"`
}

var (
	errRemainingUnsupported = infraerrors.BadRequest("UPSTREAM_REMAINING_UNSUPPORTED", "This upstream does not expose a supported balance or allowance")
	errRemainingUnavailable = infraerrors.New(http.StatusBadGateway, "UPSTREAM_REMAINING_UNAVAILABLE", "The upstream balance could not be read")
)

// QueryUpstreamRemaining uses only the existing account identity and its configured proxy.
func (s *AccountTestService) QueryUpstreamRemaining(ctx context.Context, account *Account) (*UpstreamBalance, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, errRemainingUnavailable
	}
	if account == nil || account.Type != AccountTypeAPIKey {
		return nil, errRemainingUnsupported
	}
	base := strings.TrimSpace(account.GetCredential("base_url"))
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errRemainingUnsupported
	}
	stableFast := strings.EqualFold(u.Host, "pro.stablefastai.com") && (u.EscapedPath() == "" || u.EscapedPath() == "/" || strings.TrimRight(u.EscapedPath(), "/") == "/v1")
	if !stableFast {
		snapshot := decodeUpstreamBillingProbeSnapshot(account.Extra)
		if snapshot == nil || snapshot.Status != UpstreamBillingProbeStatusOK || (account.RoutesProtocolByInbound() && account.IsAdaptiveAPIProtocol()) {
			return nil, errRemainingUnsupported
		}
	}
	normalized, err := s.validateUpstreamBaseURL(base)
	if err != nil || account.GetCredential("api_key") == "" {
		return nil, errRemainingUnavailable
	}
	proxyURL := ""
	if account.ProxyID != nil {
		if account.Proxy == nil || account.Proxy.ID != *account.ProxyID {
			return nil, errRemainingUnavailable
		}
		proxyURL = account.Proxy.URL()
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ctx = WithHTTPUpstreamRedirectsDisabled(WithHTTPUpstreamPublicHostsOnly(ctx))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIEndpointURL(normalized, "/v1/usage"), nil)
	if err != nil {
		return nil, errRemainingUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+account.GetCredential("api_key"))
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil || resp == nil || resp.Body == nil {
		return nil, errRemainingUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errRemainingUnsupported
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errRemainingUnavailable
	}
	const maxBytes = 512 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes {
		return nil, errRemainingUnavailable
	}
	return parseUpstreamRemaining(body, stableFast, time.Now().UTC())
}

func parseUpstreamRemaining(body []byte, stableFast bool, observed time.Time) (*UpstreamBalance, error) {
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, errRemainingUnavailable
	}
	if envelope.Code != nil {
		if *envelope.Code != 0 || len(envelope.Data) == 0 {
			return nil, errRemainingUnavailable
		}
		body = envelope.Data
	}
	var usage struct {
		Mode         string       `json:"mode"`
		Balance      *json.Number `json:"balance"`
		Unit         string       `json:"unit"`
		Remaining    *json.Number `json:"remaining"`
		Subscription *struct{}    `json:"subscription"`
		Quota        *struct {
			Remaining *json.Number `json:"remaining"`
			Unit      string       `json:"unit"`
		} `json:"quota"`
		RateLimits []upstreamRateLimit `json:"rate_limits"`
	}
	if err := json.Unmarshal(body, &usage); err != nil {
		return nil, errRemainingUnavailable
	}
	var windows []UpstreamQuotaWindow
	if usage.Mode == "quota_limited" {
		windows = buildRateLimitWindows(usage.RateLimits, observed)
	}
	var amount *json.Number
	source, currency := "", usage.Unit
	switch {
	case usage.Mode == "quota_limited" && usage.Quota != nil:
		source, amount, currency = "key_quota", usage.Quota.Remaining, usage.Quota.Unit
	case usage.Mode == "unrestricted" && usage.Subscription != nil:
		source, amount = "subscription", usage.Remaining
	case usage.Mode == "quota_limited" && len(windows) > 0:
		return &UpstreamBalance{Source: "key_quota", UpdatedAt: &observed, Windows: windows}, nil
	case (usage.Mode == "unrestricted" || (stableFast && usage.Mode == "")) && usage.Balance != nil:
		source, amount = "wallet", usage.Balance
		if stableFast && currency == "" {
			currency = "USD"
		}
	}
	if amount == nil || !ValidMonitorCurrency(currency) {
		if len(windows) > 0 {
			return &UpstreamBalance{Source: "key_quota", UpdatedAt: &observed, Windows: windows}, nil
		}
		return nil, errRemainingUnsupported
	}
	value, err := amount.Float64()
	if err != nil {
		return nil, errRemainingUnavailable
	}
	balance := &UpstreamBalance{Source: source, Currency: currency, UpdatedAt: &observed, Windows: windows}
	if source == "subscription" && value == -1 {
		balance.Unlimited = true
	} else if source != "wallet" && value < 0 {
		return nil, errRemainingUnsupported
	} else {
		balance.Amount = &value
	}
	return balance, nil
}

func buildRateLimitWindows(rateLimits []upstreamRateLimit, observed time.Time) []UpstreamQuotaWindow {
	windows := make([]UpstreamQuotaWindow, 0, len(rateLimits))
	for _, rateLimit := range rateLimits {
		switch rateLimit.Window {
		case "5h", "1d", "7d":
		default:
			continue
		}
		if rateLimit.Limit == nil || rateLimit.Remaining == nil {
			continue
		}
		limit, limitErr := rateLimit.Limit.Float64()
		remaining, remainingErr := rateLimit.Remaining.Float64()
		if limitErr != nil || remainingErr != nil || limit <= 0 || remaining < 0 {
			continue
		}
		remainingPercent := remaining / limit * 100
		if remainingPercent < 0 {
			remainingPercent = 0
		} else if remainingPercent > 100 {
			remainingPercent = 100
		}
		windows = append(windows, UpstreamQuotaWindow{
			Window:           rateLimit.Window,
			Unit:             strings.TrimSpace(rateLimit.Unit),
			Remaining:        &remaining,
			Limit:            &limit,
			RemainingPercent: remainingPercent,
			UpdatedAt:        &observed,
			ResetAt:          rateLimit.ResetAt,
		})
	}
	return windows
}

func ValidMonitorCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for _, c := range currency {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
