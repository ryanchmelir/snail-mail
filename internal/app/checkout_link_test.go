package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestCheckoutLinkServiceCreatesReusableShortURLWithoutStoringToken(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, intent := createCheckoutLinkPayment(t, store, "cs_test_short")
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "00112233445566778899aabbccddeeff", nil
		},
	})

	first, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatalf("create checkout link: %v", err)
	}
	if !strings.HasPrefix(first.ShortURL, "https://stamps.sh/pay/") {
		t.Fatalf("short url = %q", first.ShortURL)
	}
	if first.Token == "" {
		t.Fatal("plaintext token should be returned to the caller")
	}

	stored, err := store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if stored.TokenHash == "" || stored.TokenHash == first.Token {
		t.Fatalf("token hash should be stored instead of plaintext: %#v", stored)
	}
	if stored.TokenNonce == first.Token {
		t.Fatalf("token nonce should not be the plaintext token")
	}

	second, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, time.Time{})
	if err != nil {
		t.Fatalf("reuse checkout link: %v", err)
	}
	if second.ShortURL != first.ShortURL || second.Link.ID != first.Link.ID {
		t.Fatalf("reused link = %#v, want short url %q id %s", second, first.ShortURL, first.Link.ID)
	}
}

func TestCheckoutLinkServiceResolveRedirectsAndTracksVisits(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, intent := createCheckoutLinkPayment(t, store, "cs_test_redirect")
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "11112233445566778899aabbccddeeff", nil
		},
	})
	view, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatalf("create checkout link: %v", err)
	}

	resolution, err := links.Resolve(ctx, view.Token)
	if err != nil {
		t.Fatalf("resolve checkout link: %v", err)
	}
	if resolution.State != CheckoutLinkResolutionRedirect {
		t.Fatalf("resolution state = %s, want %s", resolution.State, CheckoutLinkResolutionRedirect)
	}
	if resolution.RedirectURL != intent.CheckoutURL {
		t.Fatalf("redirect url = %q, want %q", resolution.RedirectURL, intent.CheckoutURL)
	}
	if resolution.Link.VisitCount != 1 || resolution.Link.FirstVisitedAt.IsZero() {
		t.Fatalf("visited link = %#v", resolution.Link)
	}
}

func TestCheckoutLinkServicePreviewArtifactUsesCheckoutTokenBoundary(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, intent := createCheckoutLinkPayment(t, store, "cs_test_preview")
	artifact, err := store.GetRenderedArtifact(ctx, intent.ArtifactID)
	if err != nil {
		t.Fatalf("get artifact: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "preview00112233445566778899aabbcc", nil
		},
	})
	view, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatalf("create checkout link: %v", err)
	}

	preview, err := links.PreviewArtifact(ctx, view.Token)
	if err != nil {
		t.Fatalf("preview artifact: %v", err)
	}
	if preview.Payment.ID != intent.ID || preview.Artifact.ID != artifact.ID {
		t.Fatalf("preview boundary = payment %s artifact %s, want %s/%s", preview.Payment.ID, preview.Artifact.ID, intent.ID, artifact.ID)
	}
	if !bytes.Equal(preview.Artifact.Content, artifact.Content) {
		t.Fatal("preview bytes differ from stored rendered artifact")
	}

	storedLink, err := store.GetCheckoutLinkByTokenHash(ctx, links.TokenHash(view.Token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if storedLink.VisitCount != 0 {
		t.Fatalf("preview should not mark checkout visited, visit count = %d", storedLink.VisitCount)
	}
}

func TestCheckoutLinkServiceTreatsPaidAndExpiredLinksAsTerminal(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, intent := createCheckoutLinkPayment(t, store, "cs_test_terminal")
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "22222233445566778899aabbccddeeff", nil
		},
		Now: func() time.Time {
			return time.Unix(1_700_000_100, 0).UTC()
		},
	})
	expiredAt := time.Unix(1_700_000_000, 0).UTC()
	view, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, expiredAt)
	if err != nil {
		t.Fatalf("create checkout link: %v", err)
	}
	resolution, err := links.Resolve(ctx, view.Token)
	if err != nil {
		t.Fatalf("resolve expired checkout link: %v", err)
	}
	if resolution.State != CheckoutLinkResolutionExpired {
		t.Fatalf("expired resolution = %s", resolution.State)
	}

	paid, err := store.UpdatePaymentIntentStatus(ctx, intent.ID, domain.PaymentIntentSucceeded)
	if err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	if paid.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("paid status = %s", paid.Status)
	}
	resolution, err = links.Resolve(ctx, view.Token)
	if err != nil {
		t.Fatalf("resolve paid checkout link: %v", err)
	}
	if resolution.State != CheckoutLinkResolutionPaid {
		t.Fatalf("paid resolution = %s", resolution.State)
	}
}

func TestCheckoutLinkServicePreviewArtifactRejectsExpiredToken(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, intent := createCheckoutLinkPayment(t, store, "cs_test_preview_expired")
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "preview-expired-00112233445566", nil
		},
		Now: func() time.Time {
			return time.Unix(1_700_000_100, 0).UTC()
		},
	})
	view, err := links.CreateOrReuseForPaymentIntent(ctx, user.ID, intent.ID, time.Unix(1_700_000_000, 0).UTC())
	if err != nil {
		t.Fatalf("create checkout link: %v", err)
	}

	if _, err := links.PreviewArtifact(ctx, view.Token); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("preview expired error = %v, want ErrNotFound", err)
	}
}

func TestCheckoutLinkServiceRejectsWrongUser(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	_, intent := createCheckoutLinkPayment(t, store, "cs_test_wrong_user")
	other, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
	})

	_, err = links.CreateOrReuseForPaymentIntent(ctx, other.ID, intent.ID, time.Time{})
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func createCheckoutLinkPayment(t *testing.T, store *memory.Store, checkoutSessionID string) (domain.User, domain.PaymentIntent) {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: checkoutSessionID}).CreatePaymentIntentForUser(ctx, user.ID, "checkout-"+checkoutSessionID, DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from a checkout link test.",
	})
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	return user, review.StoredPaymentIntent
}
