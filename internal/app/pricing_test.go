package app

import (
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/render"
)

func TestPricingPolicyQuotesByRenderedPageCount(t *testing.T) {
	policy := PricingPolicy{
		Currency:            "USD",
		BaseCents:           299,
		AdditionalPageCents: 49,
	}

	quote := policy.QuoteArtifact(render.Artifact{PageCount: 3})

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
