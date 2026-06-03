package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestContactServiceSavesContact(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	contact, err := service.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    " Grace Hopper ",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}
	if contact.ID == "" {
		t.Fatal("contact id should be assigned")
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("name = %q", contact.Name)
	}

	contacts, err := service.ListContacts(ctx, user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(contacts) != 1 || contacts[0].ID != contact.ID {
		t.Fatalf("contacts = %#v", contacts)
	}
}

func TestContactServiceRejectsIncompleteContact(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	_, err = service.SaveContact(ctx, user.ID, "", ContactInput{Name: "No Address"})
	if !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatalf("error = %v, want ErrInvalidArgument", err)
	}
}

func TestContactServiceDeletesContact(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	other, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}
	contact, err := service.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}
	if err := service.DeleteContact(ctx, other.ID, contact.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("delete from other user error = %v, want ErrNotFound", err)
	}
	if err := service.DeleteContact(ctx, user.ID, contact.ID); err != nil {
		t.Fatalf("delete contact: %v", err)
	}
	contacts, err := service.ListContacts(ctx, user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(contacts) != 0 {
		t.Fatalf("contacts = %#v, want empty", contacts)
	}
	if err := service.DeleteContact(ctx, user.ID, contact.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("delete missing contact error = %v, want ErrNotFound", err)
	}
}

func TestContactServiceSavesRecipientFromDraft(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	contact, err := service.SaveFromDraft(ctx, user.ID, DraftInput{
		ToName:  "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save from draft: %v", err)
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("name = %q", contact.Name)
	}
}

func TestContactServiceAttachesApprovedAddressValidation(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatal("approved validation should have canonical address")
	}

	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:                canonical.Name,
		Address:             canonical.Address.String(),
		AddressValidationID: validation.ID,
	})
	if err != nil {
		t.Fatalf("save checked contact: %v", err)
	}
	if contact.Address.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("contact address = %q, want canonical corrected address", contact.Address.String())
	}
	if contact.AddressValidationApprovalID == "" || contact.AddressValidationID != validation.ID || contact.AddressValidationCheckedAt == nil || !contact.HasReusableRecipientAddressValidation() {
		t.Fatalf("contact validation metadata = %#v, want reusable approved metadata", contact)
	}

	review, err := validationService.ReviewSavedRecipientValidation(ctx, contact)
	if err != nil {
		t.Fatalf("review saved recipient validation: %v", err)
	}
	if !review.CanUseForMail || review.ValidationID != validation.ID {
		t.Fatalf("saved recipient review = %#v, want reusable checked address", review)
	}

	updated, err := contacts.SaveContact(ctx, user.ID, contact.ID, ContactInput{
		Name:    "Grace Hopper",
		Address: "456 Edited St\nArlington, VA 22202",
	})
	if err != nil {
		t.Fatalf("edit contact: %v", err)
	}
	if updated.AddressValidationApprovalID != "" || updated.AddressValidationID != "" || updated.AddressValidationCheckedAt != nil || updated.AddressValidationFingerprint != "" {
		t.Fatalf("edited contact should clear validation metadata: %#v", updated)
	}
}

func TestContactServiceRejectsMismatchedAddressValidation(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}

	_, err = contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:                "Grace Hopper",
		Address:             "999 Other St\nArlington, VA 22201",
		AddressValidationID: validation.ID,
	})
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("mismatched validation error = %v, want ErrConflict", err)
	}
}

func TestContactServiceCanAttachValidationToExistingMatchingContact(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "123 MAIN ST\nARLINGTON, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	contact, err = contacts.AttachApprovedAddressValidation(ctx, user.ID, contact.ID, validation.ID)
	if err != nil {
		t.Fatalf("attach approved validation: %v", err)
	}
	if contact.AddressValidationApprovalID == "" || contact.AddressValidationID != validation.ID || !contact.HasReusableRecipientAddressValidation() {
		t.Fatalf("attached contact = %#v, want reusable metadata", contact)
	}
}

func TestContactServiceAttachSilentlyAppliesSafeStandardizationToUnchangedSavedRecipient(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := validationService.ContinueRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Deliverable St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("continue recipient: %v", err)
	}
	if review.SavedRecordUpdatePolicy != AddressValidationSavedRecordUpdateSafeStandardization {
		t.Fatalf("review policy = %s, want safe_standardization", review.SavedRecordUpdatePolicy)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Deliverable St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	contact, err = contacts.AttachApprovedAddressValidation(ctx, user.ID, contact.ID, review.ValidationID)
	if err != nil {
		t.Fatalf("attach approved validation: %v", err)
	}
	if contact.Address.String() != "123 DELIVERABLE ST\nARLINGTON, VA 22201" {
		t.Fatalf("contact address = %q, want provider-normalized safe standardization", contact.Address.String())
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("contact name = %q, want entered name", contact.Name)
	}
	if contact.AddressValidationApprovalID != review.ApprovalID || !contact.HasReusableRecipientAddressValidation() {
		t.Fatalf("attached contact = %#v, want reusable approval metadata", contact)
	}
}

func TestContactServiceAttachAppliesAcceptedMaterialSuggestionToUnchangedSavedRecipient(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	if _, err := validationService.ApproveAddressValidation(ctx, user.ID, validation.ID); err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Needs-Correction St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	contact, err = contacts.AttachApprovedAddressValidation(ctx, user.ID, contact.ID, validation.ID)
	if err != nil {
		t.Fatalf("attach accepted material correction: %v", err)
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("contact name = %q, want entered name", contact.Name)
	}
	if contact.Address.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("contact address = %q, want accepted provider suggestion", contact.Address.String())
	}
	if contact.AddressValidationApprovalID == "" || contact.AddressValidationID != validation.ID || !contact.HasReusableRecipientAddressValidation() {
		t.Fatalf("contact validation metadata = %#v, want reusable accepted material suggestion", contact)
	}
}

func TestContactServiceAttachRejectsMaterialSuggestionAfterManualDivergence(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	if _, err := validationService.ApproveAddressValidation(ctx, user.ID, validation.ID); err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "124 Edited St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save manually diverged contact: %v", err)
	}

	_, err = contacts.AttachApprovedAddressValidation(ctx, user.ID, contact.ID, validation.ID)
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("attach material correction after divergence error = %v, want ErrConflict", err)
	}
	unchanged, err := store.GetContact(ctx, contact.ID)
	if err != nil {
		t.Fatalf("get contact: %v", err)
	}
	if unchanged.Address.String() != contact.Address.String() || unchanged.AddressValidationApprovalID != "" {
		t.Fatalf("contact changed after rejected material attach: %#v", unchanged)
	}
}

func TestContactServiceAttachRejectsManualEditAwayFromSavedRecipient(t *testing.T) {
	store := memory.NewStore()
	contacts := NewContactService(store)
	validationService := NewAddressValidationService(store, nil)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := validationService.ContinueRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Deliverable St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("continue recipient: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    "Grace Hopper",
		Address: "124 Edited St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	_, err = contacts.AttachApprovedAddressValidation(ctx, user.ID, contact.ID, review.ValidationID)
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("attach edited contact error = %v, want ErrConflict", err)
	}
}
