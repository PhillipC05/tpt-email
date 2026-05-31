package api

import "context"

// FeeValidator verifies that a fee transaction is valid before allowing a
// registry registration. Implement this interface to plug in a real payment
// provider (Stripe, Lightning, on-chain, etc.).
//
// The default implementation (NoOpFeeValidator) accepts any non-empty fee_tx
// string, making it suitable for open-registration deployments or internal
// testing. Set a real validator via Config.FeeValidator before starting the
// API server.
type FeeValidator interface {
	// ValidateFee returns nil if fee_tx represents a valid, unredeemed payment.
	// Returning a non-nil error causes the registration to be rejected with 402.
	ValidateFee(ctx context.Context, feeTx string) error
}

// NoOpFeeValidator accepts every non-empty fee_tx (open registration).
type NoOpFeeValidator struct{}

func (NoOpFeeValidator) ValidateFee(_ context.Context, feeTx string) error {
	return nil
}
