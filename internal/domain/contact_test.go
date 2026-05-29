package domain

import "testing"

func TestNewContactNormalizesName(t *testing.T) {
	contact := NewContact("user_1", "  Grace Hopper  ", NewAddress("123 Main St"))

	if contact.Name != "Grace Hopper" {
		t.Fatalf("name = %q", contact.Name)
	}
	if !contact.Valid() {
		t.Fatal("contact should be valid")
	}
}

func TestContactRequiresAddress(t *testing.T) {
	contact := NewContact("user_1", "Grace Hopper", NewAddress(""))

	if contact.Valid() {
		t.Fatal("contact without address should be invalid")
	}
}
