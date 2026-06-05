package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicPagesRender(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	for _, tc := range []struct {
		path string
		want []string
	}{
		{
			path: "/",
			want: []string{"$ ssh stamps.sh", "Real mail, sent like code.", "terminal -&gt; paper -&gt; mailbox"},
		},
		{
			path: "/pricing",
			want: []string{"$2.99 for the first page.", "$0.49 for each additional page.", "No subscription."},
		},
		{
			path: "/faq",
			want: []string{"What is stamps.sh?", "How do I try it?", "What does it cost?", "What happens after I pay?"},
		},
		{
			path: "/support",
			want: []string{"support@stamps.sh", "Please do not include private letter content"},
		},
		{
			path: "/privacy",
			want: []string{"Addresses and letter content", "Public pages do not show letter content", "contact email"},
		},
		{
			path: "/terms",
			want: []string{"Use stamps.sh for individual letters", "Cancellations and refunds"},
		},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Fatalf("%s content type = %q", tc.path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != PublicCacheControl {
			t.Fatalf("%s cache control = %q, want %q", tc.path, got, PublicCacheControl)
		}
		body := rec.Body.String()
		for _, want := range []string{
			`<meta name="color-scheme" content="light">`,
			`<meta name="theme-color" content="#ffffff">`,
			`<link rel="icon" href="/favicon.ico" sizes="any">`,
			`<link rel="icon" href="/favicon.svg" type="image/svg+xml">`,
			`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`,
			`<link rel="manifest" href="/site.webmanifest">`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s body missing meta tag %q", tc.path, want)
			}
		}
		for _, want := range tc.want {
			if !strings.Contains(body, want) {
				t.Fatalf("%s body missing %q", tc.path, want)
			}
		}
	}
}

func TestPublicBrandAssets(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	for _, tc := range []struct {
		path        string
		contentType string
		wantPrefix  []byte
		wantBody    string
	}{
		{path: "/favicon.ico", contentType: "image/x-icon", wantPrefix: []byte{0x00, 0x00, 0x01, 0x00}},
		{path: "/favicon.svg", contentType: "image/svg+xml; charset=utf-8", wantBody: `aria-label="stamps.sh"`},
		{path: "/apple-touch-icon.png", contentType: "image/png", wantPrefix: []byte{0x89, 0x50, 0x4e, 0x47}},
		{path: "/icon-192.png", contentType: "image/png", wantPrefix: []byte{0x89, 0x50, 0x4e, 0x47}},
		{path: "/icon-512.png", contentType: "image/png", wantPrefix: []byte{0x89, 0x50, 0x4e, 0x47}},
		{path: "/brand/stamps-stripe-icon.png", contentType: "image/png", wantPrefix: []byte{0x89, 0x50, 0x4e, 0x47}},
		{path: "/brand/terminal-trove-preview.png", contentType: "image/png", wantPrefix: []byte{0x89, 0x50, 0x4e, 0x47}},
		{path: "/brand/terminal-trove-preview.gif", contentType: "image/gif", wantPrefix: []byte{'G', 'I', 'F', '8'}},
		{path: "/brand/stamps-public-launch-demo.gif", contentType: "image/gif", wantPrefix: []byte{'G', 'I', 'F', '8'}},
		{path: "/brand/stamps-public-launch-demo.mp4", contentType: "video/mp4", wantBody: "ftyp"},
		{path: "/brand/stamps-public-launch-demo.webm", contentType: "video/webm", wantPrefix: []byte{0x1a, 0x45, 0xdf, 0xa3}},
		{path: "/brand/stamps-public-launch-demo.tape", contentType: "text/plain; charset=utf-8", wantBody: "Output internal/web/assets/stamps-public-launch-demo.gif"},
		{path: "/brand/stamps-public-launch-demo-light.gif", contentType: "image/gif", wantPrefix: []byte{'G', 'I', 'F', '8'}},
		{path: "/brand/stamps-public-launch-demo-light.mp4", contentType: "video/mp4", wantBody: "ftyp"},
		{path: "/brand/stamps-public-launch-demo-light.webm", contentType: "video/webm", wantPrefix: []byte{0x1a, 0x45, 0xdf, 0xa3}},
		{path: "/brand/stamps-public-launch-demo-light.tape", contentType: "text/plain; charset=utf-8", wantBody: "Output internal/web/assets/stamps-public-launch-demo-light.gif"},
		{path: "/site.webmanifest", contentType: "application/manifest+json; charset=utf-8", wantBody: `"name": "stamps.sh"`},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != tc.contentType {
			t.Fatalf("%s content type = %q, want %q", tc.path, got, tc.contentType)
		}
		if got := rec.Header().Get("Cache-Control"); got != PublicCacheControl {
			t.Fatalf("%s cache control = %q, want %q", tc.path, got, PublicCacheControl)
		}
		if len(tc.wantPrefix) > 0 && !strings.HasPrefix(rec.Body.String(), string(tc.wantPrefix)) {
			t.Fatalf("%s body does not have expected binary prefix", tc.path)
		}
		if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Fatalf("%s body missing %q", tc.path, tc.wantBody)
		}
	}
}

func TestPublicPagesDoNotExposePrivateOperationalData(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	for _, path := range []string{"/", "/pricing", "/faq", "/support", "/privacy", "/terms"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		mux.ServeHTTP(rec, req)

		body := rec.Body.String()
		lowerBody := strings.ToLower(body)
		for _, forbidden := range []string{
			"cs_test_",
			"pi_",
			"checkout.stripe",
			"checkout tokens",
			"sk_test",
			"whsec_",
			"token=",
			"provider IDs",
			"provider_submission_id",
			"raw Stripe URLs",
			"123 Main St",
			"staging",
			"proof",
			"pre-launch",
			"proof-mode",
			"sandbox",
			"fake",
			"Launch pricing is still pending",
			"launch product",
			"pending",
			"service margin",
			"USPS-compatible fulfillment",
			"Draft terms",
			"owner",
			"legal review",
			"provider",
		} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s body exposed forbidden value %q", path, forbidden)
			}
		}
		for _, forbidden := range []string{
			"receipt email",
			"receipt information",
		} {
			if strings.Contains(lowerBody, forbidden) {
				t.Fatalf("%s body exposed customer-facing receipt wording %q", path, forbidden)
			}
		}
	}
}

func TestHomepageKeepsCopyMinimal(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	mux.ServeHTTP(rec, req)

	body := rec.Body.String()
	for _, removed := range []string{
		"Write something worth mailing.",
		"Preview the page.",
		"Pay in the browser.",
		"USPS-compatible fulfillment",
		"The website is the front porch.",
		"<ol",
		"<footer",
		"accent-soft",
		"#18795d",
	} {
		if strings.Contains(body, removed) {
			t.Fatalf("homepage still contains %q", removed)
		}
	}
}

func TestHomepageCommandIsCopyButton(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	mux.ServeHTTP(rec, req)

	body := rec.Body.String()
	for _, want := range []string{
		`<button class="command-copy" type="button"`,
		`data-copy-command="ssh stamps.sh"`,
		`aria-label="Copy command: ssh stamps.sh"`,
		`aria-describedby="copy-status"`,
		`class="terminal-cursor"`,
		`class="copy-affordance"`,
		`role="status" aria-live="polite"`,
		`navigator.clipboard.writeText(text)`,
		`Copied ssh stamps.sh`,
		`--accent: #e5483e`,
		`--accent-dark: #b7352d`,
		`width: 0.64ch`,
		`line-height: 1.25`,
		`@media (prefers-reduced-motion: reduce)`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("homepage copy command missing %q", want)
		}
	}

	for _, removed := range []string{
		`<p class="command"`,
		`<code>ssh stamps.sh</code>`,
		`class="terminal-cursor-label"`,
		`min-width: 4.25ch`,
		`min-width: 5.8ch`,
	} {
		if strings.Contains(body, removed) {
			t.Fatalf("homepage still contains static command markup %q", removed)
		}
	}
}

func TestHomepageHasMobileTerminalNav(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	mux.ServeHTTP(rec, req)

	body := rec.Body.String()
	for _, want := range []string{
		`<body class="home-page">`,
		`<nav class="site-nav" aria-label="Main navigation">`,
		`<nav class="home-mobile-nav" aria-label="Main navigation">`,
		`.home-page .site-nav`,
		`.home-mobile-nav`,
		`content: "> ";`,
		`text-transform: lowercase;`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("homepage terminal nav missing %q", want)
		}
	}
	hintIndex := strings.Index(body, `<p class="mail-hint">`)
	navIndex := strings.Index(body, `<nav class="home-mobile-nav"`)
	if hintIndex == -1 || navIndex == -1 || navIndex < hintIndex {
		t.Fatalf("homepage mobile nav should render after the mail hint")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/pricing", nil)
	mux.ServeHTTP(rec, req)

	if body := rec.Body.String(); !strings.Contains(body, `<body class="content-page">`) {
		t.Fatalf("secondary page missing content-page body class")
	}
}

func TestPublicRoutesAreExact(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPublicRoutes(mux)

	for _, path := range []string{"/pay/example", "/webhooks/stripe", "/healthz", "/pricing/extra"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
	}
}
