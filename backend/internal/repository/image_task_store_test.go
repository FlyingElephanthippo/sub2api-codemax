package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestImageTaskStoreRoundTripAndTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewImageTaskStore(rdb)
	task := &service.ImageTaskRecord{
		ID:        "imgtask_123",
		UserID:    7,
		APIKeyID:  9,
		Status:    service.ImageTaskStatusProcessing,
		CreatedAt: 100,
		ExpiresAt: 200,
	}

	require.NoError(t, store.Save(context.Background(), task, 24*time.Hour))
	got, err := store.Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, task, got)
	require.Equal(t, 24*time.Hour, mr.TTL(imageTaskKey(task.ID)))
}

func TestImageTaskStoreListLimitsNewestFirst(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewImageTaskStore(rdb)
	owner := service.ImageTaskOwner{UserID: 7, APIKeyID: 9}
	ctx := t.Context()
	for _, task := range []*service.ImageTaskRecord{
		{ID: "middle", UserID: 7, APIKeyID: 9, CreatedAt: 200},
		{ID: "latest", UserID: 7, APIKeyID: 9, CreatedAt: 300},
		{ID: "earliest", UserID: 7, APIKeyID: 9, CreatedAt: 100},
		{ID: "other-key", UserID: 7, APIKeyID: 10, CreatedAt: 400},
	} {
		require.NoError(t, store.Save(ctx, task, time.Hour))
	}

	tasks, err := store.List(ctx, owner, 2)
	require.NoError(t, err)
	require.Len(t, tasks, 2)
	require.Equal(t, "latest", tasks[0].ID)
	require.Equal(t, "middle", tasks[1].ID)
}

func TestImageTaskStoreMissing(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewImageTaskStore(rdb)

	_, err := store.Get(context.Background(), "imgtask_missing")
	require.ErrorIs(t, err, service.ErrImageTaskNotFound)
}
