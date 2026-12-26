package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/usersubscription"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
)

func (r *userSubscriptionRepository) ReserveSubscriptionImages(ctx context.Context, subscriptionID, count int64) (string, error) {
	if count <= 0 || count > service.MaxSubscriptionImages {
		return "", service.ErrImageQuotaExceeded
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	sub, err := tx.UserSubscription.Query().Where(usersubscription.IDEQ(subscriptionID)).ForUpdate().Only(ctx)
	if err != nil {
		return "", err
	}
	if sub.Status != service.SubscriptionStatusActive || !sub.ExpiresAt.After(time.Now()) {
		return "", service.ErrSubscriptionExpired
	}
	client := tx.Client()
	if _, err := client.ExecContext(ctx, "DELETE FROM subscription_image_reservations WHERE subscription_id = $1 AND (expires_at <= NOW() OR term_starts_at <> $2)", subscriptionID, sub.StartsAt); err != nil {
		return "", err
	}
	rows, err := client.QueryContext(ctx, "SELECT COALESCE(SUM(image_count),0) FROM subscription_image_reservations WHERE subscription_id = $1", subscriptionID)
	if err != nil {
		return "", err
	}
	var pending int64
	if !rows.Next() {
		_ = rows.Close()
		return "", errors.New("image reservation sum unavailable")
	}
	err = rows.Scan(&pending)
	_ = rows.Close()
	if err != nil {
		return "", err
	}
	if sub.ImageLimit <= 0 || count > sub.ImageLimit-sub.ImageUsage-pending {
		return "", service.ErrImageQuotaExceeded
	}
	id := uuid.NewString()
	if _, err := client.ExecContext(ctx, "INSERT INTO subscription_image_reservations(id, subscription_id, image_count, expires_at, term_starts_at) VALUES ($1,$2,$3,$4,$5)", id, subscriptionID, count, time.Now().Add(service.ImageReservationTTL), sub.StartsAt); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

func (r *userSubscriptionRepository) ReleaseSubscriptionImages(ctx context.Context, id string) error {
	_, err := r.client.ExecContext(ctx, "DELETE FROM subscription_image_reservations WHERE id = $1", id)
	return err
}

func (r *userSubscriptionRepository) RenewSubscriptionImages(ctx context.Context, id string) (bool, error) {
	result, err := r.client.ExecContext(ctx, "UPDATE subscription_image_reservations SET expires_at = $2 WHERE id = $1", id, time.Now().Add(service.ImageReservationTTL))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// Executed inside the existing billing deduplication transaction. Admission,
// settlement and renewal serialize on the subscription row. Usage and removal
// of the hold commit together, so there is no unaccounted async billing window.
func settleSubscriptionImages(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand) error {
	var limit int64
	var termStart time.Time
	if err := tx.QueryRowContext(ctx, "SELECT image_limit, starts_at FROM user_subscriptions WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", *cmd.SubscriptionID).Scan(&limit, &termStart); err != nil {
		return err
	}
	if limit == 0 {
		return nil
	}
	if cmd.ImageReservationID == "" {
		return service.ErrImageSubscriptionOnly
	}
	var reserved int64
	var reservedTerm time.Time
	err := tx.QueryRowContext(ctx, "DELETE FROM subscription_image_reservations WHERE id = $1 AND subscription_id = $2 RETURNING image_count, term_starts_at", cmd.ImageReservationID, *cmd.SubscriptionID).Scan(&reserved, &reservedTerm)
	if err != nil {
		return err
	}
	if !termStart.Equal(reservedTerm) {
		return nil
	}
	// Always account for actual successful output, including unexpected upstream
	// overproduction; never leave a successful image uncounted.
	_, err = tx.ExecContext(ctx, "UPDATE user_subscriptions SET image_usage = image_usage + $2, updated_at = NOW() WHERE id = $1", *cmd.SubscriptionID, cmd.ImageCount)
	return err
}
