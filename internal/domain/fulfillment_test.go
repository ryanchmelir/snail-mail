package domain

import "testing"

func TestFulfillmentSubmissionStatusValidityAndMapping(t *testing.T) {
	tests := []struct {
		status FulfillmentSubmissionStatus
		state  LetterState
	}{
		{FulfillmentStatusPending, StateQueued},
		{FulfillmentStatusSubmissionUnknown, StateQueued},
		{FulfillmentStatusSubmitted, StateSubmittedToProvider},
		{FulfillmentStatusAccepted, StateAcceptedByProvider},
		{FulfillmentStatusMailed, StateMailed},
		{FulfillmentStatusFailed, StateFailed},
		{FulfillmentStatusCancelled, StateCancelled},
	}

	for _, tc := range tests {
		if !tc.status.Valid() {
			t.Fatalf("%s should be valid", tc.status)
		}
		got, ok := tc.status.LetterState()
		if !ok || got != tc.state {
			t.Fatalf("%s maps to %s/%v, want %s/true", tc.status, got, ok, tc.state)
		}
	}
	if FulfillmentSubmissionStatus("mystery").Valid() {
		t.Fatal("unknown fulfillment status should not be valid")
	}
	if !FulfillmentStatusMailed.Terminal() || !FulfillmentStatusFailed.Terminal() || !FulfillmentStatusCancelled.Terminal() {
		t.Fatal("mailed, failed, and cancelled should be terminal")
	}
	if FulfillmentStatusSubmitted.Terminal() {
		t.Fatal("submitted should not be terminal")
	}
}

func TestFulfillmentSubmissionValidation(t *testing.T) {
	submission := NewFulfillmentSubmission("user_1", "letter_1", "artifact_1", "payment_1", "fulfill-key")
	submission.Provider = "fake"

	if !submission.Valid() {
		t.Fatal("complete fulfillment submission should be valid")
	}
	submission.Provider = ""
	if submission.Valid() {
		t.Fatal("submission without provider should be invalid")
	}
}
