package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "ok\n" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestPublicRoutesDoNotCollideWithCriticalRoutes(t *testing.T) {
	store := memory.NewStore()
	links, token, rawURL := createLinkedCheckout(t, store, "cs_test_public_route_collision")
	handler := NewHandler(store, Options{CheckoutLinks: links})

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "ssh stamps.sh"},
		{path: "/pricing", want: "$2.99 for the first page."},
		{path: "/faq", want: "What is stamps.sh?"},
		{path: "/support", want: "support@stamps.sh"},
		{path: "/privacy", want: "Addresses and letter content"},
		{path: "/terms", want: "Use stamps.sh for individual letters"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s body = %q, missing %q", tc.path, rec.Body.String(), tc.want)
		}
		if rec.Header().Get("Cache-Control") != "public, max-age=300" {
			t.Fatalf("%s cache control = %q", tc.path, rec.Header().Get("Cache-Control"))
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("healthz response status = %d body = %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("pay route status = %d, want %d, body = %s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != rawURL {
		t.Fatalf("pay route location = %q, want %q", got, rawURL)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("pay route cache control = %q", rec.Header().Get("Cache-Control"))
	}

	for _, path := range []string{"/webhooks/stripe", "/webhooks/lob"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s GET status = %d, want %d", path, rec.Code, http.StatusMethodNotAllowed)
		}
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/payments/stripe/success", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Payment Received") {
		t.Fatalf("stripe return status = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("stripe return cache control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestProductionDomainLaunchRouteSmoke(t *testing.T) {
	store := memory.NewStore()
	links, token, rawURL := createLinkedCheckout(t, store, "cs_test_production_domain_smoke")
	handler := NewHandler(store, Options{CheckoutLinks: links})

	request := func(method, path string) *http.Request {
		t.Helper()
		req := httptest.NewRequest(method, "https://stamps.sh"+path, nil)
		if req.Host != "stamps.sh" {
			t.Fatalf("%s %s host = %q, want stamps.sh", method, path, req.Host)
		}
		return req
	}

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "Real mail, sent like code."},
		{path: "/pricing", want: "$2.99 for the first page."},
		{path: "/faq", want: "What happens after I pay?"},
		{path: "/support", want: "support@stamps.sh"},
		{path: "/privacy", want: "Payment data"},
		{path: "/terms", want: "Use stamps.sh for individual letters"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request(http.MethodGet, tc.path))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Fatalf("%s content type = %q", tc.path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=300" {
			t.Fatalf("%s cache control = %q", tc.path, got)
		}
		if body := rec.Body.String(); !strings.Contains(body, tc.want) || strings.Contains(body, "Checkout Link") {
			t.Fatalf("%s body failed production public smoke: %q", tc.path, body)
		} else {
			for _, forbidden := range []string{"receipt email", "receipt information"} {
				if strings.Contains(strings.ToLower(body), forbidden) {
					t.Fatalf("%s body exposed customer-facing receipt wording %q", tc.path, forbidden)
				}
			}
		}
	}

	for _, tc := range []struct {
		path        string
		contentType string
	}{
		{path: "/favicon.ico", contentType: "image/x-icon"},
		{path: "/favicon.svg", contentType: "image/svg+xml; charset=utf-8"},
		{path: "/apple-touch-icon.png", contentType: "image/png"},
		{path: "/brand/terminal-trove-preview.png", contentType: "image/png"},
		{path: "/brand/terminal-trove-preview.gif", contentType: "image/gif"},
		{path: "/site.webmanifest", contentType: "application/manifest+json; charset=utf-8"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request(http.MethodGet, tc.path))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != tc.contentType {
			t.Fatalf("%s content type = %q, want %q", tc.path, got, tc.contentType)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=300" {
			t.Fatalf("%s cache control = %q", tc.path, got)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request(http.MethodGet, "/healthz"))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("healthz status = %d body = %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("healthz content type = %q", got)
	}

	for _, tc := range []struct {
		path         string
		wantStatus   int
		wantBody     string
		wantLocation string
		wantNoStore  bool
		wantNoPublic bool
		wantNoBody   bool
	}{
		{path: "/pay", wantStatus: http.StatusNotFound, wantBody: "404 page not found", wantNoPublic: true},
		{path: "/pay/" + token, wantStatus: http.StatusSeeOther, wantLocation: rawURL, wantNoStore: true, wantNoBody: true},
		{path: "/pay/" + token + "/success", wantStatus: http.StatusOK, wantBody: "Checking Payment", wantNoStore: true, wantNoPublic: true},
		{path: "/pay/" + token + "/cancel", wantStatus: http.StatusOK, wantBody: "Payment Canceled", wantNoStore: true, wantNoPublic: true},
		{path: "/pay/" + token + "/extra", wantStatus: http.StatusNotFound, wantBody: "404 page not found", wantNoPublic: true},
		{path: "/payments/stripe/success", wantStatus: http.StatusOK, wantBody: "Payment Received", wantNoStore: true, wantNoPublic: true},
		{path: "/payments/stripe/cancel", wantStatus: http.StatusOK, wantBody: "Payment Canceled", wantNoStore: true, wantNoPublic: true},
	} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, request(http.MethodGet, tc.path))

		if rec.Code != tc.wantStatus {
			t.Fatalf("%s status = %d, want %d, body = %s", tc.path, rec.Code, tc.wantStatus, rec.Body.String())
		}
		if got := rec.Header().Get("Location"); got != tc.wantLocation {
			t.Fatalf("%s location = %q, want %q", tc.path, got, tc.wantLocation)
		}
		if tc.wantNoStore && rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s cache control = %q, want no-store", tc.path, rec.Header().Get("Cache-Control"))
		}
		body := rec.Body.String()
		if tc.wantNoBody && body != "" {
			t.Fatalf("%s body = %q, want empty redirect body", tc.path, body)
		}
		if tc.wantBody != "" && !strings.Contains(body, tc.wantBody) {
			t.Fatalf("%s body = %q, missing %q", tc.path, body, tc.wantBody)
		}
		if tc.wantNoPublic && strings.Contains(body, "Real mail, sent like code.") {
			t.Fatalf("%s fell through to public homepage: %q", tc.path, body)
		}
	}

	for _, tc := range []struct {
		method     string
		path       string
		wantStatus int
	}{
		{method: http.MethodGet, path: "/webhooks/stripe", wantStatus: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: "/webhooks/lob", wantStatus: http.StatusMethodNotAllowed},
		{method: http.MethodPost, path: "/webhooks/stripe", wantStatus: http.StatusServiceUnavailable},
		{method: http.MethodPost, path: "/webhooks/lob", wantStatus: http.StatusServiceUnavailable},
		{method: http.MethodGet, path: "/webhooks/stripe/extra", wantStatus: http.StatusNotFound},
		{method: http.MethodGet, path: "/webhooks/lob/extra", wantStatus: http.StatusNotFound},
	} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, request(tc.method, tc.path))

		if rec.Code != tc.wantStatus {
			t.Fatalf("%s %s status = %d, want %d, body = %s", tc.method, tc.path, rec.Code, tc.wantStatus, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Real mail, sent like code.") {
			t.Fatalf("%s %s fell through to public homepage: %q", tc.method, tc.path, rec.Body.String())
		}
	}
}

func TestFulfillmentAlertStagingSinkAcceptsAuthorizedAlert(t *testing.T) {
	handler := NewHandler(memory.NewStore(), Options{
		FulfillmentAlertWebhookToken: "route-secret",
	})
	body := `{
		"owner":"platform-staging-smoke",
		"source":"admin_smoke",
		"code":"fulfillment_alert_webhook_smoke",
		"severity":"info",
		"count":1,
		"consecutive_runs":1,
		"message":"synthetic smoke"
	}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/fulfillment-alerts/staging-sink", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer route-secret")
	req.Header.Set("Content-Type", "application/json")

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}
	var response struct {
		Received bool   `json:"received"`
		Code     string `json:"code"`
		Severity string `json:"severity"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Received || response.Code != "fulfillment_alert_webhook_smoke" || response.Severity != "info" {
		t.Fatalf("response = %#v", response)
	}
}

func TestFulfillmentAlertStagingSinkRequiresToken(t *testing.T) {
	body := strings.NewReader(`{"code":"fulfillment_alert_webhook_smoke","severity":"info"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/fulfillment-alerts/staging-sink", body)

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing token status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/internal/fulfillment-alerts/staging-sink", strings.NewReader(`{"code":"fulfillment_alert_webhook_smoke","severity":"info"}`))
	req.Header.Set("Authorization", "Bearer wrong-secret")
	NewHandler(memory.NewStore(), Options{FulfillmentAlertWebhookToken: "route-secret"}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestStripePaymentReturnPages(t *testing.T) {
	handler := NewHandler(memory.NewStore(), Options{})

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/payments/stripe/success", want: "Payment Received"},
		{path: "/payments/stripe/cancel", want: "Payment Canceled"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s body = %q", tc.path, rec.Body.String())
		}
		for _, forbidden := range []string{"receipt email", "receipt information"} {
			if strings.Contains(strings.ToLower(rec.Body.String()), forbidden) {
				t.Fatalf("%s body exposed customer-facing receipt wording %q", tc.path, forbidden)
			}
		}
		for _, want := range []string{
			"$ ssh stamps.sh",
			"checkout return",
			`<meta name="color-scheme" content="dark">`,
			`<meta name="theme-color" content="#050505">`,
			`<link rel="icon" href="/favicon.ico" sizes="any">`,
			`<link rel="icon" href="/favicon.svg" type="image/svg+xml">`,
			`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`,
			`<link rel="manifest" href="/site.webmanifest">`,
			"--accent: #e5483e",
			"color-scheme: dark",
			`class="cursor"`,
		} {
			if !strings.Contains(rec.Body.String(), want) {
				t.Fatalf("%s body = %q, missing %q", tc.path, rec.Body.String(), want)
			}
		}
		if strings.Contains(rec.Body.String(), "#7dd3c7") {
			t.Fatalf("%s checkout return page still uses old cyan accent: %s", tc.path, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s cache control = %q", tc.path, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestCheckoutLinkRedirectsToProviderURL(t *testing.T) {
	store := memory.NewStore()
	links, token, rawURL := createLinkedCheckout(t, store, "cs_test_bridge_redirect")
	handler := NewHandler(store, Options{CheckoutLinks: links})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != rawURL {
		t.Fatalf("location = %q, want %q", got, rawURL)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestCheckoutLinkPreviewServesExactPDFArtifact(t *testing.T) {
	store := memory.NewStore()
	links, token, _ := createLinkedCheckout(t, store, "cs_test_bridge_preview")
	link, err := store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	intent, err := store.GetPaymentIntent(context.Background(), link.PaymentIntentID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	artifact, err := store.GetRenderedArtifact(context.Background(), intent.ArtifactID)
	if err != nil {
		t.Fatalf("get artifact: %v", err)
	}
	handler := NewHandler(store, Options{CheckoutLinks: links})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token+"/preview", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), artifact.Content) {
		t.Fatal("preview response bytes differ from stored artifact")
	}
	for _, tc := range []struct {
		name string
		want string
	}{
		{name: "Content-Type", want: "application/pdf"},
		{name: "Cache-Control", want: "no-store"},
		{name: "X-Robots-Tag", want: "noindex, nofollow, noarchive"},
		{name: "Referrer-Policy", want: "no-referrer"},
		{name: "X-Content-Type-Options", want: "nosniff"},
		{name: "Content-Disposition", want: `inline; filename="stamps-letter-preview.pdf"`},
	} {
		if got := rec.Header().Get(tc.name); got != tc.want {
			t.Fatalf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("preview should not redirect, location = %q", rec.Header().Get("Location"))
	}

	link, err = store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link after preview: %v", err)
	}
	if link.VisitCount != 0 {
		t.Fatalf("preview should not mark checkout visited, visit count = %d", link.VisitCount)
	}
}

func TestCheckoutLinkPreviewRejectsExpiredLink(t *testing.T) {
	store := memory.NewStore()
	links, token, _ := createLinkedCheckout(t, store, "cs_test_bridge_preview_expired")
	link, err := store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdateCheckoutLinkStatus(context.Background(), link.ID, domain.CheckoutLinkExpired); err != nil {
		t.Fatalf("expire link: %v", err)
	}
	handler := NewHandler(store, Options{CheckoutLinks: links})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token+"/preview", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "PDF Preview Unavailable") {
		t.Fatalf("expired preview status = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expired preview cache control = %q", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow, noarchive" {
		t.Fatalf("expired preview robots = %q", rec.Header().Get("X-Robots-Tag"))
	}
}

func TestCheckoutLinkShowsPaidAndExpiredPages(t *testing.T) {
	store := memory.NewStore()
	links, token, _ := createLinkedCheckout(t, store, "cs_test_bridge_paid")
	link, err := store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(context.Background(), link.PaymentIntentID, domain.PaymentIntentSucceeded); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	handler := NewHandler(store, Options{CheckoutLinks: links})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Payment Received") {
		t.Fatalf("paid response status = %d body = %s", rec.Code, rec.Body.String())
	}

	store = memory.NewStore()
	links, token, _ = createLinkedCheckout(t, store, "cs_test_bridge_expired")
	link, err = store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdateCheckoutLinkStatus(context.Background(), link.ID, domain.CheckoutLinkExpired); err != nil {
		t.Fatalf("expire link: %v", err)
	}
	handler = NewHandler(store, Options{CheckoutLinks: links})

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "Checkout Link Expired") {
		t.Fatalf("expired response status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestCheckoutLinkUsesAttemptStateBeforeRedirect(t *testing.T) {
	store := memory.NewStore()
	links, token, _ := createLinkedCheckout(t, store, "cs_test_bridge_canceled")
	link, err := store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(context.Background(), link.PaymentIntentID, domain.PaymentIntentCanceled); err != nil {
		t.Fatalf("mark canceled: %v", err)
	}
	handler := NewHandler(store, Options{CheckoutLinks: links})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Payment Canceled") {
		t.Fatalf("canceled response status = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("canceled checkout should not redirect, location = %q", rec.Header().Get("Location"))
	}
}

func TestCheckoutLinkReturnPages(t *testing.T) {
	store := memory.NewStore()
	links, token, _ := createLinkedCheckout(t, store, "cs_test_bridge_return")
	handler := NewHandler(store, Options{CheckoutLinks: links})

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/pay/" + token + "/success", want: "Checking Payment"},
		{path: "/pay/" + token + "/cancel", want: "Payment Canceled"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s status = %d body = %s", tc.path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s cache control = %q", tc.path, rec.Header().Get("Cache-Control"))
		}
	}

	link, err := store.GetCheckoutLinkByTokenHash(context.Background(), links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(context.Background(), link.PaymentIntentID, domain.PaymentIntentCanceled); err != nil {
		t.Fatalf("mark canceled: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+token+"/success", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Payment Canceled") {
		t.Fatalf("canceled success return status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestCheckoutLinkOrderAttemptReadModelPages(t *testing.T) {
	ctx := context.Background()

	t.Run("open_redirect_success_cancel", func(t *testing.T) {
		store := memory.NewStore()
		links, token, rawURL := createLinkedCheckout(t, store, "cs_test_order_attempt_open")
		handler := NewHandler(store, Options{
			CheckoutLinks:    links,
			PaymentReadModel: app.PaymentReadModelOrderAttempt,
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/pay/"+token, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("open redirect status = %d, want %d, body = %s", rec.Code, http.StatusSeeOther, rec.Body.String())
		}
		if got := rec.Header().Get("Location"); got != rawURL {
			t.Fatalf("open redirect location = %q, want %q", got, rawURL)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("open redirect cache control = %q", rec.Header().Get("Cache-Control"))
		}

		assertCheckoutReturnPage(t, handler, "/pay/"+token+"/success", http.StatusOK, "Checking Payment")
		assertCheckoutReturnPage(t, handler, "/pay/"+token+"/cancel", http.StatusOK, "Payment Canceled")
	})

	t.Run("paid", func(t *testing.T) {
		store := memory.NewStore()
		links, token, _ := createLinkedCheckout(t, store, "cs_test_order_attempt_paid")
		providerReference := checkoutProviderReferenceForToken(t, ctx, store, links, token)
		ingestCheckoutPaymentEvent(t, ctx, store, providerReference, "checkout.session.completed", app.PaymentIntentSucceeded)
		handler := NewHandler(store, Options{
			CheckoutLinks:    links,
			PaymentReadModel: app.PaymentReadModelOrderAttempt,
		})

		assertCheckoutReturnPage(t, handler, "/pay/"+token, http.StatusOK, "Payment Received")
		assertCheckoutReturnPage(t, handler, "/pay/"+token+"/success", http.StatusOK, "Payment Received")
	})

	t.Run("canceled", func(t *testing.T) {
		store := memory.NewStore()
		links, token, _ := createLinkedCheckout(t, store, "cs_test_order_attempt_canceled")
		providerReference := checkoutProviderReferenceForToken(t, ctx, store, links, token)
		ingestCheckoutPaymentEvent(t, ctx, store, providerReference, "payment_intent.canceled", app.PaymentIntentCanceled)
		handler := NewHandler(store, Options{
			CheckoutLinks:    links,
			PaymentReadModel: app.PaymentReadModelOrderAttempt,
		})

		assertCheckoutReturnPage(t, handler, "/pay/"+token, http.StatusOK, "Payment Canceled")
		assertCheckoutReturnPage(t, handler, "/pay/"+token+"/success", http.StatusOK, "Payment Canceled")
	})

	t.Run("expired", func(t *testing.T) {
		store := memory.NewStore()
		links, token, _ := createLinkedCheckout(t, store, "cs_test_order_attempt_expired")
		providerReference := checkoutProviderReferenceForToken(t, ctx, store, links, token)
		ingestCheckoutPaymentEvent(t, ctx, store, providerReference, "checkout.session.expired", app.PaymentIntentCanceled)
		handler := NewHandler(store, Options{
			CheckoutLinks:    links,
			PaymentReadModel: app.PaymentReadModelOrderAttempt,
		})

		assertCheckoutReturnPage(t, handler, "/pay/"+token, http.StatusGone, "Checkout Link Expired")
		assertCheckoutReturnPage(t, handler, "/pay/"+token+"/success", http.StatusGone, "Checkout Link Expired")
	})
}

func TestCheckoutLinkShowsSupersededAttemptAfterRetry(t *testing.T) {
	store := memory.NewStore()
	var nonce int
	links := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("api-retry-nonce-%d", nonce), nil
		},
	})
	provider := &apiSequenceCheckoutProvider{ids: []string{"cs_test_bridge_original", "cs_test_bridge_retry"}}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), provider, links, app.PaymentProviderStripe))
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	first, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-superseded", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Retry should supersede the original checkout link.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentCanceled); err != nil {
		t.Fatalf("cancel first checkout: %v", err)
	}
	retry, err := checkout.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry checkout: %v", err)
	}
	oldToken := strings.TrimPrefix(first.Presentation.ShortCheckoutURL, "https://stamps.sh/pay/")
	newToken := strings.TrimPrefix(retry.Presentation.ShortCheckoutURL, "https://stamps.sh/pay/")
	handler := NewHandler(store, Options{
		CheckoutLinks:    links,
		PaymentReadModel: app.PaymentReadModelOrderAttempt,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay/"+oldToken, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "Checkout Link Superseded") {
		t.Fatalf("old checkout response status = %d body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("old checkout should not redirect, location = %q", rec.Header().Get("Location"))
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/pay/"+newToken, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("retry checkout status = %d, want %d, body = %s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != retry.Presentation.RawProviderURL {
		t.Fatalf("retry checkout location = %q, want %q", got, retry.Presentation.RawProviderURL)
	}
}

func TestStripeWebhookUpdatesPaymentIntent(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response stripeWebhookResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Received || response.Duplicate {
		t.Fatalf("response = %#v", response)
	}

	got, err := store.GetPaymentIntentByProviderIntent(context.Background(), app.PaymentProviderStripe, review.PaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if got.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("status = %s, want %s", got.Status, domain.PaymentIntentSucceeded)
	}
	letter, err := store.GetLetter(context.Background(), got.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", letter.State, domain.StatePaymentAuthorized)
	}
}

func TestStripeWebhookQueuesFulfillmentSubmission(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckoutReadyForFulfillment(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_queue_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
		FulfillmentProvider: app.NewFakeFulfillmentProvider(),
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	submission, err := store.GetFulfillmentSubmissionByLetter(context.Background(), review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get fulfillment submission: %v", err)
	}
	if submission.Status != domain.FulfillmentStatusPending || submission.Provider != app.FulfillmentProviderFake || submission.ProviderSubmissionID != "" {
		t.Fatalf("submission = %#v", submission)
	}
	letter, err := store.GetLetter(context.Background(), review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}
}

func TestStripeWebhookAcceptsCheckoutSessionEvents(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_checkout_000001","type":"checkout.session.completed","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"complete","payment_status":"paid","payment_intent":"` + review.PaymentIntent.ID + `"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	got, err := store.GetPaymentIntentByProviderIntent(context.Background(), app.PaymentProviderStripe, review.PaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if got.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("status = %s, want %s", got.Status, domain.PaymentIntentSucceeded)
	}
	if got.ProviderPaymentIntentID != review.PaymentIntent.ID {
		t.Fatalf("provider payment intent id = %q", got.ProviderPaymentIntentID)
	}
}

func TestStripeWebhookMarksDuplicateEvents(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)
	header := app.NewStripeSignatureHeader(secret, now, payload)
	handler := NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	})

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
		req.Header.Set("Stripe-Signature", header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, body = %s", i+1, rec.Code, rec.Body.String())
		}
		if i == 1 {
			var response stripeWebhookResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !response.Duplicate {
				t.Fatalf("duplicate response = %#v", response)
			}
		}
	}
}

func TestStripeWebhookIgnoresUnsupportedSignedEvents(t *testing.T) {
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	handler := NewHandler(memory.NewStore(), Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	})

	for _, payload := range [][]byte{
		[]byte(`{"id":"evt_customer_000001","type":"customer.created","data":{"object":{"id":"cus_123"}}}`),
		[]byte(`{"id":"evt_charge_000001","type":"charge.succeeded","data":{"object":{"id":"ch_123","status":"succeeded","payment_intent":"pi_123"}}}`),
	} {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
		req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		var response stripeWebhookResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !response.Received || !response.Ignored || response.IgnoreReason != "unsupported_event" {
			t.Fatalf("response = %#v", response)
		}
	}
}

func TestStripeWebhookRejectsInvalidSignature(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader("wrong", now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: "whsec_test",
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestStripeWebhookRequiresSecret(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestLobWebhookUpdatesFulfillmentSubmission(t *testing.T) {
	store := memory.NewStore()
	submission := createLobFulfillmentSubmission(t, store)
	secret := "lob_whsec"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_000001","event_type":{"id":"letter.rendered_pdf"},"reference_id":"` + submission.ProviderSubmissionID + `","object":"event","body":{"id":"` + submission.ProviderSubmissionID + `","status":"rendered"}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/lob", strings.NewReader(string(payload)))
	req.Header.Set("Lob-Signature-Timestamp", "1700000000")
	req.Header.Set("Lob-Signature", app.NewLobSignature(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		LobWebhookSecret: secret,
		LobNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response fulfillmentWebhookResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Received || response.Duplicate || response.Status != string(domain.FulfillmentStatusAccepted) {
		t.Fatalf("response = %#v", response)
	}
	got, err := store.GetFulfillmentSubmission(context.Background(), submission.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if got.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("status = %s, want accepted", got.Status)
	}
	letter, err := store.GetLetter(context.Background(), got.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateAcceptedByProvider {
		t.Fatalf("letter state = %s, want accepted_by_provider", letter.State)
	}
}

func TestLobWebhookMarksDuplicateEvents(t *testing.T) {
	store := memory.NewStore()
	submission := createLobFulfillmentSubmission(t, store)
	secret := "lob_whsec"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_000001","event_type":{"id":"letter.rendered_pdf"},"reference_id":"` + submission.ProviderSubmissionID + `","object":"event","body":{"id":"` + submission.ProviderSubmissionID + `","status":"rendered"}}`)
	handler := NewHandler(store, Options{
		LobWebhookSecret: secret,
		LobNow:           func() time.Time { return now },
	})

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/lob", strings.NewReader(string(payload)))
		req.Header.Set("Lob-Signature-Timestamp", "1700000000")
		req.Header.Set("Lob-Signature", app.NewLobSignature(secret, now, payload))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, body = %s", i+1, rec.Code, rec.Body.String())
		}
		if i == 1 {
			var response fulfillmentWebhookResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !response.Duplicate {
				t.Fatalf("duplicate response = %#v", response)
			}
		}
	}
}

func TestLobWebhookIgnoresUnsupportedSignedEvents(t *testing.T) {
	secret := "lob_whsec"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_unsupported","event_type":{"id":"bank_account.verified"},"reference_id":"bank_123","object":"event","body":{"id":"bank_123"}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/lob", strings.NewReader(string(payload)))
	req.Header.Set("Lob-Signature-Timestamp", "1700000000")
	req.Header.Set("Lob-Signature", app.NewLobSignature(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(memory.NewStore(), Options{
		LobWebhookSecret: secret,
		LobNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response fulfillmentWebhookResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Received || !response.Ignored || response.IgnoreReason != "unsupported_event" {
		t.Fatalf("response = %#v", response)
	}
}

func TestLobWebhookRejectsInvalidSignature(t *testing.T) {
	store := memory.NewStore()
	submission := createLobFulfillmentSubmission(t, store)
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_000001","event_type":{"id":"letter.rendered_pdf"},"reference_id":"` + submission.ProviderSubmissionID + `","body":{"id":"` + submission.ProviderSubmissionID + `","status":"rendered"}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/lob", strings.NewReader(string(payload)))
	req.Header.Set("Lob-Signature-Timestamp", "1700000000")
	req.Header.Set("Lob-Signature", app.NewLobSignature("wrong", now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		LobWebhookSecret: "lob_whsec",
		LobNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLobWebhookRequiresSecret(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/lob", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func assertCheckoutReturnPage(t *testing.T, handler http.Handler, path string, wantStatus int, wantBody string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != wantStatus || !strings.Contains(rec.Body.String(), wantBody) {
		t.Fatalf("%s status = %d body = %s, want status %d containing %q", path, rec.Code, rec.Body.String(), wantStatus, wantBody)
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("%s should not redirect, location = %q", path, rec.Header().Get("Location"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s cache control = %q", path, rec.Header().Get("Cache-Control"))
	}
}

func checkoutProviderReferenceForToken(t *testing.T, ctx context.Context, store *memory.Store, links *app.CheckoutLinkService, token string) string {
	t.Helper()
	link, err := store.GetCheckoutLinkByTokenHash(ctx, links.TokenHash(token))
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	intent, err := store.GetPaymentIntent(ctx, link.PaymentIntentID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if intent.ProviderCheckoutSessionID != "" {
		return intent.ProviderCheckoutSessionID
	}
	return intent.ProviderIntentID
}

func ingestCheckoutPaymentEvent(t *testing.T, ctx context.Context, store *memory.Store, providerReference string, eventType string, status app.PaymentIntentStatus) {
	t.Helper()
	eventID := "evt_" + strings.NewReplacer(".", "_", ":", "_", "/", "_").Replace(providerReference+"_"+eventType)
	if _, err := app.NewPaymentWebhookService(store).Ingest(ctx, app.PaymentWebhookEvent{
		Provider:                  app.PaymentProviderStripe,
		ProviderEventID:           eventID,
		ProviderIntentID:          providerReference,
		ProviderCheckoutSessionID: providerReference,
		EventType:                 eventType,
		Status:                    status,
	}); err != nil {
		t.Fatalf("ingest checkout payment event: %v", err)
	}
}

func createStripeCheckout(t *testing.T, store *memory.Store) app.CheckoutReview {
	t.Helper()
	ctx := context.Background()
	checkout := app.NewPersistentCheckoutService(
		store,
		app.DefaultPricingPolicy(),
		app.NewFakePaymentProviderFor(app.PaymentProviderStripe, "pi_stripe_fake"),
	)
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from the Stripe webhook endpoint.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	return review
}

func createStripeCheckoutReadyForFulfillment(t *testing.T, store *memory.Store) app.CheckoutReview {
	t.Helper()
	ctx := context.Background()
	validation := app.NewAddressValidationService(store, nil)
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	recipientAddress := domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201")
	approveAPIAddressValidation(t, validation, user.ID, domain.AddressValidationPurposeRecipient, "Grace", recipientAddress)
	returnAddress := domain.NewAddress("987 RETURN RD\nARLINGTON, VA 22201")
	returnValidation := approveAPIAddressValidation(t, validation, user.ID, domain.AddressValidationPurposeReturn, "Ada", returnAddress)
	returnApproval, err := store.GetAddressValidationApprovalByValidation(ctx, returnValidation.ID)
	if err != nil {
		t.Fatalf("get return approval: %v", err)
	}
	storedReturn := domain.NewReturnAddress(user.ID, "Ada", returnAddress, "US")
	storedReturn.ApplyReturnAddressValidationApproval(returnApproval.ID, returnValidation.ID)
	if _, err := store.SaveReturnAddress(ctx, storedReturn); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(
		store,
		app.DefaultPricingPolicy(),
		app.NewFakePaymentProviderFor(app.PaymentProviderStripe, "pi_stripe_fake"),
	).WithAddressValidationService(validation)
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-ready-for-api-fulfillment", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 MAIN ST\nARLINGTON, VA 22201",
		Body:     "Hello from the Stripe webhook queue endpoint.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	return review
}

func approveAPIAddressValidation(t *testing.T, service *app.AddressValidationService, userID domain.UserID, purpose domain.AddressValidationPurpose, name string, address domain.Address) domain.AddressValidation {
	t.Helper()
	validation, err := service.ValidateAddress(context.Background(), app.AddressValidationInput{
		UserID:  userID,
		Purpose: purpose,
		Name:    name,
		Address: address,
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate %s address: %v", purpose, err)
	}
	validation, err = service.ApproveAddressValidation(context.Background(), userID, validation.ID)
	if err != nil {
		t.Fatalf("approve %s address: %v", purpose, err)
	}
	return validation
}

func createLobFulfillmentSubmission(t *testing.T, store *memory.Store) domain.FulfillmentSubmission {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), "Hello from Lob webhook.")
	letter.UserID = user.ID
	letter.State = domain.StateSubmittedToProvider
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
		letter,
		pdf.Format,
		pdf.ContentHash,
		pdf.PageCount,
		pdf.WrittenPageCount,
		pdf.Content,
		render.PreviewLines(pdf, 6),
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-lob")
	intent.Provider = "fake"
	intent.ProviderIntentID = "pi_fake_lob"
	intent.ProviderPaymentIntentID = "pi_fake_lob"
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.CustomerPageCount()
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	submission := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-lob")
	submission.Provider = app.FulfillmentProviderLob
	submission.ProviderSubmissionID = "ltr_lob_123"
	submission.Status = domain.FulfillmentStatusSubmitted
	submission, err = store.CreateFulfillmentSubmission(ctx, submission)
	if err != nil {
		t.Fatalf("create fulfillment submission: %v", err)
	}
	return submission
}

func createLinkedCheckout(t *testing.T, store *memory.Store, checkoutSessionID string) (*app.CheckoutLinkService, string, string) {
	t.Helper()
	ctx := context.Background()
	links := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return checkoutSessionID + "_nonce", nil
		},
	})
	checkout := app.NewPersistentCheckoutService(
		store,
		app.DefaultPricingPolicy(),
		apiCheckoutProvider{id: checkoutSessionID},
	).WithCheckoutLinkService(links)
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-"+checkoutSessionID, app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from the web checkout bridge.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	token := strings.TrimPrefix(review.Presentation.ShortCheckoutURL, "https://stamps.sh/pay/")
	if token == "" || token == review.Presentation.ShortCheckoutURL {
		t.Fatalf("short checkout url = %q", review.Presentation.ShortCheckoutURL)
	}
	return links, token, review.Presentation.RawProviderURL
}

type apiCheckoutProvider struct {
	id string
}

func (p apiCheckoutProvider) CreatePaymentIntent(_ context.Context, request app.PaymentIntentRequest) (app.PaymentIntent, error) {
	return app.PaymentIntent{
		ID:                        p.id,
		Provider:                  app.PaymentProviderStripe,
		ProviderCheckoutSessionID: p.id,
		CheckoutURL:               "https://checkout.stripe.test/pay/" + p.id,
		Amount:                    request.Amount,
		Status:                    app.PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}

type apiSequenceCheckoutProvider struct {
	ids      []string
	calls    int
	requests []app.PaymentIntentRequest
}

func (p *apiSequenceCheckoutProvider) CreatePaymentIntent(_ context.Context, request app.PaymentIntentRequest) (app.PaymentIntent, error) {
	p.calls++
	p.requests = append(p.requests, request)
	id := "cs_test_bridge_sequence"
	if len(p.ids) >= p.calls {
		id = p.ids[p.calls-1]
	}
	return app.PaymentIntent{
		ID:                        id,
		Provider:                  app.PaymentProviderStripe,
		ProviderCheckoutSessionID: id,
		ProviderPaymentIntentID:   "pi_" + id,
		CheckoutURL:               "https://checkout.stripe.test/pay/" + id,
		CheckoutExpiresAt:         time.Now().UTC().Add(24 * time.Hour),
		Amount:                    request.Amount,
		Status:                    app.PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}
