package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type upstreamMonitorUsers struct{ service.UserRepository }

func (upstreamMonitorUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	role := service.RoleUser
	if id == 2 {
		role = service.RoleAdmin
	}
	return &service.User{ID: id, Role: role, Status: service.StatusActive}, nil
}

func (upstreamMonitorUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

type upstreamMonitorTestRepo struct {
	service.UsageLogRepository
	reads int
}

func (r *upstreamMonitorTestRepo) GetUpstreamMetrics(context.Context, time.Time, time.Time) ([]service.UpstreamAccount, service.UpstreamMetrics, error) {
	r.reads++
	return []service.UpstreamAccount{{AccountID: 21, Name: "test upstream"}}, service.UpstreamMetrics{}, nil
}

func TestUpstreamMonitorAdminRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := upstreamMonitorUsers{}
	userService := service.NewUserService(users, nil, nil, nil)
	authService := service.NewAuthService(nil, nil, nil, nil, &config.Config{
		JWT: config.JWTConfig{Secret: "upstream-monitor-test", ExpireHour: 1},
	}, nil, nil, nil, nil, nil, nil, nil, nil)
	usageRepo := &upstreamMonitorTestRepo{}
	usageHandler := adminhandler.NewUsageHandler(service.NewUsageService(usageRepo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	RegisterAdminRoutes(router.Group("/api/v1"), &handler.Handlers{Admin: &handler.AdminHandlers{Usage: usageHandler}},
		middleware.NewAdminAuthMiddleware(authService, userService, nil, nil), func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() }, nil, nil)
	request := func(id int64, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if id > 0 {
			user, err := users.GetByID(req.Context(), id)
			require.NoError(t, err)
			token, err := authService.GenerateToken(req.Context(), user)
			require.NoError(t, err)
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	get := func(id int64, query string) *httptest.ResponseRecorder {
		return request(id, http.MethodGet, "/api/v1/admin/usage/upstreams"+query)
	}
	require.Equal(t, http.StatusUnauthorized, get(0, "").Code)
	require.Equal(t, http.StatusForbidden, get(1, "").Code)
	const balancePath = "/api/v1/admin/accounts/1/upstream-remaining"
	require.Equal(t, http.StatusUnauthorized, request(0, http.MethodPost, balancePath).Code)
	require.Equal(t, http.StatusForbidden, request(1, http.MethodPost, balancePath).Code)
	require.Equal(t, http.StatusBadRequest, get(2, "?window=60d").Code)
	require.Zero(t, usageRepo.reads)
	for _, tc := range []struct {
		query  string
		window string
		length time.Duration
	}{
		{"", "24h", 24 * time.Hour}, {"?window=1h", "1h", time.Hour},
		{"?window=6h", "6h", 6 * time.Hour}, {"?window=7d", "7d", 7 * 24 * time.Hour},
	} {
		w := get(2, tc.query)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		var envelope struct{ Data service.UpstreamMonitor }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		require.Equal(t, tc.window, envelope.Data.Window)
		require.Equal(t, tc.length, envelope.Data.AsOf.Sub(envelope.Data.WindowStart))
		require.Len(t, envelope.Data.Accounts, 1)
		require.Contains(t, w.Body.String(), `"output_tps":null`)
		require.Contains(t, w.Body.String(), `"cache_hit_rate":null`)
		require.Contains(t, w.Body.String(), `"ttft_p50_ms":null`)
		require.Contains(t, w.Body.String(), `"ttfb_p95_ms":null`)
		require.Contains(t, w.Body.String(), `"ttfb_samples":0`)
	}
	require.Equal(t, http.StatusOK, get(2, "?window=24h").Code)
	require.Equal(t, 4, usageRepo.reads)
}
