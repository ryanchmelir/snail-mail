package main

import (
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/app"
)

func TestFulfillmentWorkerGateDefaultsDisabled(t *testing.T) {
	clearFulfillmentWorkerGateEnv(t)

	gate, err := fulfillmentWorkerGateFromEnv()
	if err != nil {
		t.Fatalf("gate: %v", err)
	}
	if gate.Enabled || gate.Mode != "" || gate.Message == "" {
		t.Fatalf("gate = %#v, want disabled with operator message", gate)
	}
}

func TestFulfillmentWorkerGateAllowsStandardEnabledMode(t *testing.T) {
	clearFulfillmentWorkerGateEnv(t)
	t.Setenv("SNAILMAIL_FULFILLMENT_ENABLED", "true")

	gate, err := fulfillmentWorkerGateFromEnv()
	if err != nil {
		t.Fatalf("gate: %v", err)
	}
	if !gate.Enabled || gate.Mode != "standard" {
		t.Fatalf("gate = %#v, want standard enabled", gate)
	}
}

func TestFulfillmentWorkerGateAllowsLobTestWorkerMode(t *testing.T) {
	clearFulfillmentWorkerGateEnv(t)
	t.Setenv("SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED", "true")
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")

	gate, err := fulfillmentWorkerGateFromEnv()
	if err != nil {
		t.Fatalf("gate: %v", err)
	}
	if !gate.Enabled || gate.Mode != "lob_test" {
		t.Fatalf("gate = %#v, want Lob test mode enabled", gate)
	}
}

func TestFulfillmentWorkerGateRejectsUnsafeLobTestWorkerModes(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantError error
	}{
		{
			name: "loop",
			env: map[string]string{
				"SNAILMAIL_FULFILLMENT_WORKER_LOOP": "true",
				"SNAILMAIL_FULFILLMENT_PROVIDER":    "lob",
				"LOB_API_KEY":                       "test_lob_key",
			},
		},
		{
			name: "live sends",
			env: map[string]string{
				"SNAILMAIL_FULFILLMENT_LIVE_SENDS": "true",
				"SNAILMAIL_FULFILLMENT_PROVIDER":   "lob",
				"LOB_API_KEY":                      "test_lob_key",
			},
			wantError: app.ErrLiveFulfillmentDisabled,
		},
		{
			name: "live key",
			env: map[string]string{
				"SNAILMAIL_FULFILLMENT_PROVIDER": "lob",
				"LOB_API_KEY":                    "live_lob_key",
			},
			wantError: app.ErrLiveFulfillmentDisabled,
		},
		{
			name: "missing test key",
			env: map[string]string{
				"SNAILMAIL_FULFILLMENT_PROVIDER": "lob",
			},
			wantError: app.ErrFulfillmentConfigurationInvalid,
		},
		{
			name: "provider mismatch",
			env: map[string]string{
				"SNAILMAIL_FULFILLMENT_PROVIDER": "fake",
				"LOB_API_KEY":                    "test_lob_key",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearFulfillmentWorkerGateEnv(t)
			t.Setenv("SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED", "true")
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			_, err := fulfillmentWorkerGateFromEnv()
			if err == nil {
				t.Fatal("expected error")
			}
			if tt.wantError != nil && !errors.Is(err, tt.wantError) {
				t.Fatalf("error = %v, want %v", err, tt.wantError)
			}
		})
	}
}

func clearFulfillmentWorkerGateEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"SNAILMAIL_FULFILLMENT_ENABLED",
		"SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED",
		"SNAILMAIL_FULFILLMENT_WORKER_LOOP",
		"SNAILMAIL_FULFILLMENT_LIVE_SENDS",
		"SNAILMAIL_FULFILLMENT_PROVIDER",
		"LOB_API_KEY",
	} {
		t.Setenv(key, "")
	}
}
