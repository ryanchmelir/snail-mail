package app

import (
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/render"
)

func TestPricingPolicyQuotesByWrittenPageCount(t *testing.T) {
	policy := PricingPolicy{
		Currency:            "USD",
		BaseCents:           299,
		AdditionalPageCents: 49,
	}

	quote := policy.QuoteArtifact(render.Artifact{PageCount: 4, WrittenPageCount: 3})

	if quote.PageCount != 3 {
		t.Fatalf("page count = %d, want 3", quote.PageCount)
	}
	if quote.ExtraPageCents != 98 {
		t.Fatalf("extra page cents = %d, want 98", quote.ExtraPageCents)
	}
	if quote.Total.Cents != 397 {
		t.Fatalf("total cents = %d, want 397", quote.Total.Cents)
	}
	if quote.Total.Display() != "$3.97" {
		t.Fatalf("display = %q, want $3.97", quote.Total.Display())
	}
}

func TestPricingPolicyDoesNotChargeCarrierPage(t *testing.T) {
	policy := DefaultPricingPolicy()

	quote := policy.QuoteArtifact(render.Artifact{PageCount: 2, WrittenPageCount: 1})

	if quote.PageCount != 1 {
		t.Fatalf("page count = %d, want customer-written page count 1", quote.PageCount)
	}
	if quote.Total.Cents != 299 || quote.Total.Display() != "$2.99" {
		t.Fatalf("total = %#v, want $2.99", quote.Total)
	}
}
