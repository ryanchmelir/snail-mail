package app

import (
	"fmt"

	"github.com/ryanchmelir/snail-mail/internal/render"
)

type Money struct {
	Currency string
	Cents    int
}

func (m Money) Display() string {
	currency := m.Currency
	if currency == "" {
		currency = "USD"
	}
	if currency != "USD" {
		return fmt.Sprintf("%s %d.%02d", currency, m.Cents/100, m.Cents%100)
	}
	return fmt.Sprintf("$%d.%02d", m.Cents/100, m.Cents%100)
}

type PricingPolicy struct {
	Currency            string
	BaseCents           int
	AdditionalPageCents int
}

type PriceQuote struct {
	Currency       string
	PageCount      int
	BaseCents      int
	ExtraPageCents int
	Total          Money
}

func DefaultPricingPolicy() PricingPolicy {
	return PricingPolicy{
		Currency:            "USD",
		BaseCents:           299,
		AdditionalPageCents: 49,
	}
}

func (p PricingPolicy) QuoteArtifact(artifact render.Artifact) PriceQuote {
	pageCount := render.CustomerPageCount(artifact)
	if pageCount < 1 {
		pageCount = 1
	}
	extraPages := pageCount - 1
	extraPageCents := extraPages * p.AdditionalPageCents
	totalCents := p.BaseCents + extraPageCents
	return PriceQuote{
		Currency:       p.Currency,
		PageCount:      pageCount,
		BaseCents:      p.BaseCents,
		ExtraPageCents: extraPageCents,
		Total: Money{
			Currency: p.Currency,
			Cents:    totalCents,
		},
	}
}
