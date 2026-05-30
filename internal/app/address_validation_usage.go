package app

import (
	"context"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type AddressValidationUsageOptions struct {
	Since            time.Time
	Until            time.Time
	Provider         string
	Purpose          domain.AddressValidationPurpose
	LobUnitCostCents float64
}

type AddressValidationUsageReport struct {
	Filter              domain.AddressValidationUsageFilter
	Buckets             []domain.AddressValidationUsageBucket
	TotalRequests       int
	ApprovedRequests    int
	LobRequests         int
	LobUnitCostCents    float64
	LobEstimatedCostUSD float64
	GeneratedAt         time.Time
}

type AddressValidationUsageService struct {
	store storage.Store
	now   func() time.Time
}

func NewAddressValidationUsageService(store storage.Store) *AddressValidationUsageService {
	return &AddressValidationUsageService{
		store: store,
		now: func() time.Time {
			return time.Now().UTC()
		},
	}
}

func (s *AddressValidationUsageService) Report(ctx context.Context, options AddressValidationUsageOptions) (AddressValidationUsageReport, error) {
	if s == nil || s.store == nil || options.LobUnitCostCents < 0 {
		return AddressValidationUsageReport{}, storage.ErrInvalidArgument
	}
	filter := domain.NormalizeAddressValidationUsageFilter(domain.AddressValidationUsageFilter{
		Since:    options.Since,
		Until:    options.Until,
		Provider: options.Provider,
		Purpose:  options.Purpose,
	})
	if !filter.Valid() {
		return AddressValidationUsageReport{}, storage.ErrInvalidArgument
	}

	buckets, err := s.store.ListAddressValidationUsage(ctx, filter)
	if err != nil {
		return AddressValidationUsageReport{}, err
	}
	report := AddressValidationUsageReport{
		Filter:           filter,
		Buckets:          buckets,
		LobUnitCostCents: options.LobUnitCostCents,
	}
	if s.now != nil {
		report.GeneratedAt = s.now().UTC()
	} else {
		report.GeneratedAt = time.Now().UTC()
	}
	for _, bucket := range buckets {
		report.TotalRequests += bucket.RequestCount
		report.ApprovedRequests += bucket.ApprovedCount
		if strings.EqualFold(bucket.Provider, "lob") {
			report.LobRequests += bucket.RequestCount
		}
	}
	report.LobEstimatedCostUSD = float64(report.LobRequests) * options.LobUnitCostCents / 100
	return report, nil
}
