//go:build integration

package postgres

import "context"

// Early or inconsistent evidence is necessary for negative integration
// cases only. The independent LOCAL_TEST worker cannot call this adapter.
func (s *RegularStore) ImportIndependentIncome(ctx context.Context, in IndependentIncome) error {
	if err := s.lockIndependentIncome(ctx, in); err != nil {
		return err
	}
	return s.storeIndependentIncome(ctx, in)
}
