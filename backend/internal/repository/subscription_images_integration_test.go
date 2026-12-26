//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestImageSubscriptionConcurrentLastImageAndSettlement(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("image-count-%s@example.com", uuid.NewString()), PasswordHash: "hash"})
	group := mustCreateGroup(t, client, &service.Group{Name: "image-count-" + uuid.NewString(), Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeSubscription})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: user.ID, GroupID: &group.ID, Key: "sk-image-" + uuid.NewString(), Name: "image-count"})
	sub, err := client.UserSubscription.Create().SetUserID(user.ID).SetGroupID(group.ID).SetStartsAt(time.Now()).SetExpiresAt(time.Now().Add(time.Hour)).SetImageLimit(1).Save(ctx)
	require.NoError(t, err)
	repo := NewUserSubscriptionRepository(client).(*userSubscriptionRepository)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var admitted []string
	var unexpected []error
	for range 16 {
		wg.Go(func() {
			id, err := repo.ReserveSubscriptionImages(ctx, sub.ID, 1)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				admitted = append(admitted, id)
			} else if !errors.Is(err, service.ErrImageQuotaExceeded) {
				unexpected = append(unexpected, err)
			}
		})
	}
	wg.Wait()
	require.Empty(t, unexpected)
	require.Len(t, admitted, 1, "only one concurrent request may claim the last image")
	// Failed generation releases its hold without spending any image.
	require.NoError(t, repo.ReleaseSubscriptionImages(ctx, admitted[0]))
	hold, err := repo.ReserveSubscriptionImages(ctx, sub.ID, 1)
	require.NoError(t, err)
	billing := NewUsageBillingRepository(client, integrationDB)
	cmd := &service.UsageBillingCommand{RequestID: uuid.NewString(), APIKeyID: key.ID, UserID: user.ID, SubscriptionID: &sub.ID, ImageCount: 1, ImageReservationID: hold}
	result, err := billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	result, err = billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, result.Applied, "retries must not consume images twice")
	fresh, err := repo.GetByID(ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), fresh.ImageUsage)
	_, err = repo.ReserveSubscriptionImages(ctx, sub.ID, 1)
	require.ErrorIs(t, err, service.ErrImageQuotaExceeded)
	var holds int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT count(*) FROM subscription_image_reservations WHERE subscription_id=$1", sub.ID).Scan(&holds))
	require.Zero(t, holds, "settlement removes its reservation in the same transaction")
}

func TestImageSubscriptionPartialOutputAndExpiry(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("image-partial-%s@example.com", uuid.NewString()), PasswordHash: "hash"})
	group := mustCreateGroup(t, client, &service.Group{Name: "image-partial-" + uuid.NewString(), Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeSubscription})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: user.ID, GroupID: &group.ID, Key: "sk-image-" + uuid.NewString(), Name: "image-partial"})
	sub, err := client.UserSubscription.Create().SetUserID(user.ID).SetGroupID(group.ID).SetStartsAt(time.Now()).SetExpiresAt(time.Now().Add(time.Hour)).SetImageLimit(3).Save(ctx)
	require.NoError(t, err)
	repo := NewUserSubscriptionRepository(client).(*userSubscriptionRepository)
	_, err = repo.ReserveSubscriptionImages(ctx, sub.ID, 4)
	require.ErrorIs(t, err, service.ErrImageQuotaExceeded)
	hold, err := repo.ReserveSubscriptionImages(ctx, sub.ID, 3)
	require.NoError(t, err)
	billing := NewUsageBillingRepository(client, integrationDB)
	_, err = billing.Apply(ctx, &service.UsageBillingCommand{RequestID: uuid.NewString(), APIKeyID: key.ID, UserID: user.ID, SubscriptionID: &sub.ID, ImageCount: 2, ImageReservationID: hold})
	require.NoError(t, err)
	fresh, err := repo.GetByID(ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, int64(2), fresh.ImageUsage)
	hold, err = repo.ReserveSubscriptionImages(ctx, sub.ID, 1)
	require.NoError(t, err)
	require.NoError(t, repo.ReleaseSubscriptionImages(ctx, hold))
	_, err = client.UserSubscription.UpdateOneID(sub.ID).SetExpiresAt(time.Now().Add(-time.Second)).Save(ctx)
	require.NoError(t, err)
	_, err = repo.ReserveSubscriptionImages(ctx, sub.ID, 1)
	require.ErrorIs(t, err, service.ErrSubscriptionExpired)
}
