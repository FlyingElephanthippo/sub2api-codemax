//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUpstreamMonitorWindowAggregation(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	repo := newUsageLogRepositoryWithSQL(client, tx)
	user := mustCreateUser(t, client, &service.User{Email: "monitor-test@example.com"})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: user.ID, Key: "monitor-test", Name: "monitor"})
	active := mustCreateAccount(t, client, &service.Account{Name: "active"})
	idle := mustCreateAccount(t, client, &service.Account{Name: "idle"})
	deleted := mustCreateAccount(t, client, &service.Account{Name: "retired"})
	unused := mustCreateAccount(t, client, &service.Account{Name: "retired and idle"})
	// A fixed historical window isolates totals from the harness's other fixtures.
	start := time.Date(1998, 8, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	insert := func(account int64, at time.Time, kind, output, duration, first, images int) {
		t.Helper()
		_, err := tx.ExecContext(ctx, `INSERT INTO usage_logs
			(user_id,api_key_id,account_id,model,request_type,stream,output_tokens,duration_ms,first_token_ms,
			 image_count,input_tokens,cache_read_tokens,cache_creation_tokens,created_at)
			VALUES ($1,$2,$3,'test',$4,true,$5,$6,$7,$8,10,6,4,$9)`,
			user.ID, key.ID, account, kind, output, duration, first, images, at)
		require.NoError(t, err)
	}
	insert(active.ID, start, 2, 20, 1000, 100, 0)
	insert(active.ID, start, 1, 100, 3000, 300, 0) // sync: contributes TPS only
	insert(active.ID, start, 2, 20, 1000, 80, 1)   // image: neither latency nor TPS
	insert(active.ID, start, 2, 20, 0, 9, 0)       // invalid duration and TTFT
	insert(active.ID, end, 2, 999, 1000, 500, 0)   // exclusive upper bound
	insert(deleted.ID, start, 0, 80, 1000, 900, 0) // historical stream flag
	require.NoError(t, client.Account.DeleteOneID(deleted.ID).Exec(ctx))
	require.NoError(t, client.Account.DeleteOneID(unused.ID).Exec(ctx))
	accounts, total, err := repo.GetUpstreamMetrics(ctx, start, end)
	require.NoError(t, err)
	byID := make(map[int64]service.UpstreamAccount)
	for _, account := range accounts {
		byID[account.AccountID] = account
	}
	require.NotContains(t, byID, unused.ID)
	require.Contains(t, byID, idle.ID)
	require.Nil(t, byID[idle.ID].CacheHitRate)
	require.Nil(t, byID[idle.ID].OutputTPS)
	require.True(t, byID[deleted.ID].Deleted)
	require.Nil(t, byID[deleted.ID].Quota)
	require.EqualValues(t, 4, byID[active.ID].Requests)
	require.EqualValues(t, 5, total.Requests)
	require.EqualValues(t, 50, total.InputTokens)
	require.EqualValues(t, 30, total.CacheReadTokens)
	require.EqualValues(t, 20, total.CacheWriteTokens)
	require.InDelta(t, 0.3, *total.CacheHitRate, 1e-9)
	require.EqualValues(t, 3, total.TPSSamples)
	require.InDelta(t, 40, *total.OutputTPS, 1e-9)
	require.EqualValues(t, 2, total.TTFTSamples)
	require.InDelta(t, 500, *total.TTFTP50Ms, 1e-9)
	require.InDelta(t, 860, *total.TTFTP95Ms, 1e-9)
}
