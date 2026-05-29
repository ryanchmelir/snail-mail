package domain

import (
	"errors"
	"testing"
)

func TestNewLetterDraftNormalizesInputs(t *testing.T) {
	letter := NewLetterDraft(" Ada ", " Grace ", NewAddress(" 123 Main St "), " Hello ")

	if letter.State != StateDraft {
		t.Fatalf("state = %s, want %s", letter.State, StateDraft)
	}
	if letter.FromName != "Ada" {
		t.Fatalf("from name = %q, want %q", letter.FromName, "Ada")
	}
	if letter.ToName != "Grace" {
		t.Fatalf("to name = %q, want %q", letter.ToName, "Grace")
	}
	if got := letter.ToAddress.String(); got != "123 Main St" {
		t.Fatalf("address = %q, want %q", got, "123 Main St")
	}
	if letter.Body != "Hello" {
		t.Fatalf("body = %q, want %q", letter.Body, "Hello")
	}
}

func TestLetterTransitionAllowsHappyPath(t *testing.T) {
	letter := NewLetterDraft("Ada", "Grace", NewAddress("123 Main St"), "Hello")

	path := []LetterState{
		StateValidatingAddress,
		StateAddressValidated,
		StateRendering,
		StateRendered,
		StatePricing,
		StatePriced,
		StatePaymentAuthorized,
		StateQueued,
		StateSubmittedToProvider,
		StateAcceptedByProvider,
		StateMailed,
	}

	for _, next := range path {
		if !letter.CanTransitionTo(next) {
			t.Fatalf("expected transition %s -> %s to be allowed", letter.State, next)
		}
		if err := letter.TransitionTo(next); err != nil {
			t.Fatalf("transition to %s failed: %v", next, err)
		}
	}

	if !letter.State.Terminal() {
		t.Fatalf("%s should be terminal", letter.State)
	}
}

func TestLetterTransitionRejectsInvalidMove(t *testing.T) {
	letter := NewLetterDraft("Ada", "Grace", NewAddress("123 Main St"), "Hello")

	err := letter.TransitionTo(StateQueued)
	if !errors.Is(err, ErrInvalidLetterTransition) {
		t.Fatalf("error = %v, want ErrInvalidLetterTransition", err)
	}
	if letter.State != StateDraft {
		t.Fatalf("state changed to %s after rejected transition", letter.State)
	}
}

func TestLetterTransitionRejectsUnknownState(t *testing.T) {
	letter := Letter{State: LetterState("mystery")}

	err := letter.TransitionTo(StateDraft)
	if !errors.Is(err, ErrInvalidLetterState) {
		t.Fatalf("error = %v, want ErrInvalidLetterState", err)
	}
}

func TestLetterTransitionRejectsUnknownNextState(t *testing.T) {
	letter := NewLetterDraft("Ada", "Grace", NewAddress("123 Main St"), "Hello")

	err := letter.TransitionTo(LetterState("mystery"))
	if !errors.Is(err, ErrInvalidLetterState) {
		t.Fatalf("error = %v, want ErrInvalidLetterState", err)
	}
}
