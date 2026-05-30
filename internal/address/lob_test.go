package address

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

func TestLobProviderVerifiesUSAddressWithAuthAndComponents(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodPost || r.URL.Path != "/v1/us_verifications" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("case"); got != "upper" {
			t.Fatalf("case query = %q, want upper", got)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "test_lob_key" || password != "" {
			t.Fatalf("basic auth = %q/%q/%v", username, password, ok)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("content type = %q", got)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["recipient"] != "Grace Hopper" ||
			payload["primary_line"] != "123 Main St" ||
			payload["secondary_line"] != "Apt 4" ||
			payload["city"] != "Arlington" ||
			payload["state"] != "VA" ||
			payload["zip_code"] != "22201" {
			t.Fatalf("payload = %#v", payload)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_123",
			"recipient":"GRACE HOPPER",
			"primary_line":"123 MAIN ST",
			"secondary_line":"APT 4",
			"urbanization":"",
			"last_line":"ARLINGTON VA 22201-1000",
			"deliverability":"deliverable",
			"lob_confidence_score":{"score":87,"level":"high"},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nApt 4\nArlington, VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if result.Provider != ProviderLob || result.ProviderReferenceID != "us_ver_lob_123" {
		t.Fatalf("provider result = %#v", result)
	}
	if result.Status != domain.AddressValidationDeliverable || result.CorrectionRequired != domain.AddressCorrectionNone {
		t.Fatalf("status/correction = %s/%s", result.Status, result.CorrectionRequired)
	}
	if result.NormalizedName != "GRACE HOPPER" {
		t.Fatalf("normalized name = %q", result.NormalizedName)
	}
	if got := result.NormalizedAddress.String(); got != "123 MAIN ST\nAPT 4\nARLINGTON VA 22201-1000" {
		t.Fatalf("normalized address = %q", got)
	}
	if math.Abs(result.ConfidenceScore-0.87) > 0.0001 {
		t.Fatalf("confidence score = %f, want 0.87", result.ConfidenceScore)
	}
}

func TestLobProviderMapsDeliverabilityStatuses(t *testing.T) {
	tests := []struct {
		deliverability string
		status         domain.AddressValidationStatus
		correction     domain.AddressValidationCorrection
	}{
		{"deliverable", domain.AddressValidationDeliverable, domain.AddressCorrectionNone},
		{"deliverable_missing_unit", domain.AddressValidationNeedsCorrection, domain.AddressCorrectionMissingUnit},
		{"deliverable_incorrect_unit", domain.AddressValidationNeedsCorrection, domain.AddressCorrectionIncorrectUnit},
		{"deliverable_unnecessary_unit", domain.AddressValidationNeedsCorrection, domain.AddressCorrectionUnnecessaryUnit},
		{"undeliverable", domain.AddressValidationUndeliverable, domain.AddressCorrectionUnknown},
		{"new_lob_status", domain.AddressValidationProviderUnavailable, domain.AddressCorrectionUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.deliverability, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"id":"us_ver_lob_status",
					"recipient":"GRACE HOPPER",
					"primary_line":"123 MAIN ST",
					"last_line":"ARLINGTON VA 22201-1000",
					"deliverability":` + strconvQuote(tt.deliverability) + `,
					"object":"us_verification"
				}`))
			}))
			defer server.Close()

			provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
			result, err := provider.ValidateAddress(context.Background(), lobValidationRequest())
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if result.Status != tt.status || result.CorrectionRequired != tt.correction {
				t.Fatalf("status/correction = %s/%s, want %s/%s", result.Status, result.CorrectionRequired, tt.status, tt.correction)
			}
			if result.ProviderRawStatus != tt.deliverability {
				t.Fatalf("raw status = %q, want %q", result.ProviderRawStatus, tt.deliverability)
			}
		})
	}
}

func TestLobProviderFallsBackToSingleLineAddressPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["address"] != "123 Main St, Arlington VA 22201" || payload["primary_line"] != "" {
			t.Fatalf("payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_single",
			"primary_line":"123 MAIN ST",
			"last_line":"ARLINGTON VA 22201-1000",
			"deliverability":"deliverable"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
	_, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nArlington VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
}

func TestLobProviderRedactsAPIErrorBodies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"message":"bad address: 123 Secret St Arlington VA 22201"}}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
	_, err := provider.ValidateAddress(context.Background(), lobValidationRequest())
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr LobAddressAPIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("error = %v, want LobAddressAPIError 422", err)
	}
	if strings.Contains(err.Error(), "123 Secret St") || strings.Contains(err.Error(), "Arlington") {
		t.Fatalf("error leaked address: %v", err)
	}
}

func TestLobProviderRejectsNonUSAddress(t *testing.T) {
	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key"})
	_, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("370 Water St\nSummerside, PE C1N 1C4"),
		Country: "CA",
	})
	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("error = %v, want ErrProviderUnavailable", err)
	}
}

func lobValidationRequest() ValidationRequest {
	return ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nArlington, VA 22201"),
		Country: "US",
	}
}

func strconvQuote(value string) string {
	b, _ := json.Marshal(value)
	return string(b)
}
