package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/ent/subscriptionplan"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type WalletSubscriptionRequest struct {
	PlanID              int64   `json:"plan_id" binding:"required,gt=0"`
	ExpectedPrice       float64 `json:"expected_price" binding:"required,gt=0"`
	SubscriptionResetID int64   `json:"subscription_reset_id,omitempty" binding:"gte=0"`
}

// SubscriptionBalancePrice returns the number of main-balance dollars credited
// by a recharge with the same cost as the subscription's CNY checkout.
func SubscriptionBalancePrice(plan *dbent.SubscriptionPlan, cfg *PaymentConfig) float64 {
	if !cfg.Enabled {
		return 0
	}
	if plan.BalancePrice != nil {
		return *plan.BalancePrice
	}
	if !isValidProviderAmount(plan.Price) {
		return 0
	}
	// The same gateway fee schedule applies to subscription and recharge orders.
	// Use the base charge to avoid counting that fee twice.
	base := calculateSubscriptionGatewayBaseAmount(plan.Price, cfg.SubscriptionUSDToCNYRate, payment.DefaultPaymentCurrency)
	if !isValidProviderAmount(base) {
		return 0
	}
	price := calculateCreditedBalance(base, cfg.BalanceRechargeMultiplier)
	if validatePlanBalancePrice(price) != nil {
		return 0
	}
	return price
}

func (s *PaymentService) PaySubscriptionWithWallet(ctx context.Context, userID int64, req WalletSubscriptionRequest, key, clientIP, host string) (*dbent.PaymentOrder, error) {
	if req.SubscriptionResetID < 0 {
		return nil, infraerrors.BadRequest("INVALID_SUBSCRIPTION_RESET", "invalid subscription reset target")
	}
	requestID, err := uuid.Parse(key)
	if err != nil || requestID == uuid.Nil || requestID.String() != key {
		return nil, infraerrors.BadRequest("INVALID_IDEMPOTENCY_KEY", "a UUID idempotency key is required")
	}
	if err := validatePlanBalancePrice(req.ExpectedPrice); err != nil || req.ExpectedPrice <= 0 {
		return nil, infraerrors.BadRequest("WALLET_PRICE_CHANGED", "review the current balance price before paying")
	}
	// Scope the idempotency key to the customer and reuse the order's unique reference.
	ref := fmt.Sprintf("wallet_%d_%x", userID, requestID[:])
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return nil, err
	}
	order, created, err := s.settleWalletSubscription(ctx, userID, req, ref, clientIP, host, cfg)
	if err != nil {
		return nil, err
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if s.billingCacheService != nil {
		if err := s.billingCacheService.InvalidateUserBalance(cacheCtx, userID); err != nil {
			slog.Warn("invalidate wallet balance cache after payment", "user_id", userID, "error", err)
		}
	}
	if err := s.subscriptionSvc.invalidateSubscriptionCaches(userID, *order.SubscriptionGroupID); err != nil {
		slog.Warn("invalidate subscription cache after wallet payment", "order_id", order.ID, "error", err)
	}
	if created {
		s.dispatchPaymentFulfillmentNotification(order, "SUBSCRIPTION_SUCCESS")
	}
	return order, nil
}

func (s *PaymentService) settleWalletSubscription(ctx context.Context, userID int64, req WalletSubscriptionRequest, ref, clientIP, host string, cfg *PaymentConfig) (*dbent.PaymentOrder, bool, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)

	// Lock the same user row used by API billing before looking up prior attempts.
	payer, err := tx.User.Query().Where(user.IDEQ(userID)).ForUpdate().Only(txCtx)
	if dbent.IsNotFound(err) || (err == nil && payer.Status != payment.EntityStatusActive) {
		return nil, false, infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
	}
	if err != nil {
		return nil, false, err
	}
	previous, err := tx.PaymentOrder.Query().Where(paymentorder.OutTradeNoEQ(ref)).Only(txCtx)
	if err == nil {
		if previous.UserID != userID || previous.PaymentType != payment.TypeWallet || previous.PlanID == nil ||
			*previous.PlanID != req.PlanID || previous.PayAmount != req.ExpectedPrice || previous.SubscriptionGroupID == nil ||
			!matchesWalletSubscriptionAction(previous, req.SubscriptionResetID) {
			return nil, false, infraerrors.Conflict("WALLET_REQUEST_CONFLICT", "this request key is already associated with another purchase")
		}
		return previous, false, nil
	}
	if !dbent.IsNotFound(err) {
		return nil, false, err
	}
	if !cfg.Enabled {
		return nil, false, infraerrors.Forbidden("PAYMENT_DISABLED", "payment system is disabled")
	}
	plan, err := tx.SubscriptionPlan.Query().Where(subscriptionplan.IDEQ(req.PlanID), subscriptionplan.ForSaleEQ(true)).ForShare().Only(txCtx)
	if dbent.IsNotFound(err) {
		return nil, false, infraerrors.NotFound("PLAN_NOT_AVAILABLE", "plan not found or not for sale")
	}
	if err != nil {
		return nil, false, err
	}
	price := SubscriptionBalancePrice(plan, cfg)
	if price <= 0 || price != req.ExpectedPrice {
		return nil, false, infraerrors.Conflict("WALLET_PRICE_CHANGED", "review the current balance price before paying")
	}
	eligibleGroup, err := tx.Group.Query().Where(group.IDEQ(plan.GroupID)).ForShare().Only(txCtx)
	if dbent.IsNotFound(err) || (err == nil && (eligibleGroup.Status != payment.EntityStatusActive || eligibleGroup.SubscriptionType != SubscriptionTypeSubscription)) {
		return nil, false, infraerrors.NotFound("GROUP_NOT_FOUND", "subscription group is no longer available")
	}
	if err != nil {
		return nil, false, err
	}

	days := psComputeValidityDays(plan.ValidityDays, plan.ValidityUnit)
	var resetSub *UserSubscription
	var resetSnapshot map[string]any
	if req.SubscriptionResetID > 0 {
		resetSub, err = s.subscriptionSvc.userSubRepo.GetByIDForUpdate(txCtx, req.SubscriptionResetID)
		if errors.Is(err, ErrSubscriptionNotFound) {
			return nil, false, infraerrors.NotFound("SUBSCRIPTION_NOT_FOUND", "subscription not found")
		}
		if err != nil {
			return nil, false, err
		}
		quote, err := s.subscriptionResetQuote(txCtx, userID, resetSub, plan.ID)
		if err != nil {
			return nil, false, err
		}
		days = quote.ValidityDays
		resetSnapshot = map[string]any{"subscription_action": "reset", "subscription_reset_id": req.SubscriptionResetID}
	}

	debited, err := tx.User.Update().Where(user.IDEQ(userID), user.BalanceGTE(price)).AddBalance(-price).Save(txCtx)
	if err != nil {
		return nil, false, err
	}
	if debited == 0 {
		shortfall := decimal.NewFromFloat(price).Sub(decimal.NewFromFloat(payer.Balance)).RoundCeil(2)
		return nil, false, infraerrors.Conflict("WALLET_INSUFFICIENT_BALANCE", "insufficient main balance").
			WithMetadata(map[string]string{"shortfall": shortfall.StringFixed(2)})
	}

	now := time.Now()
	order, err := tx.PaymentOrder.Create().
		SetUserID(userID).SetUserEmail(payer.Email).SetUserName(payer.Username).SetNillableUserNotes(psNilIfEmpty(payer.Notes)).
		SetAmount(price).SetPayAmount(price).SetOutTradeNo(ref).SetRechargeCode("").
		SetPaymentType(payment.TypeWallet).SetPaymentTradeNo("").SetOrderType(payment.OrderTypeSubscription).
		SetSubscriptionImageLimit(plan.ImageLimit).SetPlanID(plan.ID).SetSubscriptionGroupID(plan.GroupID).SetSubscriptionDays(days).
		SetProviderSnapshot(resetSnapshot).
		SetStatus(OrderStatusCompleted).SetExpiresAt(now).SetPaidAt(now).SetCompletedAt(now).
		SetClientIP(clientIP).SetSrcHost(host).Save(txCtx)
	if err != nil {
		return nil, false, fmt.Errorf("record wallet subscription order: %w", err)
	}
	if resetSub != nil {
		err = s.applyPaidSubscriptionReset(txCtx, resetSub, userID, plan.GroupID, order.PlanID, days, now)
	} else {
		_, _, err = s.subscriptionSvc.assignOrExtendSubscription(txCtx, &AssignSubscriptionInput{
			ImageLimit: plan.ImageLimit, UserID: userID, GroupID: plan.GroupID, ValidityDays: days, SourcePlanID: &plan.ID, Notes: paymentSubscriptionOrderNote(order.ID),
		}, true)
	}
	if err != nil {
		return nil, false, fmt.Errorf("apply wallet subscription: %w", err)
	}
	if _, err := tx.PaymentAuditLog.Create().SetOrderID(fmt.Sprint(order.ID)).SetOperator("system").
		SetAction("SUBSCRIPTION_SUCCESS").SetDetail(fmt.Sprintf(`{"walletDebit":%.2f,"currency":"USD"}`, price)).Save(txCtx); err != nil {
		return nil, false, fmt.Errorf("record wallet payment audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit wallet payment: %w", err)
	}
	return order, true, nil
}

func matchesWalletSubscriptionAction(order *dbent.PaymentOrder, resetID int64) bool {
	if !IsSubscriptionResetOrder(order) {
		return resetID == 0
	}
	target, err := subscriptionResetTarget(order)
	return err == nil && target == resetID
}
