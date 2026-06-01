package domain

import (
	"reflect"
	"testing"
)

func TestNewAddressTrimsAndDropsBlankLines(t *testing.T) {
	addr := NewAddress("  123 Main St  \n\n  Apt 4 \n City, ST 12345 ")

	want := []string{"123 Main St", "Apt 4", "City, ST 12345"}
	if got := addr.Lines(); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %#v, want %#v", got, want)
	}
}

func TestAddressLinesReturnsCopy(t *testing.T) {
	addr := NewAddress("123 Main St")
	lines := addr.Lines()
	lines[0] = "changed"

	if got := addr.String(); got != "123 Main St" {
		t.Fatalf("address mutated through Lines copy: %q", got)
	}
}

func TestAddressEmpty(t *testing.T) {
	if !NewAddress(" \n\t\n").Empty() {
		t.Fatal("blank address should be empty")
	}
	if NewAddress("123 Main St").Empty() {
		t.Fatal("non-blank address should not be empty")
	}
}

func TestStructuredAddressRendersUSPSMailingLines(t *testing.T) {
	address := NewStructuredAddress(" 123 Main St ", " Apt 4 ", " Arlington ", " va ", "22201-1000", "")

	if !address.ValidUS() {
		t.Fatalf("structured address should be valid: %#v", address)
	}
	if got := address.MailingAddress().String(); got != "123 Main St\nApt 4\nArlington, VA 22201-1000" {
		t.Fatalf("mailing lines = %q", got)
	}
}

func TestStructuredAddressFromLegacyLines(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "comma last line", raw: "123 Main St\nArlington, VA 22201"},
		{name: "space last line", raw: "123 Main St\nArlington VA 22201"},
		{name: "secondary line", raw: "123 Main St\nApt 4\nArlington, VA 22201"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			structured, ok := StructuredAddressFromLegacyLines(NewAddress(tt.raw), "US")
			if !ok {
				t.Fatalf("legacy parse failed for %q", tt.raw)
			}
			if structured.Street1 != "123 Main St" || structured.City != "Arlington" || structured.State != "VA" || structured.PostalCode != "22201" {
				t.Fatalf("structured = %#v", structured)
			}
		})
	}
}
