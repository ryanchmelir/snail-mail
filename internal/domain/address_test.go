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
