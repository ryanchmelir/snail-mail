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
			want: []string{"Launch pricing is still pending.", "No subscription is planned for launch."},
		},
		{
			path: "/faq",
			want: []string{"What is stamps.sh?", "Can I send a batch of letters?"},
		},
		{
			path: "/support",
			want: []string{"support@stamps.sh", "Please do not send private letter content"},
		},
		{
			path: "/privacy",
			want: []string{"Addresses and letter content", "Customer-facing archive and deletion controls are still being finalized"},
		},
		{
			path: "/terms",
			want: []string{"Draft terms.", "owner and legal review"},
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
		for _, want := range tc.want {
			if !strings.Contains(body, want) {
				t.Fatalf("%s body missing %q", tc.path, want)
			}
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
		for _, forbidden := range []string{
			"cs_test_",
			"pi_",
			"checkout.stripe",
			"sk_test",
			"whsec_",
			"token=",
			"provider_submission_id",
			"123 Main St",
		} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s body exposed forbidden value %q", path, forbidden)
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
