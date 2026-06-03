package address

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
		if got := r.URL.Query().Get("case"); got != "proper" {
			t.Fatalf("case query = %q, want proper", got)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "live_lob_key" || password != "" {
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
				"recipient":"Grace Hopper",
				"primary_line":"123 Main St",
				"secondary_line":"Apt 4",
				"urbanization":"",
				"last_line":"Arlington VA 22201-1000",
			"valid_address":true,
			"deliverability":"deliverable",
			"components":{
				"primary_number":"123",
				"street_name":"MAIN",
				"secondary_designator":"APT",
				"secondary_number":"4",
				"address_type":"residential",
				"record_type":"street",
				"zip_code_type":"standard",
				"default_building_address":false
			},
			"deliverability_analysis":{
				"dpv_confirmation":"Y",
				"dpv_footnotes":"AABB",
				"dpv_active":"Y",
				"dpv_vacant":"N",
				"ews_match":false
			},
			"lob_confidence_score":{"score":87,"level":"high"},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{
		APIKey:  "live_lob_key",
		BaseURL: server.URL,
	})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:            "user_1",
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              "Grace Hopper",
		StructuredAddress: domain.NewStructuredAddress("123 Main St", "Apt 4", "Arlington", "VA", "22201", "US"),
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
	if result.NormalizedName != "Grace Hopper" {
		t.Fatalf("normalized name = %q", result.NormalizedName)
	}
	if got := result.NormalizedAddress.String(); got != "123 Main St\nApt 4\nArlington VA 22201-1000" {
		t.Fatalf("normalized address = %q", got)
	}
	if math.Abs(result.ConfidenceScore-0.87) > 0.0001 {
		t.Fatalf("confidence score = %f, want 0.87", result.ConfidenceScore)
	}
	if result.Decision.Outcome != ValidationDecisionAutoContinue || result.Decision.CorrectionClass != ValidationCorrectionSafeStandardization {
		t.Fatalf("decision = %#v, want auto_continue/safe_standardization", result.Decision)
	}
	if result.Evidence.DeliveryPoint.DPVConfirmation != "Y" || !hasString(result.Evidence.DeliveryPoint.DPVFootnotes, "AA") || !hasString(result.Evidence.DeliveryPoint.DPVFootnotes, "BB") {
		t.Fatalf("evidence delivery point = %#v", result.Evidence.DeliveryPoint)
	}
	if result.Evidence.Components.PrimaryNumberPresent != EvidenceYes || result.Evidence.Components.SecondaryPresent != EvidenceYes {
		t.Fatalf("evidence components = %#v", result.Evidence.Components)
	}
}

func TestLobProviderMapsStructuredComparisonEvidence(t *testing.T) {
	tests := []struct {
		name            string
		primaryLine     string
		lastLine        string
		primaryNumber   string
		streetName      string
		wantOutcome     ValidationDecisionOutcome
		wantReason      string
		wantZIPPlusFour EvidenceState
	}{
		{
			name:            "zip plus four addition is safe",
			primaryLine:     "123 MAIN ST",
			lastLine:        "ARLINGTON VA 22201-1000",
			primaryNumber:   "123",
			streetName:      "MAIN",
			wantOutcome:     ValidationDecisionAutoContinue,
			wantReason:      "dpv_delivery_point_confirmed",
			wantZIPPlusFour: EvidenceYes,
		},
		{
			name:          "primary number changed needs user choice",
			primaryLine:   "124 MAIN ST",
			lastLine:      "ARLINGTON VA 22201-1000",
			primaryNumber: "124",
			streetName:    "MAIN",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "primary_number_changed",
		},
		{
			name:          "street name changed needs user choice",
			primaryLine:   "123 MAINE ST",
			lastLine:      "ARLINGTON VA 22201-1000",
			primaryNumber: "123",
			streetName:    "MAINE",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "street_name_changed",
		},
		{
			name:          "street suffix changed needs user choice",
			primaryLine:   "123 MAIN AVE",
			lastLine:      "ARLINGTON VA 22201-1000",
			primaryNumber: "123",
			streetName:    "MAIN",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "street_suffix_changed",
		},
		{
			name:          "city changed needs user choice",
			primaryLine:   "123 MAIN ST",
			lastLine:      "ALEXANDRIA VA 22201-1000",
			primaryNumber: "123",
			streetName:    "MAIN",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "city_changed",
		},
		{
			name:          "state changed needs user choice",
			primaryLine:   "123 MAIN ST",
			lastLine:      "ARLINGTON MD 22201-1000",
			primaryNumber: "123",
			streetName:    "MAIN",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "state_changed",
		},
		{
			name:          "five digit zip changed needs user choice",
			primaryLine:   "123 MAIN ST",
			lastLine:      "ARLINGTON VA 22202-1000",
			primaryNumber: "123",
			streetName:    "MAIN",
			wantOutcome:   ValidationDecisionNeedsUserChoice,
			wantReason:    "five_digit_zip_changed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"id":"us_ver_lob_compare",
					"recipient":"GRACE HOPPER",
					"primary_line":` + strconvQuote(tt.primaryLine) + `,
					"last_line":` + strconvQuote(tt.lastLine) + `,
					"valid_address":true,
					"deliverability":"deliverable",
					"components":{
						"primary_number":` + strconvQuote(tt.primaryNumber) + `,
						"street_name":` + strconvQuote(tt.streetName) + `,
						"zip_code_type":"standard",
						"default_building_address":false
					},
					"deliverability_analysis":{
						"dpv_confirmation":"Y",
						"dpv_footnotes":"AABB",
						"dpv_active":"Y",
						"dpv_vacant":"N",
						"ews_match":false
					},
					"lob_confidence_score":{"score":95,"level":"high"},
					"object":"us_verification"
				}`))
			}))
			defer server.Close()

			provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
			result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
				UserID:            "user_1",
				Purpose:           domain.AddressValidationPurposeRecipient,
				Name:              "Grace Hopper",
				StructuredAddress: domain.NewStructuredAddress("123 Main Street", "", "Arlington", "VA", "22201", "US"),
			})
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if result.Decision.Outcome != tt.wantOutcome || !hasString(result.Decision.Reasons, tt.wantReason) {
				t.Fatalf("decision = %#v, want outcome=%s reason=%s", result.Decision, tt.wantOutcome, tt.wantReason)
			}
			if tt.wantZIPPlusFour != "" && result.Evidence.Components.ZIPPlus4Added != tt.wantZIPPlusFour {
				t.Fatalf("zip+4 evidence = %s, want %s", result.Evidence.Components.ZIPPlus4Added, tt.wantZIPPlusFour)
			}
		})
	}
}

func TestLobProviderMapsDeliverabilityStatuses(t *testing.T) {
	tests := []struct {
		deliverability string
		status         domain.AddressValidationStatus
		correction     domain.AddressValidationCorrection
		dpv            string
		footnotes      string
	}{
		{"deliverable", domain.AddressValidationDeliverable, domain.AddressCorrectionNone, "Y", "AABB"},
		{"deliverable_missing_unit", domain.AddressValidationNeedsCorrection, domain.AddressCorrectionMissingUnit, "D", "AAN1"},
		{"deliverable_incorrect_unit", domain.AddressValidationNeedsCorrection, domain.AddressCorrectionIncorrectUnit, "S", "AACC"},
		{"deliverable_unnecessary_unit", domain.AddressValidationDeliverable, domain.AddressCorrectionNone, "Y", "AABB"},
		{"undeliverable", domain.AddressValidationUndeliverable, domain.AddressCorrectionUnknown, "N", "AA"},
		{"new_lob_status", domain.AddressValidationProviderUnavailable, domain.AddressCorrectionUnknown, "Y", "AABB"},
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
					"valid_address":true,
					"deliverability":` + strconvQuote(tt.deliverability) + `,
					"components":{
						"primary_number":"123",
						"street_name":"MAIN",
						"zip_code_type":"standard",
						"default_building_address":false
					},
					"deliverability_analysis":{
						"dpv_confirmation":` + strconvQuote(tt.dpv) + `,
						"dpv_footnotes":` + strconvQuote(tt.footnotes) + `,
						"dpv_active":"Y",
						"dpv_vacant":"N",
						"ews_match":false
					},
					"lob_confidence_score":{"score":95,"level":"high"},
					"object":"us_verification"
				}`))
			}))
			defer server.Close()

			provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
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

func TestLobProviderUSVerificationTestModeRequestBodies(t *testing.T) {
	tests := []struct {
		name                   string
		address                domain.StructuredAddress
		responseDeliverability string
		expectedBody           string
		expectedStatus         domain.AddressValidationStatus
		expectedCorrection     domain.AddressValidationCorrection
		expectedOutcome        ValidationDecisionOutcome
		expectedReason         string
		expectedFixture        bool
	}{
		{
			name:                   "deliverable",
			address:                domain.NewStructuredAddress("deliverable", "", "Test", "FL", "11111", "US"),
			responseDeliverability: "deliverable",
			expectedBody:           `{"primary_line":"deliverable","recipient":"Fixture Recipient","zip_code":"11111"}`,
			expectedStatus:         domain.AddressValidationDeliverable,
			expectedCorrection:     domain.AddressCorrectionNone,
			expectedOutcome:        ValidationDecisionAutoContinue,
			expectedReason:         "lob_test_fixture_deliverable",
			expectedFixture:        true,
		},
		{
			name:                   "missing unit",
			address:                domain.NewStructuredAddress("missing unit", "", "Test", "FL", "11111", "US"),
			responseDeliverability: "deliverable_missing_unit",
			expectedBody:           `{"primary_line":"missing unit","recipient":"Fixture Recipient","zip_code":"11111"}`,
			expectedStatus:         domain.AddressValidationNeedsCorrection,
			expectedCorrection:     domain.AddressCorrectionMissingUnit,
			expectedOutcome:        ValidationDecisionNeedsUserChoice,
			expectedReason:         "provider_missing_unit",
			expectedFixture:        true,
		},
		{
			name:                   "incorrect unit",
			address:                domain.NewStructuredAddress("incorrect unit", "", "Test", "FL", "11111", "US"),
			responseDeliverability: "deliverable_incorrect_unit",
			expectedBody:           `{"primary_line":"incorrect unit","recipient":"Fixture Recipient","zip_code":"11111"}`,
			expectedStatus:         domain.AddressValidationNeedsCorrection,
			expectedCorrection:     domain.AddressCorrectionIncorrectUnit,
			expectedOutcome:        ValidationDecisionNeedsUserChoice,
			expectedReason:         "provider_incorrect_unit",
			expectedFixture:        true,
		},
		{
			name:                   "undeliverable block match",
			address:                domain.NewStructuredAddress("undeliverable block match", "", "Test", "FL", "11111", "US"),
			responseDeliverability: "undeliverable",
			expectedBody:           `{"primary_line":"undeliverable block match","recipient":"Fixture Recipient","zip_code":"11111"}`,
			expectedStatus:         domain.AddressValidationUndeliverable,
			expectedCorrection:     domain.AddressCorrectionUnknown,
			expectedOutcome:        ValidationDecisionBlockUndeliverable,
			expectedReason:         "provider_undeliverable",
			expectedFixture:        true,
		},
		{
			name:                   "arbitrary real-looking test key address",
			address:                domain.NewStructuredAddress("4218 Kings Ct.", "", "Jacksonville", "FL", "32217", "US"),
			responseDeliverability: "undeliverable",
			expectedBody:           `{"city":"Jacksonville","primary_line":"4218 Kings Ct.","recipient":"Fixture Recipient","state":"FL","zip_code":"32217"}`,
			expectedStatus:         domain.AddressValidationProviderUnavailable,
			expectedCorrection:     domain.AddressCorrectionUnknown,
			expectedOutcome:        ValidationDecisionBlockProviderUnavailable,
			expectedReason:         "lob_test_fixture_required",
			expectedFixture:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read body: %v", err)
				}
				if got := string(body); got != tt.expectedBody {
					t.Fatalf("request body = %s, want %s", got, tt.expectedBody)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"id":"us_ver_lob_test_fixture_shape",
					"recipient":"FIXTURE RECIPIENT",
					"primary_line":"FIXTURE PRIMARY",
					"last_line":"TEST FL 11111",
					"valid_address":true,
					"deliverability":` + strconvQuote(tt.responseDeliverability) + `,
					"components":{},
					"deliverability_analysis":{},
					"lob_confidence_score":{},
					"object":"us_verification"
				}`))
			}))
			defer server.Close()

			provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
			result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
				UserID:            "user_1",
				Purpose:           domain.AddressValidationPurposeRecipient,
				Name:              "Fixture Recipient",
				StructuredAddress: tt.address,
			})
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if result.Status != tt.expectedStatus || result.CorrectionRequired != tt.expectedCorrection || result.Decision.Outcome != tt.expectedOutcome {
				t.Fatalf("result status/correction/outcome = %s/%s/%s, want %s/%s/%s", result.Status, result.CorrectionRequired, result.Decision.Outcome, tt.expectedStatus, tt.expectedCorrection, tt.expectedOutcome)
			}
			if result.Evidence.ProviderMode != "test" || result.Evidence.ProviderFixture != tt.expectedFixture {
				t.Fatalf("evidence mode/fixture = %q/%t, want test/%t", result.Evidence.ProviderMode, result.Evidence.ProviderFixture, tt.expectedFixture)
			}
			if !hasString(result.Decision.Reasons, tt.expectedReason) {
				t.Fatalf("decision reasons = %#v, want %q", result.Decision.Reasons, tt.expectedReason)
			}
		})
	}
}

func TestLobProviderDoesNotTreatNonFixtureTestModeAsRealDeliverability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["primary_line"] != "4218 Kings Ct." || payload["zip_code"] != "32217" {
			t.Fatalf("payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_test_nonfixture",
			"recipient":"RYAN CHMELIR",
			"primary_line":"4218 KINGS CT",
			"last_line":"JACKSONVILLE FL 32217",
			"valid_address":true,
			"deliverability":"undeliverable",
			"components":{"primary_number":"4218","street_name":"KINGS"},
			"deliverability_analysis":{"dpv_confirmation":"N","dpv_footnotes":"AA"},
			"lob_confidence_score":{"score":1,"level":"low"},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    "Ryan Chmelir",
		Address: domain.NewAddress("4218 Kings Ct.\nJacksonville, FL 32217"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if result.Status != domain.AddressValidationProviderUnavailable || result.Decision.Outcome != ValidationDecisionBlockProviderUnavailable {
		t.Fatalf("result = %#v, want provider unavailable for non-fixture test mode", result)
	}
	if result.Evidence.ProviderMode != "test" || result.Evidence.ProviderFixture {
		t.Fatalf("evidence mode/fixture = %q/%t, want test/false", result.Evidence.ProviderMode, result.Evidence.ProviderFixture)
	}
	if !hasString(result.Decision.Reasons, "lob_test_fixture_required") {
		t.Fatalf("decision reasons = %#v, want lob_test_fixture_required", result.Decision.Reasons)
	}
}

func TestLobProviderAllowsDocumentedTestModeFixtureDeliverability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["primary_line"] != "undeliverable block match" || payload["zip_code"] != "11111" {
			t.Fatalf("payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_test_fixture",
			"recipient":"GRACE HOPPER",
			"primary_line":"UNDELIVERABLE BLOCK MATCH",
			"last_line":"TEST FL 11111",
			"valid_address":true,
			"deliverability":"undeliverable",
			"components":{},
			"deliverability_analysis":{},
			"lob_confidence_score":{},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("undeliverable block match\nTest, FL 11111"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if result.Status != domain.AddressValidationUndeliverable || result.Decision.Outcome != ValidationDecisionBlockUndeliverable {
		t.Fatalf("result = %#v, want undeliverable fixture to remain blocked", result)
	}
	if result.Evidence.ProviderMode != "test" || !result.Evidence.ProviderFixture {
		t.Fatalf("evidence mode/fixture = %q/%t, want test/true", result.Evidence.ProviderMode, result.Evidence.ProviderFixture)
	}
}

func TestLobProviderAllowsSingleLineDocumentedTestModeFixture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["primary_line"] != "deliverable" || payload["zip_code"] != "11111" {
			t.Fatalf("payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_test_deliverable",
			"recipient":"RYAN CHMELIR",
			"primary_line":"DELIVERABLE",
			"last_line":"TEST FL 11111",
			"valid_address":true,
			"deliverability":"deliverable",
			"components":{},
			"deliverability_analysis":{},
			"lob_confidence_score":{},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "test_lob_key", BaseURL: server.URL})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    "Ryan Chmelir",
		Address: domain.NewAddress("deliverable"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if result.Status != domain.AddressValidationDeliverable || result.Decision.Outcome != ValidationDecisionAutoContinue {
		t.Fatalf("result = %#v, want deliverable fixture to auto-continue", result)
	}
	if result.Evidence.ProviderMode != "test" || !result.Evidence.ProviderFixture {
		t.Fatalf("evidence mode/fixture = %q/%t, want test/true", result.Evidence.ProviderMode, result.Evidence.ProviderFixture)
	}
}

func TestLobProviderLiveKeyDoesNotUseTestFixtureShortcut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["primary_line"] != "deliverable" || payload["zip_code"] != "11111" {
			t.Fatalf("payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_live_fixture_text",
			"recipient":"RYAN CHMELIR",
			"primary_line":"DELIVERABLE",
			"last_line":"TEST FL 11111",
			"valid_address":true,
			"deliverability":"deliverable",
			"components":{},
			"deliverability_analysis":{},
			"lob_confidence_score":{},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    "Ryan Chmelir",
		Address: domain.NewAddress("deliverable"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if result.Status == domain.AddressValidationDeliverable || result.Decision.Outcome == ValidationDecisionAutoContinue {
		t.Fatalf("result = %#v, want live fixture-shaped response to require live evidence", result)
	}
	if result.Evidence.ProviderMode != "live" || result.Evidence.ProviderFixture != true {
		t.Fatalf("evidence mode/fixture = %q/%t, want live/true", result.Evidence.ProviderMode, result.Evidence.ProviderFixture)
	}
	if hasString(result.Decision.Reasons, "lob_test_fixture_deliverable") {
		t.Fatalf("decision reasons = %#v, must not use test fixture shortcut for live keys", result.Decision.Reasons)
	}
}

func TestLobProviderFailsClosedOnUnknownEvidence(t *testing.T) {
	tests := []struct {
		name     string
		analysis string
		reason   string
	}{
		{
			name:     "missing dpv confirmation",
			analysis: `"deliverability_analysis":{"dpv_footnotes":"AABB","dpv_active":"Y","dpv_vacant":"N"}`,
			reason:   "missing_dpv_confirmation",
		},
		{
			name:     "unknown dpv confirmation",
			analysis: `"deliverability_analysis":{"dpv_confirmation":"Z","dpv_footnotes":"AABB","dpv_active":"Y","dpv_vacant":"N"}`,
			reason:   "unknown_dpv_confirmation",
		},
		{
			name:     "unknown dpv footnote",
			analysis: `"deliverability_analysis":{"dpv_confirmation":"Y","dpv_footnotes":"AABBZZ","dpv_active":"Y","dpv_vacant":"N"}`,
			reason:   "unknown_dpv_footnote",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"id":"us_ver_lob_unknown_evidence",
					"recipient":"GRACE HOPPER",
					"primary_line":"123 MAIN ST",
					"last_line":"ARLINGTON VA 22201-1000",
					"valid_address":true,
					"deliverability":"deliverable",
					"components":{
						"primary_number":"123",
						"street_name":"MAIN",
						"zip_code_type":"standard",
						"default_building_address":false
					},
					` + tt.analysis + `,
					"lob_confidence_score":{"score":95,"level":"high"},
					"object":"us_verification"
				}`))
			}))
			defer server.Close()

			provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
			result, err := provider.ValidateAddress(context.Background(), lobValidationRequest())
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if result.Status != domain.AddressValidationProviderUnavailable || result.Decision.Outcome != ValidationDecisionBlockProviderUnavailable {
				t.Fatalf("result = %#v, want provider unavailable decision", result)
			}
			if !hasString(result.Decision.Reasons, tt.reason) {
				t.Fatalf("decision reasons = %#v, want %q", result.Decision.Reasons, tt.reason)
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

	provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
	result, err := provider.ValidateAddress(context.Background(), ValidationRequest{
		UserID:  "user_1",
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nArlington VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if result.Status != domain.AddressValidationProviderUnavailable || !hasString(result.Decision.Reasons, "missing_dpv_confirmation") {
		t.Fatalf("result = %#v, want fail-closed missing DPV evidence", result)
	}
}

func TestLobProviderRedactsAPIErrorBodies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"message":"bad address: 123 Secret St Arlington VA 22201"}}`))
	}))
	defer server.Close()

	provider := NewLobProvider(LobConfig{APIKey: "live_lob_key", BaseURL: server.URL})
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

func hasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
