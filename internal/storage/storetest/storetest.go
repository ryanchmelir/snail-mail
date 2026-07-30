package storetest

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type Factory func(t testing.TB) storage.Store

func Run(t *testing.T, factory Factory) {
	t.Helper()

	t.Run("identity lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		identity, err := store.LinkSSHIdentity(ctx, domain.NewSSHIdentity(" SHA256:abc123 ", user.ID))
		if err != nil {
			t.Fatalf("link identity: %v", err)
		}
		if identity.Fingerprint != "SHA256:abc123" {
			t.Fatalf("fingerprint = %q, want SHA256:abc123", identity.Fingerprint)
		}

		got, err := store.GetUserBySSHFingerprint(ctx, "SHA256:abc123")
		if err != nil {
			t.Fatalf("get user by fingerprint: %v", err)
		}
		if got.ID != user.ID {
			t.Fatalf("user id = %s, want %s", got.ID, user.ID)
		}

		if _, err := store.LinkSSHIdentity(ctx, domain.NewSSHIdentity("SHA256:abc123", user.ID)); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate link error = %v, want ErrConflict", err)
		}

		if err := store.RevokeSSHIdentity(ctx, "SHA256:abc123"); err != nil {
			t.Fatalf("revoke identity: %v", err)
		}
		if _, err := store.GetUserBySSHFingerprint(ctx, "SHA256:abc123"); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("revoked identity lookup error = %v, want ErrNotFound", err)
		}
	})

	t.Run("invite lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		invite, err := store.CreateInvite(ctx, domain.NewInvite(" ABC123 "))
		if err != nil {
			t.Fatalf("create invite: %v", err)
		}
		if invite.ID == "" {
			t.Fatal("invite id should be assigned")
		}
		if invite.Code != "abc123" {
			t.Fatalf("invite code = %q, want abc123", invite.Code)
		}
		if invite.Claimed() {
			t.Fatal("new invite should not be claimed")
		}

		if _, err := store.CreateInvite(ctx, domain.NewInvite("abc123")); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate invite error = %v, want ErrConflict", err)
		}

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		claimed, err := store.ClaimInvite(ctx, "invite-abc123", user.ID, "SHA256:abc")
		if err != nil {
			t.Fatalf("claim invite: %v", err)
		}
		if !claimed.Claimed() {
			t.Fatal("claimed invite should be claimed")
		}
		if claimed.ClaimedByUserID != user.ID {
			t.Fatalf("claimed user = %s, want %s", claimed.ClaimedByUserID, user.ID)
		}
		if claimed.ClaimedFingerprint != "SHA256:abc" {
			t.Fatalf("claimed fingerprint = %q", claimed.ClaimedFingerprint)
		}

		if _, err := store.ClaimInvite(ctx, "abc123", user.ID, "SHA256:again"); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("second claim error = %v, want ErrConflict", err)
		}
	})

	t.Run("draft lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
		draft, err := store.SaveDraft(ctx, domain.NewDraft(user.ID, letter))
		if err != nil {
			t.Fatalf("save draft: %v", err)
		}
		if draft.ID == "" {
			t.Fatal("draft id should be assigned")
		}
		if draft.CreatedAt.IsZero() || draft.UpdatedAt.IsZero() {
			t.Fatal("draft timestamps should be assigned")
		}
		if draft.Letter.UserID != user.ID {
			t.Fatalf("draft letter user id = %s, want %s", draft.Letter.UserID, user.ID)
		}

		createdAt := draft.CreatedAt
		draft.Letter.Body = "Updated"
		updated, err := store.SaveDraft(ctx, draft)
		if err != nil {
			t.Fatalf("update draft: %v", err)
		}
		if !updated.CreatedAt.Equal(createdAt) {
			t.Fatalf("created at changed from %s to %s", createdAt, updated.CreatedAt)
		}
		if updated.UpdatedAt.Before(createdAt) {
			t.Fatalf("updated at %s should not be before created at %s", updated.UpdatedAt, createdAt)
		}

		got, err := store.GetDraft(ctx, draft.ID)
		if err != nil {
			t.Fatalf("get draft: %v", err)
		}
		if got.Letter.Body != "Updated" {
			t.Fatalf("body = %q, want Updated", got.Letter.Body)
		}
	})

	t.Run("contact lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		contact, err := store.SaveContact(ctx, domain.NewContact(user.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201")))
		if err != nil {
			t.Fatalf("save contact: %v", err)
		}
		if contact.ID == "" {
			t.Fatal("contact id should be assigned")
		}
		if contact.CreatedAt.IsZero() || contact.UpdatedAt.IsZero() {
			t.Fatal("contact timestamps should be assigned")
		}

		got, err := store.GetContact(ctx, contact.ID)
		if err != nil {
			t.Fatalf("get contact: %v", err)
		}
		if got.Name != "Grace Hopper" || got.Address.String() != "123 Main St\nArlington, VA 22201" {
			t.Fatalf("contact = %#v", got)
		}

		contact.Address = domain.NewAddress("456 State St\nArlington, VA 22202")
		updated, err := store.SaveContact(ctx, contact)
		if err != nil {
			t.Fatalf("update contact: %v", err)
		}
		if !updated.CreatedAt.Equal(contact.CreatedAt) {
			t.Fatalf("created at changed from %s to %s", contact.CreatedAt, updated.CreatedAt)
		}
		if updated.Address.String() != "456 State St\nArlington, VA 22202" {
			t.Fatalf("updated address = %q", updated.Address.String())
		}

		validation := createStoreTestAddressValidation(t, ctx, store, user.ID, domain.AddressValidationPurposeRecipient, "Ada Lovelace", domain.NewAddress("789 CODE AVE\nARLINGTON, VA 22203"))
		approval, err := store.GetAddressValidationApprovalByValidation(ctx, validation.ID)
		if err != nil {
			t.Fatalf("get contact validation approval: %v", err)
		}
		checkedContact := domain.NewContact(user.ID, "Ada Lovelace", domain.NewAddress("789 CODE AVE\nARLINGTON, VA 22203"))
		checkedContact.ApplyRecipientAddressValidationApproval(approval.ID, validation.ID, validation.CreatedAt)
		checkedContact, err = store.SaveContact(ctx, checkedContact)
		if err != nil {
			t.Fatalf("save checked contact: %v", err)
		}
		if checkedContact.AddressValidationApprovalID != approval.ID || checkedContact.AddressValidationID != validation.ID || checkedContact.AddressValidationCheckedAt == nil || !checkedContact.HasReusableRecipientAddressValidation() {
			t.Fatalf("checked contact metadata = %#v", checkedContact)
		}
		gotChecked, err := store.GetContact(ctx, checkedContact.ID)
		if err != nil {
			t.Fatalf("get checked contact: %v", err)
		}
		if gotChecked.AddressValidationApprovalID != approval.ID || gotChecked.AddressValidationID != validation.ID || gotChecked.AddressValidationCheckedAt == nil || gotChecked.AddressValidationFingerprint != checkedContact.AddressValidationFingerprint {
			t.Fatalf("stored checked contact = %#v, want metadata %#v", gotChecked, checkedContact)
		}
		checkedContact.Address = domain.NewAddress("999 Changed Ave\nArlington, VA 22204")
		checkedContact.ClearAddressValidation()
		checkedContact, err = store.SaveContact(ctx, checkedContact)
		if err != nil {
			t.Fatalf("save edited checked contact: %v", err)
		}
		if checkedContact.AddressValidationApprovalID != "" || checkedContact.AddressValidationID != "" || checkedContact.AddressValidationCheckedAt != nil || checkedContact.AddressValidationFingerprint != "" {
			t.Fatalf("edited checked contact should clear metadata: %#v", checkedContact)
		}

		contacts, err := store.ListContacts(ctx, user.ID)
		if err != nil {
			t.Fatalf("list contacts: %v", err)
		}
		if len(contacts) != 2 {
			t.Fatalf("contact count = %d, want 2", len(contacts))
		}
		if contacts[0].Name != "Ada Lovelace" || contacts[1].Name != "Grace Hopper" {
			t.Fatalf("contacts sorted by name = %#v", contacts)
		}

		if err := store.DeleteContact(ctx, contact.ID); err != nil {
			t.Fatalf("delete contact: %v", err)
		}
		if _, err := store.GetContact(ctx, contact.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("get deleted contact error = %v, want ErrNotFound", err)
		}
		if err := store.DeleteContact(ctx, contact.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("delete missing contact error = %v, want ErrNotFound", err)
		}
	})

	t.Run("structured address fields", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		structured := domain.NewStructuredAddress("123 Main St", "Apt 4", "Arlington", "VA", "22201", "US")
		contact, err := store.SaveContact(ctx, domain.NewStructuredContact(user.ID, "Grace Hopper", structured))
		if err != nil {
			t.Fatalf("save structured contact: %v", err)
		}
		gotContact, err := store.GetContact(ctx, contact.ID)
		if err != nil {
			t.Fatalf("get structured contact: %v", err)
		}
		if gotContact.StructuredAddress != structured {
			t.Fatalf("structured contact address = %#v, want %#v", gotContact.StructuredAddress, structured)
		}
		if gotContact.Address.String() != "123 Main St\nApt 4\nArlington, VA 22201" {
			t.Fatalf("structured contact mailing lines = %q", gotContact.Address.String())
		}

		legacy, err := store.SaveContact(ctx, domain.NewContact(user.ID, "Legacy Lines", domain.NewAddress("1 Legacy Way\nArlington, VA 22201")))
		if err != nil {
			t.Fatalf("save legacy contact: %v", err)
		}
		gotLegacy, err := store.GetContact(ctx, legacy.ID)
		if err != nil {
			t.Fatalf("get legacy contact: %v", err)
		}
		if gotLegacy.Address.String() != "1 Legacy Way\nArlington, VA 22201" || !gotLegacy.StructuredAddress.Empty() {
			t.Fatalf("legacy contact corrupted during structured migration: %#v", gotLegacy)
		}

		returnAddress := domain.NewStructuredReturnAddress(user.ID, "Ada Lovelace", domain.NewStructuredAddress("2 Return Way", "", "New York", "NY", "10001", "US"))
		returnAddress, err = store.SaveReturnAddress(ctx, returnAddress)
		if err != nil {
			t.Fatalf("save structured return address: %v", err)
		}
		gotReturnAddress, err := store.GetReturnAddress(ctx, user.ID)
		if err != nil {
			t.Fatalf("get structured return address: %v", err)
		}
		if gotReturnAddress.StructuredAddress.Street1 != "2 Return Way" || gotReturnAddress.Address.String() != "2 Return Way\nNew York, NY 10001" {
			t.Fatalf("structured return address = %#v", gotReturnAddress)
		}
	})

	t.Run("return address lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		if _, err := store.GetReturnAddress(ctx, user.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("missing return address error = %v, want ErrNotFound", err)
		}

		returnAddress := domain.NewReturnAddress(user.ID, " Ada Lovelace ", domain.NewAddress("1 Return Way\nNew York, NY 10001"), "us")
		returnAddress.ReceiptEmail = " ada@example.test "
		returnAddress, err = store.SaveReturnAddress(ctx, returnAddress)
		if err != nil {
			t.Fatalf("save return address: %v", err)
		}
		if returnAddress.ID == "" {
			t.Fatal("return address id should be assigned")
		}
		if returnAddress.Name != "Ada Lovelace" || returnAddress.Country != "US" || returnAddress.ReceiptEmail != "ada@example.test" {
			t.Fatalf("normalized return address = %#v", returnAddress)
		}
		if returnAddress.CreatedAt.IsZero() || returnAddress.UpdatedAt.IsZero() {
			t.Fatal("return address timestamps should be assigned")
		}

		got, err := store.GetReturnAddress(ctx, user.ID)
		if err != nil {
			t.Fatalf("get return address: %v", err)
		}
		if got.ID != returnAddress.ID || got.Address.String() != "1 Return Way\nNew York, NY 10001" || got.ReceiptEmail != "ada@example.test" {
			t.Fatalf("stored return address = %#v", got)
		}

		validation := createStoreTestAddressValidation(t, ctx, store, user.ID, domain.AddressValidationPurposeReturn, "Ada Lovelace", domain.NewAddress("2 Return Way\nNew York, NY 10002"))
		approval, err := store.GetAddressValidationApprovalByValidation(ctx, validation.ID)
		if err != nil {
			t.Fatalf("get return validation approval: %v", err)
		}
		updated := domain.NewReturnAddress(user.ID, "Ada Lovelace", domain.NewAddress("2 RETURN WAY\nNEW YORK, NY 10002"), "US")
		updated.ReceiptEmail = "receipt@example.test"
		updated.ID = returnAddress.ID
		updated.ApplyReturnAddressValidationApproval(approval.ID, validation.ID)
		updated, err = store.SaveReturnAddress(ctx, updated)
		if err != nil {
			t.Fatalf("update return address: %v", err)
		}
		if updated.ID != returnAddress.ID {
			t.Fatalf("return address id changed from %s to %s", returnAddress.ID, updated.ID)
		}
		if !updated.CreatedAt.Equal(returnAddress.CreatedAt) {
			t.Fatalf("created at changed from %s to %s", returnAddress.CreatedAt, updated.CreatedAt)
		}
		if updated.AddressValidationApprovalID != approval.ID || updated.AddressValidationID != validation.ID {
			t.Fatalf("approval/validation id = %s/%s, want %s/%s", updated.AddressValidationApprovalID, updated.AddressValidationID, approval.ID, validation.ID)
		}
		if updated.ReceiptEmail != "receipt@example.test" {
			t.Fatalf("updated receipt email = %q", updated.ReceiptEmail)
		}

		other, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create other user: %v", err)
		}
		updated.UserID = other.ID
		updated.ClearAddressValidation()
		if _, err := store.SaveReturnAddress(ctx, updated); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("cross-user return address update error = %v, want ErrConflict", err)
		}
	})

	t.Run("address validation lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		validation := domain.NewAddressValidation(
			user.ID,
			domain.AddressValidationPurposeRecipient,
			"Grace Hopper",
			domain.NewAddress("123 Input St\nArlington, VA 22201"),
		)
		validation.NormalizedName = "Grace Hopper"
		validation.NormalizedAddress = domain.NewAddress("123 INPUT ST\nARLINGTON, VA 22201")
		validation.Country = "US"
		validation.Status = domain.AddressValidationNeedsCorrection
		validation.Deliverability = "deliverable"
		validation.CorrectionRequired = domain.AddressCorrectionStandardized
		validation.Provider = "fake"
		validation.ProviderReferenceID = "av_fake_contract"
		validation.ProviderRawStatus = "needs-correction"
		validation.ConfidenceScore = 0.86
		validation.EvidenceVersion = "address_validation_evidence.v1"
		validation.ProviderEvidenceJSON = `{"delivery_point":{"dpv_confirmation":"Y"}}`
		validation.EvidenceHash = "evidence-hash-contract"
		validation.DecisionOutcome = domain.AddressValidationDecisionNeedsUserChoice
		validation.CorrectionClass = domain.AddressValidationCorrectionClassMaterialCorrection
		validation.DecisionReasonCodes = []string{"provider_missing_unit"}

		validation, err = store.CreateAddressValidation(ctx, validation)
		if err != nil {
			t.Fatalf("create address validation: %v", err)
		}
		if validation.ID == "" {
			t.Fatal("address validation id should be assigned")
		}
		if validation.CreatedAt.IsZero() || validation.UpdatedAt.IsZero() {
			t.Fatal("address validation timestamps should be assigned")
		}
		if validation.Approved || validation.ApprovedAt != nil {
			t.Fatalf("new validation should not be approved: %#v", validation)
		}

		got, err := store.GetAddressValidation(ctx, validation.ID)
		if err != nil {
			t.Fatalf("get address validation: %v", err)
		}
		if got.InputAddress.String() != "123 Input St\nArlington, VA 22201" {
			t.Fatalf("input address = %q", got.InputAddress.String())
		}
		if got.NormalizedAddress.String() != "123 INPUT ST\nARLINGTON, VA 22201" {
			t.Fatalf("normalized address = %q", got.NormalizedAddress.String())
		}
		if got.EvidenceVersion != validation.EvidenceVersion ||
			got.ProviderEvidenceJSON == "" ||
			got.EvidenceHash != validation.EvidenceHash ||
			got.DecisionOutcome != validation.DecisionOutcome ||
			got.CorrectionClass != validation.CorrectionClass ||
			len(got.DecisionReasonCodes) != 1 ||
			got.DecisionReasonCodes[0] != "provider_missing_unit" {
			t.Fatalf("stored evidence/decision fields = %#v", got)
		}
		buildApproval := func(validation domain.AddressValidation) domain.AddressValidationApproval {
			approval := domain.AddressValidationApproval{
				ValidationID:          validation.ID,
				UserID:                validation.UserID,
				Purpose:               validation.Purpose,
				DecisionOutcome:       validation.DecisionOutcome,
				CorrectionClass:       validation.CorrectionClass,
				ApprovalKind:          domain.AddressValidationApprovalUserSelected,
				SelectedName:          validation.NormalizedName,
				SelectedAddress:       validation.NormalizedAddress,
				SelectedCountry:       validation.Country,
				SelectedAddressSource: domain.AddressValidationSelectedAddressProviderNormalized,
				ReasonCodes:           validation.DecisionReasonCodes,
				EvidenceVersion:       validation.EvidenceVersion,
				EvidenceHash:          validation.EvidenceHash,
			}
			approval.SelectedAddressFingerprint = domain.AddressValidationFingerprint(approval.UserID, approval.Purpose, approval.SelectedName, approval.SelectedAddress, approval.SelectedCountry)
			return approval
		}
		if _, err := store.CreateAddressValidationApproval(ctx, buildApproval(validation)); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("unapproved validation approval error = %v, want ErrConflict", err)
		}

		second := domain.NewAddressValidation(
			user.ID,
			domain.AddressValidationPurposeRecipient,
			"Grace Hopper",
			domain.NewAddress("123 Undeliverable St\nArlington, VA 22201"),
		)
		second.Status = domain.AddressValidationUndeliverable
		second.CorrectionRequired = domain.AddressCorrectionUnknown
		second.Provider = "fake"
		second.ProviderRawStatus = "undeliverable"
		second, err = store.CreateAddressValidation(ctx, second)
		if err != nil {
			t.Fatalf("create second address validation: %v", err)
		}

		listed, err := store.ListAddressValidations(ctx, user.ID, domain.AddressValidationPurposeRecipient, 10)
		if err != nil {
			t.Fatalf("list address validations: %v", err)
		}
		if len(listed) != 2 || listed[0].ID != second.ID || listed[1].ID != validation.ID {
			t.Fatalf("listed validations = %#v, want latest first", listed)
		}

		approved, err := store.ApproveAddressValidation(ctx, validation.ID)
		if err != nil {
			t.Fatalf("approve address validation: %v", err)
		}
		if !approved.Approved || approved.ApprovedAt == nil {
			t.Fatalf("approved validation = %#v", approved)
		}
		approval := buildApproval(approved)
		approval, err = store.CreateAddressValidationApproval(ctx, approval)
		if err != nil {
			t.Fatalf("create address validation approval: %v", err)
		}
		if approval.ID == "" || approval.CreatedAt.IsZero() {
			t.Fatalf("approval id/timestamp = %#v", approval)
		}
		gotApproval, err := store.GetAddressValidationApproval(ctx, approval.ID)
		if err != nil {
			t.Fatalf("get address validation approval: %v", err)
		}
		if gotApproval.SelectedAddressFingerprint != approval.SelectedAddressFingerprint ||
			gotApproval.SelectedAddress.String() != approval.SelectedAddress.String() ||
			len(gotApproval.ReasonCodes) != 1 ||
			gotApproval.ReasonCodes[0] != "provider_missing_unit" {
			t.Fatalf("stored approval = %#v, want %#v", gotApproval, approval)
		}
		byValidation, err := store.GetAddressValidationApprovalByValidation(ctx, approved.ID)
		if err != nil {
			t.Fatalf("get approval by validation: %v", err)
		}
		if byValidation.ID != approval.ID {
			t.Fatalf("approval by validation id = %s, want %s", byValidation.ID, approval.ID)
		}
		listedApprovals, err := store.ListAddressValidationApprovals(ctx, user.ID, domain.AddressValidationPurposeRecipient, 10)
		if err != nil {
			t.Fatalf("list address validation approvals: %v", err)
		}
		if len(listedApprovals) != 1 || listedApprovals[0].ID != approval.ID {
			t.Fatalf("listed approvals = %#v, want approval %s", listedApprovals, approval.ID)
		}
		duplicateApproval := approval
		duplicateApproval.ID = ""
		if _, err := store.CreateAddressValidationApproval(ctx, duplicateApproval); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate approval error = %v, want ErrConflict", err)
		}
		if _, err := store.ApproveAddressValidation(ctx, second.ID); !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("approve undeliverable error = %v, want ErrConflict", err)
		}
	})

	t.Run("address validation usage", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		createUsageValidation := func(provider string, purpose domain.AddressValidationPurpose, status domain.AddressValidationStatus, deliverability string, correction domain.AddressValidationCorrection, rawStatus string, approved bool) domain.AddressValidation {
			t.Helper()
			validation := domain.NewAddressValidation(
				user.ID,
				purpose,
				"Usage Tester",
				domain.NewAddress("10 Usage St\nBoston, MA 02110"),
			)
			validation.NormalizedName = "Usage Tester"
			validation.NormalizedAddress = domain.NewAddress("10 USAGE ST\nBOSTON, MA 02110")
			validation.Country = "US"
			validation.Status = status
			validation.Deliverability = deliverability
			validation.CorrectionRequired = correction
			validation.Provider = provider
			validation.ProviderRawStatus = rawStatus
			created, err := store.CreateAddressValidation(ctx, validation)
			if err != nil {
				t.Fatalf("create usage validation: %v", err)
			}
			if approved {
				created, err = store.ApproveAddressValidation(ctx, created.ID)
				if err != nil {
					t.Fatalf("approve usage validation: %v", err)
				}
			}
			return created
		}

		createUsageValidation("fake", domain.AddressValidationPurposeRecipient, domain.AddressValidationDeliverable, "deliverable", domain.AddressCorrectionNone, "deliverable", true)
		createUsageValidation("lob", domain.AddressValidationPurposeRecipient, domain.AddressValidationNeedsCorrection, "deliverable_missing_unit", domain.AddressCorrectionMissingUnit, "deliverable_missing_unit", false)
		createUsageValidation("lob", domain.AddressValidationPurposeReturn, domain.AddressValidationProviderUnavailable, "unknown", domain.AddressCorrectionUnknown, "provider_error", false)

		usage, err := store.ListAddressValidationUsage(ctx, domain.AddressValidationUsageFilter{})
		if err != nil {
			t.Fatalf("list address validation usage: %v", err)
		}
		if len(usage) != 3 {
			t.Fatalf("usage bucket count = %d, want 3: %#v", len(usage), usage)
		}
		usageByKey := map[string]domain.AddressValidationUsageBucket{}
		for _, bucket := range usage {
			usageByKey[addressValidationUsageBucketKey(bucket)] = bucket
		}
		fakeBucket := usageByKey["fake|recipient|deliverable|deliverable|none|deliverable"]
		if fakeBucket.RequestCount != 1 || fakeBucket.ApprovedCount != 1 {
			t.Fatalf("fake bucket = %#v, want one approved request", fakeBucket)
		}
		lobCorrectionBucket := usageByKey["lob|recipient|needs_correction|deliverable_missing_unit|missing_unit|deliverable_missing_unit"]
		if lobCorrectionBucket.RequestCount != 1 || lobCorrectionBucket.ApprovedCount != 0 {
			t.Fatalf("lob correction bucket = %#v, want one unapproved request", lobCorrectionBucket)
		}
		lobUnavailableBucket := usageByKey["lob|return|provider_unavailable|unknown|unknown|provider_error"]
		if lobUnavailableBucket.RequestCount != 1 || lobUnavailableBucket.ApprovedCount != 0 {
			t.Fatalf("lob unavailable bucket = %#v, want one unapproved request", lobUnavailableBucket)
		}

		lobUsage, err := store.ListAddressValidationUsage(ctx, domain.AddressValidationUsageFilter{Provider: " LOB "})
		if err != nil {
			t.Fatalf("list lob address validation usage: %v", err)
		}
		if totalAddressValidationRequests(lobUsage) != 2 {
			t.Fatalf("lob request count = %d, want 2: %#v", totalAddressValidationRequests(lobUsage), lobUsage)
		}

		returnUsage, err := store.ListAddressValidationUsage(ctx, domain.AddressValidationUsageFilter{Purpose: domain.AddressValidationPurposeReturn})
		if err != nil {
			t.Fatalf("list return address validation usage: %v", err)
		}
		if totalAddressValidationRequests(returnUsage) != 1 || returnUsage[0].Purpose != domain.AddressValidationPurposeReturn {
			t.Fatalf("return usage = %#v, want one return request", returnUsage)
		}

		futureUsage, err := store.ListAddressValidationUsage(ctx, domain.AddressValidationUsageFilter{Since: time.Now().UTC().Add(24 * time.Hour)})
		if err != nil {
			t.Fatalf("list future address validation usage: %v", err)
		}
		if len(futureUsage) != 0 {
			t.Fatalf("future usage = %#v, want no buckets", futureUsage)
		}

		_, err = store.ListAddressValidationUsage(ctx, domain.AddressValidationUsageFilter{Purpose: domain.AddressValidationPurpose("billing")})
		if !errors.Is(err, storage.ErrInvalidArgument) {
			t.Fatalf("invalid purpose error = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("letter events", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
		letter.UserID = user.ID
		recipientValidation := createStoreTestAddressValidation(t, ctx, store, user.ID, domain.AddressValidationPurposeRecipient, letter.ToName, letter.ToAddress)
		letter.RecipientAddressValidationID = recipientValidation.ID
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}
		if letter.ID == "" {
			t.Fatal("letter id should be assigned")
		}
		gotLetter, err := store.GetLetter(ctx, letter.ID)
		if err != nil {
			t.Fatalf("get letter: %v", err)
		}
		if gotLetter.RecipientAddressValidationID != recipientValidation.ID {
			t.Fatalf("letter recipient validation id = %s, want %s", gotLetter.RecipientAddressValidationID, recipientValidation.ID)
		}

		event, err := store.AppendMailEvent(ctx, domain.NewLetterStateEvent(letter, domain.StateDraft, domain.StateValidatingAddress, "address validation started"))
		if err != nil {
			t.Fatalf("append event: %v", err)
		}
		if event.ID == "" {
			t.Fatal("event id should be assigned")
		}
		if event.UserID != user.ID {
			t.Fatalf("event user id = %s, want %s", event.UserID, user.ID)
		}

		events, err := store.ListMailEvents(ctx, letter.ID)
		if err != nil {
			t.Fatalf("list events: %v", err)
		}
		if len(events) != 1 {
			t.Fatalf("event count = %d, want 1", len(events))
		}
		if events[0].Message != "address validation started" {
			t.Fatalf("message = %q", events[0].Message)
		}
	})

	t.Run("rendered artifact lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from a PDF")
		letter.UserID = user.ID
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}

		pdf := render.RenderPDFLetter(letter, render.PDFOptions{LineWidth: 24, LinesPerPage: 5})
		artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
			letter,
			pdf.Format,
			pdf.ContentHash,
			pdf.PageCount,
			pdf.WrittenPageCount,
			pdf.Content,
			render.PreviewLines(pdf, 6),
		))
		if err != nil {
			t.Fatalf("create rendered artifact: %v", err)
		}
		if artifact.ID == "" {
			t.Fatal("artifact id should be assigned")
		}
		if artifact.CreatedAt.IsZero() {
			t.Fatal("artifact created at should be assigned")
		}
		if artifact.ByteCount != len(pdf.Content) {
			t.Fatalf("artifact byte count = %d, want %d", artifact.ByteCount, len(pdf.Content))
		}
		if artifact.PageCount != pdf.PageCount || artifact.CustomerPageCount() != pdf.WrittenPageCount {
			t.Fatalf("artifact page counts = mailpiece %d written %d, want %d/%d", artifact.PageCount, artifact.CustomerPageCount(), pdf.PageCount, pdf.WrittenPageCount)
		}

		got, err := store.GetRenderedArtifact(ctx, artifact.ID)
		if err != nil {
			t.Fatalf("get rendered artifact: %v", err)
		}
		if got.ContentHash != pdf.ContentHash {
			t.Fatalf("content hash = %q, want %q", got.ContentHash, pdf.ContentHash)
		}
		if got.PageCount != pdf.PageCount || got.CustomerPageCount() != pdf.WrittenPageCount {
			t.Fatalf("stored artifact page counts = mailpiece %d written %d, want %d/%d", got.PageCount, got.CustomerPageCount(), pdf.PageCount, pdf.WrittenPageCount)
		}
		if !bytes.Equal(got.Content, pdf.Content) {
			t.Fatal("stored artifact content does not match rendered PDF")
		}
		if len(got.PreviewLines) == 0 {
			t.Fatal("preview lines should be stored")
		}

		got.Content[0] = 'x'
		got.PreviewLines[0] = "mutated"
		gotAgain, err := store.GetRenderedArtifact(ctx, artifact.ID)
		if err != nil {
			t.Fatalf("get rendered artifact again: %v", err)
		}
		if gotAgain.Content[0] == 'x' || gotAgain.PreviewLines[0] == "mutated" {
			t.Fatal("artifact reads should return defensive copies")
		}

		_, err = store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
			letter,
			pdf.Format,
			pdf.ContentHash,
			pdf.PageCount,
			pdf.WrittenPageCount,
			pdf.Content,
			render.PreviewLines(pdf, 6),
		))
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate artifact error = %v, want ErrConflict", err)
		}
	})

	t.Run("payment intent lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from checkout")
		letter.UserID = user.ID
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}

		pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
		artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
			letter,
			pdf.Format,
			pdf.ContentHash,
			pdf.PageCount,
			pdf.WrittenPageCount,
			pdf.Content,
			render.PreviewLines(pdf, 6),
		))
		if err != nil {
			t.Fatalf("create artifact: %v", err)
		}

		intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-"+artifact.ContentHash)
		intent.Provider = "fake"
		intent.ProviderIntentID = "cs_fake_contract"
		intent.ProviderCheckoutSessionID = "cs_fake_contract"
		intent.CheckoutURL = "https://checkout.example.test/pay"
		intent.Status = domain.PaymentIntentRequiresConfirmation
		intent.Currency = "USD"
		intent.AmountCents = 299
		intent.ArtifactHash = artifact.ContentHash
		intent.PageCount = artifact.CustomerPageCount()

		intent, err = store.CreatePaymentIntent(ctx, intent)
		if err != nil {
			t.Fatalf("create payment intent: %v", err)
		}
		if intent.ID == "" {
			t.Fatal("payment intent id should be assigned")
		}
		if intent.CreatedAt.IsZero() || intent.UpdatedAt.IsZero() {
			t.Fatal("payment intent timestamps should be assigned")
		}

		got, err := store.GetPaymentIntent(ctx, intent.ID)
		if err != nil {
			t.Fatalf("get payment intent: %v", err)
		}
		if got.ProviderIntentID != "cs_fake_contract" {
			t.Fatalf("provider intent id = %q", got.ProviderIntentID)
		}
		if got.CheckoutURL != "https://checkout.example.test/pay" {
			t.Fatalf("checkout url = %q", got.CheckoutURL)
		}
		got, err = store.GetPaymentIntentByIdempotencyKey(ctx, user.ID, intent.IdempotencyKey)
		if err != nil {
			t.Fatalf("get payment intent by idempotency key: %v", err)
		}
		if got.ID != intent.ID {
			t.Fatalf("intent id = %s, want %s", got.ID, intent.ID)
		}
		listed, err := store.ListPaymentIntents(ctx, user.ID)
		if err != nil {
			t.Fatalf("list payment intents: %v", err)
		}
		if len(listed) != 1 || listed[0].ID != intent.ID {
			t.Fatalf("listed payment intents = %#v, want %s", listed, intent.ID)
		}
		backfillIntents, err := store.ListPaymentIntentsForBackfill(ctx)
		if err != nil {
			t.Fatalf("list payment intents for backfill: %v", err)
		}
		if len(backfillIntents) != 1 || backfillIntents[0].ID != intent.ID {
			t.Fatalf("backfill payment intents = %#v, want %s", backfillIntents, intent.ID)
		}
		got, err = store.GetPaymentIntentByProviderIntent(ctx, "fake", "cs_fake_contract")
		if err != nil {
			t.Fatalf("get payment intent by provider intent: %v", err)
		}
		if got.ID != intent.ID {
			t.Fatalf("provider lookup intent id = %s, want %s", got.ID, intent.ID)
		}
		got, err = store.GetPaymentIntentByProviderReference(ctx, "fake", "cs_fake_contract")
		if err != nil {
			t.Fatalf("get payment intent by checkout session reference: %v", err)
		}
		if got.ID != intent.ID {
			t.Fatalf("checkout reference intent id = %s, want %s", got.ID, intent.ID)
		}

		withPaymentIntentRef, err := store.UpdatePaymentIntentProviderReferences(ctx, intent.ID, "cs_fake_contract", "pi_fake_contract")
		if err != nil {
			t.Fatalf("update payment provider references: %v", err)
		}
		if withPaymentIntentRef.ProviderPaymentIntentID != "pi_fake_contract" {
			t.Fatalf("provider payment intent id = %q", withPaymentIntentRef.ProviderPaymentIntentID)
		}
		got, err = store.GetPaymentIntentByProviderReference(ctx, "fake", "pi_fake_contract")
		if err != nil {
			t.Fatalf("get payment intent by payment intent reference: %v", err)
		}
		if got.ID != intent.ID {
			t.Fatalf("payment reference intent id = %s, want %s", got.ID, intent.ID)
		}

		updated, err := store.UpdatePaymentIntentStatus(ctx, intent.ID, domain.PaymentIntentAuthorized)
		if err != nil {
			t.Fatalf("update payment intent status: %v", err)
		}
		if updated.Status != domain.PaymentIntentAuthorized {
			t.Fatalf("updated status = %s, want %s", updated.Status, domain.PaymentIntentAuthorized)
		}

		paymentEvent := domain.NewPaymentEvent(updated, "evt_fake_contract", "payment_intent.authorized", domain.PaymentIntentAuthorized)
		paymentEvent.ProviderIntentID = "pi_fake_contract"
		event, err := store.CreatePaymentEvent(ctx, paymentEvent)
		if err != nil {
			t.Fatalf("create payment event: %v", err)
		}
		if event.ID == "" {
			t.Fatal("payment event id should be assigned")
		}
		gotEvent, err := store.GetPaymentEventByProviderEventID(ctx, "fake", "evt_fake_contract")
		if err != nil {
			t.Fatalf("get payment event by provider event id: %v", err)
		}
		if gotEvent.ID != event.ID {
			t.Fatalf("payment event id = %s, want %s", gotEvent.ID, event.ID)
		}
		paymentEvent = domain.NewPaymentEvent(updated, "evt_fake_contract", "payment_intent.authorized", domain.PaymentIntentAuthorized)
		paymentEvent.ProviderIntentID = "pi_fake_contract"
		_, err = store.CreatePaymentEvent(ctx, paymentEvent)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate payment event error = %v, want ErrConflict", err)
		}

		checkoutLink := domain.NewCheckoutLink(
			user.ID,
			intent.ID,
			intent.Provider,
			intent.ProviderCheckoutSessionID,
			"hash_contract",
			"nonce_contract",
			time.Now().UTC().Add(time.Hour),
		)
		checkoutLink, err = store.CreateCheckoutLink(ctx, checkoutLink)
		if err != nil {
			t.Fatalf("create checkout link: %v", err)
		}
		if checkoutLink.ID == "" {
			t.Fatal("checkout link id should be assigned")
		}
		gotLink, err := store.GetCheckoutLink(ctx, checkoutLink.ID)
		if err != nil {
			t.Fatalf("get checkout link: %v", err)
		}
		if gotLink.TokenHash != "hash_contract" {
			t.Fatalf("checkout token hash = %q", gotLink.TokenHash)
		}
		gotLink, err = store.GetCheckoutLinkByTokenHash(ctx, "hash_contract")
		if err != nil {
			t.Fatalf("get checkout link by token hash: %v", err)
		}
		if gotLink.ID != checkoutLink.ID {
			t.Fatalf("token lookup checkout id = %s, want %s", gotLink.ID, checkoutLink.ID)
		}
		gotLink, err = store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
		if err != nil {
			t.Fatalf("get checkout link by payment intent: %v", err)
		}
		if gotLink.ID != checkoutLink.ID {
			t.Fatalf("payment lookup checkout id = %s, want %s", gotLink.ID, checkoutLink.ID)
		}
		visited, err := store.MarkCheckoutLinkVisited(ctx, checkoutLink.ID)
		if err != nil {
			t.Fatalf("mark checkout link visited: %v", err)
		}
		if visited.VisitCount != 1 || visited.FirstVisitedAt.IsZero() || visited.LastVisitedAt.IsZero() {
			t.Fatalf("visited checkout link = %#v", visited)
		}
		expired, err := store.UpdateCheckoutLinkStatus(ctx, checkoutLink.ID, domain.CheckoutLinkExpired)
		if err != nil {
			t.Fatalf("update checkout link status: %v", err)
		}
		if expired.Status != domain.CheckoutLinkExpired {
			t.Fatalf("checkout link status = %s, want %s", expired.Status, domain.CheckoutLinkExpired)
		}
		duplicateLink := domain.NewCheckoutLink(
			user.ID,
			intent.ID,
			intent.Provider,
			intent.ProviderCheckoutSessionID,
			"hash_contract_retry",
			"nonce_contract_retry",
			time.Now().UTC().Add(time.Hour),
		)
		_, err = store.CreateCheckoutLink(ctx, duplicateLink)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate checkout link error = %v, want ErrConflict", err)
		}

		reserved := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "reserved-"+artifact.ContentHash)
		reserved.Provider = "fake"
		reserved.ProviderIntentID = "pending_checkout_contract"
		reserved.Status = domain.PaymentIntentRequiresAction
		reserved.Currency = "USD"
		reserved.AmountCents = 299
		reserved.ArtifactHash = artifact.ContentHash
		reserved.PageCount = artifact.CustomerPageCount()
		reserved, err = store.CreatePaymentIntent(ctx, reserved)
		if err != nil {
			t.Fatalf("create reserved payment intent: %v", err)
		}
		reservedLink := domain.NewCheckoutLink(
			user.ID,
			reserved.ID,
			reserved.Provider,
			reserved.ProviderIntentID,
			"hash_reserved_contract",
			"nonce_reserved_contract",
			time.Now().UTC().Add(time.Hour),
		)
		reservedLink, err = store.CreateCheckoutLink(ctx, reservedLink)
		if err != nil {
			t.Fatalf("create reserved checkout link: %v", err)
		}
		reserved, err = store.UpdatePaymentIntentCheckout(ctx, reserved.ID, "cs_fake_reserved", "cs_fake_reserved", "pi_fake_reserved", "https://checkout.example.test/reserved", domain.PaymentIntentRequiresAction, "USD", 299)
		if err != nil {
			t.Fatalf("update reserved payment checkout: %v", err)
		}
		if reserved.ProviderIntentID != "cs_fake_reserved" || reserved.CheckoutURL != "https://checkout.example.test/reserved" {
			t.Fatalf("reserved payment checkout = %#v", reserved)
		}
		got, err = store.GetPaymentIntentByProviderReference(ctx, "fake", "pi_fake_reserved")
		if err != nil {
			t.Fatalf("get reserved payment by provider reference: %v", err)
		}
		if got.ID != reserved.ID {
			t.Fatalf("reserved provider lookup id = %s, want %s", got.ID, reserved.ID)
		}
		reservedExpiresAt := time.Now().UTC().Add(30 * time.Minute)
		reservedLink, err = store.UpdateCheckoutLinkProviderSession(ctx, reservedLink.ID, "cs_fake_reserved", reservedExpiresAt)
		if err != nil {
			t.Fatalf("update reserved checkout link provider session: %v", err)
		}
		if reservedLink.ProviderCheckoutSessionID != "cs_fake_reserved" || !reservedLink.ExpiresAt.Equal(reservedExpiresAt) {
			t.Fatalf("reserved checkout link = %#v", reservedLink)
		}

		duplicate := intent
		duplicate.ID = ""
		duplicate.ProviderIntentID = "pi_fake_contract_retry"
		duplicate.ProviderCheckoutSessionID = "cs_fake_contract_retry"
		duplicate.ProviderPaymentIntentID = ""
		_, err = store.CreatePaymentIntent(ctx, duplicate)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate idempotency error = %v, want ErrConflict", err)
		}
	})

	t.Run("mail order and payment attempt lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from order attempts")
		letter.UserID = user.ID
		recipientValidation := createStoreTestAddressValidation(t, ctx, store, user.ID, domain.AddressValidationPurposeRecipient, letter.ToName, letter.ToAddress)
		returnAddress := domain.NewAddress("1 Return Way\nArlington, VA 22201")
		returnValidation := createStoreTestAddressValidation(t, ctx, store, user.ID, domain.AddressValidationPurposeReturn, "Ada", returnAddress)
		letter.RecipientAddressValidationID = recipientValidation.ID
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}

		pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
		artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
			letter,
			pdf.Format,
			pdf.ContentHash,
			pdf.PageCount,
			pdf.WrittenPageCount,
			pdf.Content,
			render.PreviewLines(pdf, 6),
		))
		if err != nil {
			t.Fatalf("create artifact: %v", err)
		}

		order := domain.NewMailOrder(user.ID, letter.ID, artifact.ID, "order-"+artifact.ContentHash)
		order.Currency = "USD"
		order.AmountCents = 299
		order.ArtifactHash = artifact.ContentHash
		order.PageCount = artifact.CustomerPageCount()
		order.ReceiptEmail = "ada@example.test"
		order.ReturnName = "Ada"
		order.ReturnAddress = returnAddress
		order.RecipientAddressValidationID = recipientValidation.ID
		order.ReturnAddressValidationID = returnValidation.ID

		order, err = store.CreateMailOrder(ctx, order)
		if err != nil {
			t.Fatalf("create mail order: %v", err)
		}
		if order.ID == "" || order.CreatedAt.IsZero() || order.UpdatedAt.IsZero() {
			t.Fatalf("mail order should have id and timestamps: %#v", order)
		}
		if order.Status != domain.MailOrderPaymentRequired {
			t.Fatalf("mail order status = %s, want payment_required", order.Status)
		}

		gotOrder, err := store.GetMailOrder(ctx, order.ID)
		if err != nil {
			t.Fatalf("get mail order: %v", err)
		}
		if gotOrder.ReceiptEmail != "ada@example.test" || gotOrder.ReturnAddress.String() != "1 Return Way\nArlington, VA 22201" {
			t.Fatalf("mail order snapshots = receipt %q return %q", gotOrder.ReceiptEmail, gotOrder.ReturnAddress.String())
		}
		if gotOrder.RecipientAddressValidationID != recipientValidation.ID {
			t.Fatalf("mail order recipient validation id = %s, want %s", gotOrder.RecipientAddressValidationID, recipientValidation.ID)
		}
		if gotOrder.ReturnAddressValidationID != returnValidation.ID {
			t.Fatalf("mail order return validation id = %s, want %s", gotOrder.ReturnAddressValidationID, returnValidation.ID)
		}
		gotOrder, err = store.UpdateMailOrderReturnAddressValidation(ctx, order.ID, returnValidation.ID)
		if err != nil {
			t.Fatalf("update mail order return validation: %v", err)
		}
		if gotOrder.ReturnAddressValidationID != returnValidation.ID {
			t.Fatalf("updated mail order return validation id = %s, want %s", gotOrder.ReturnAddressValidationID, returnValidation.ID)
		}
		gotOrder, err = store.UpdateMailOrderReturnAddressSnapshot(ctx, order.ID, "Ada Updated", domain.NewAddress("2 Return Way\nArlington, VA 22201"), returnValidation.ID)
		if err != nil {
			t.Fatalf("update mail order return snapshot: %v", err)
		}
		if gotOrder.ReturnName != "Ada Updated" || gotOrder.ReturnAddress.String() != "2 Return Way\nArlington, VA 22201" || gotOrder.ReturnAddressValidationID != returnValidation.ID {
			t.Fatalf("updated mail order return snapshot = %#v", gotOrder)
		}
		gotOrder, err = store.GetMailOrderByIdempotencyKey(ctx, user.ID, order.IdempotencyKey)
		if err != nil {
			t.Fatalf("get mail order by idempotency key: %v", err)
		}
		if gotOrder.ID != order.ID {
			t.Fatalf("order idempotency lookup id = %s, want %s", gotOrder.ID, order.ID)
		}
		gotOrder, err = store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID)
		if err != nil {
			t.Fatalf("get mail order by artifact: %v", err)
		}
		if gotOrder.ID != order.ID {
			t.Fatalf("order artifact lookup id = %s, want %s", gotOrder.ID, order.ID)
		}
		orders, err := store.ListMailOrders(ctx, user.ID)
		if err != nil {
			t.Fatalf("list mail orders: %v", err)
		}
		if len(orders) != 1 || orders[0].ID != order.ID {
			t.Fatalf("listed orders = %#v, want %s", orders, order.ID)
		}

		duplicateOrder := order
		duplicateOrder.ID = ""
		_, err = store.CreateMailOrder(ctx, duplicateOrder)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate order error = %v, want ErrConflict", err)
		}

		first := domain.NewPaymentAttempt(user.ID, order.ID, 1, "attempt-one-"+artifact.ContentHash)
		first.Provider = "stripe"
		first.ProviderIntentID = "pending_attempt_one"
		first.Currency = order.Currency
		first.AmountCents = order.AmountCents
		first.ProviderStatus = "open"

		first, err = store.CreatePaymentAttempt(ctx, first)
		if err != nil {
			t.Fatalf("create first payment attempt: %v", err)
		}
		if first.ID == "" || first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() {
			t.Fatalf("payment attempt should have id and timestamps: %#v", first)
		}
		gotAttempt, err := store.GetPaymentAttempt(ctx, first.ID)
		if err != nil {
			t.Fatalf("get payment attempt: %v", err)
		}
		if gotAttempt.ProviderIntentID != "pending_attempt_one" {
			t.Fatalf("provider intent id = %q", gotAttempt.ProviderIntentID)
		}
		gotAttempt, err = store.GetPaymentAttemptByIdempotencyKey(ctx, user.ID, first.IdempotencyKey)
		if err != nil {
			t.Fatalf("get attempt by idempotency key: %v", err)
		}
		if gotAttempt.ID != first.ID {
			t.Fatalf("attempt idempotency lookup id = %s, want %s", gotAttempt.ID, first.ID)
		}
		gotAttempt, err = store.GetPaymentAttemptByProviderReference(ctx, "stripe", "pending_attempt_one")
		if err != nil {
			t.Fatalf("get attempt by provider intent: %v", err)
		}
		if gotAttempt.ID != first.ID {
			t.Fatalf("provider lookup id = %s, want %s", gotAttempt.ID, first.ID)
		}

		expiresAt := time.Now().UTC().Add(time.Hour)
		first, err = store.UpdatePaymentAttemptProviderReferences(ctx, first.ID, "cs_attempt_one", "cs_attempt_one", "pi_attempt_one", "https://checkout.example.test/attempt-one", expiresAt)
		if err != nil {
			t.Fatalf("update attempt provider refs: %v", err)
		}
		if first.ProviderIntentID != "cs_attempt_one" || first.ProviderCheckoutSessionID != "cs_attempt_one" || first.ProviderPaymentIntentID != "pi_attempt_one" || first.CheckoutURL == "" || !first.ExpiresAt.Equal(expiresAt) {
			t.Fatalf("updated attempt refs = %#v", first)
		}
		for _, reference := range []string{"cs_attempt_one", "pi_attempt_one"} {
			gotAttempt, err = store.GetPaymentAttemptByProviderReference(ctx, "stripe", reference)
			if err != nil {
				t.Fatalf("get attempt by provider reference %q: %v", reference, err)
			}
			if gotAttempt.ID != first.ID {
				t.Fatalf("provider reference %q id = %s, want %s", reference, gotAttempt.ID, first.ID)
			}
		}

		order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, domain.MailOrderPaymentProcessing, first.ID, "")
		if err != nil {
			t.Fatalf("update order current attempt: %v", err)
		}
		if order.CurrentAttemptID != first.ID || order.Status != domain.MailOrderPaymentProcessing {
			t.Fatalf("order current attempt/status = %s/%s, want %s/processing", order.CurrentAttemptID, order.Status, first.ID)
		}

		duplicateActive := domain.NewPaymentAttempt(user.ID, order.ID, 2, "attempt-active-duplicate")
		duplicateActive.Provider = "stripe"
		duplicateActive.ProviderIntentID = "pending_attempt_active_duplicate"
		duplicateActive.Currency = order.Currency
		duplicateActive.AmountCents = order.AmountCents
		_, err = store.CreatePaymentAttempt(ctx, duplicateActive)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate active attempt error = %v, want ErrConflict", err)
		}

		first, err = store.UpdatePaymentAttemptStatus(ctx, first.ID, domain.PaymentAttemptCanceled, "", "user_cancelled", "customer canceled checkout")
		if err != nil {
			t.Fatalf("cancel first attempt: %v", err)
		}
		if first.Status != domain.PaymentAttemptCanceled || first.CancelledAt.IsZero() || first.FailureCode != "user_cancelled" {
			t.Fatalf("canceled attempt = %#v", first)
		}

		second := domain.NewPaymentAttempt(user.ID, order.ID, 2, "attempt-two-"+artifact.ContentHash)
		second.RetryOfAttemptID = first.ID
		second.Provider = "stripe"
		second.ProviderIntentID = "pending_attempt_two"
		second.Currency = order.Currency
		second.AmountCents = order.AmountCents
		second, err = store.CreatePaymentAttempt(ctx, second)
		if err != nil {
			t.Fatalf("create second payment attempt: %v", err)
		}
		first, err = store.UpdatePaymentAttemptStatus(ctx, first.ID, domain.PaymentAttemptSuperseded, second.ID, "", "")
		if err != nil {
			t.Fatalf("supersede first attempt: %v", err)
		}
		if first.Status != domain.PaymentAttemptSuperseded || first.SupersededByAttemptID != second.ID || first.SupersededAt.IsZero() {
			t.Fatalf("superseded attempt = %#v", first)
		}
		attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
		if err != nil {
			t.Fatalf("list attempts by order: %v", err)
		}
		if len(attempts) != 2 || attempts[0].ID != first.ID || attempts[1].ID != second.ID {
			t.Fatalf("listed attempts = %#v, want [%s %s]", attempts, first.ID, second.ID)
		}

		second, err = store.UpdatePaymentAttemptStatus(ctx, second.ID, domain.PaymentAttemptPaid, "", "", "")
		if err != nil {
			t.Fatalf("mark second attempt paid: %v", err)
		}
		if second.Status != domain.PaymentAttemptPaid || second.PaidAt.IsZero() {
			t.Fatalf("paid attempt = %#v", second)
		}
		order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, domain.MailOrderPaid, second.ID, second.ID)
		if err != nil {
			t.Fatalf("mark order paid: %v", err)
		}
		if order.Status != domain.MailOrderPaid || order.CurrentAttemptID != second.ID || order.PaidAttemptID != second.ID || order.PaidAt.IsZero() {
			t.Fatalf("paid order = %#v", order)
		}

		third := domain.NewPaymentAttempt(user.ID, order.ID, 3, "attempt-three-"+artifact.ContentHash)
		third.Provider = "stripe"
		third.ProviderIntentID = "pending_attempt_three"
		third.Currency = order.Currency
		third.AmountCents = order.AmountCents
		third.Status = domain.PaymentAttemptFailed
		third, err = store.CreatePaymentAttempt(ctx, third)
		if err != nil {
			t.Fatalf("create failed third attempt: %v", err)
		}
		_, err = store.UpdatePaymentAttemptStatus(ctx, third.ID, domain.PaymentAttemptPaid, "", "", "")
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("second paid attempt error = %v, want ErrConflict", err)
		}
	})

	t.Run("fulfillment submission lifecycle", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		user, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from fulfillment")
		letter.UserID = user.ID
		letter.State = domain.StatePaymentAuthorized
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}

		pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
		artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
			letter,
			pdf.Format,
			pdf.ContentHash,
			pdf.PageCount,
			pdf.WrittenPageCount,
			pdf.Content,
			render.PreviewLines(pdf, 6),
		))
		if err != nil {
			t.Fatalf("create artifact: %v", err)
		}

		intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-fulfillment")
		intent.Provider = "fake"
		intent.ProviderIntentID = "pi_fake_fulfillment"
		intent.ProviderPaymentIntentID = "pi_fake_fulfillment"
		intent.Status = domain.PaymentIntentAuthorized
		intent.Currency = "USD"
		intent.AmountCents = 299
		intent.ArtifactHash = artifact.ContentHash
		intent.PageCount = artifact.CustomerPageCount()
		intent, err = store.CreatePaymentIntent(ctx, intent)
		if err != nil {
			t.Fatalf("create payment intent: %v", err)
		}

		submission := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-"+artifact.ContentHash)
		submission.Provider = "fake"
		submission, err = store.CreateFulfillmentSubmission(ctx, submission)
		if err != nil {
			t.Fatalf("create fulfillment submission: %v", err)
		}
		if submission.ID == "" {
			t.Fatal("fulfillment submission id should be assigned")
		}
		if submission.Status != domain.FulfillmentStatusPending {
			t.Fatalf("status = %s, want pending", submission.Status)
		}

		got, err := store.GetFulfillmentSubmission(ctx, submission.ID)
		if err != nil {
			t.Fatalf("get fulfillment submission: %v", err)
		}
		if got.ID != submission.ID {
			t.Fatalf("submission id = %s, want %s", got.ID, submission.ID)
		}
		got, err = store.GetFulfillmentSubmissionByIdempotencyKey(ctx, user.ID, submission.IdempotencyKey)
		if err != nil {
			t.Fatalf("get fulfillment by idempotency key: %v", err)
		}
		if got.ID != submission.ID {
			t.Fatalf("idempotency lookup id = %s, want %s", got.ID, submission.ID)
		}
		got, err = store.GetFulfillmentSubmissionByLetter(ctx, letter.ID)
		if err != nil {
			t.Fatalf("get fulfillment by letter: %v", err)
		}
		if got.ID != submission.ID {
			t.Fatalf("letter lookup id = %s, want %s", got.ID, submission.ID)
		}
		listed, err := store.ListFulfillmentSubmissionsByStatus(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, 10)
		if err != nil {
			t.Fatalf("list fulfillment submissions: %v", err)
		}
		if len(listed) != 1 || listed[0].ID != submission.ID {
			t.Fatalf("listed submissions = %#v, want %s", listed, submission.ID)
		}

		claimed, err := store.ClaimFulfillmentSubmissions(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "worker-one", time.Minute, 10)
		if err != nil {
			t.Fatalf("claim fulfillment submissions: %v", err)
		}
		if len(claimed) != 1 || claimed[0].ID != submission.ID {
			t.Fatalf("claimed submissions = %#v, want %s", claimed, submission.ID)
		}
		if claimed[0].LeaseOwner != "worker-one" || claimed[0].LeaseExpiresAt == nil {
			t.Fatalf("claim lease = owner %q expires %v", claimed[0].LeaseOwner, claimed[0].LeaseExpiresAt)
		}
		claimedAgain, err := store.ClaimFulfillmentSubmissions(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "worker-two", time.Minute, 10)
		if err != nil {
			t.Fatalf("claim fulfillment submissions again: %v", err)
		}
		if len(claimedAgain) != 0 {
			t.Fatalf("claimed leased submissions = %#v, want none", claimedAgain)
		}
		attempted, err := store.MarkFulfillmentSubmissionAttempted(ctx, submission.ID, "worker-one")
		if err != nil {
			t.Fatalf("mark fulfillment submission attempted: %v", err)
		}
		if attempted.AttemptCount != 1 || attempted.LastAttemptAt == nil || attempted.LeaseOwner != "worker-one" {
			t.Fatalf("attempted submission = %#v", attempted)
		}
		nextAttempt := time.Now().UTC().Add(time.Hour)
		scheduled, err := store.ScheduleFulfillmentSubmissionRetry(ctx, submission.ID, "worker-one", nextAttempt, "configuration_invalid", "return address missing")
		if err != nil {
			t.Fatalf("schedule fulfillment retry: %v", err)
		}
		if scheduled.AttemptCount != 1 || scheduled.NextAttemptAt == nil || scheduled.LeaseOwner != "" || scheduled.LeaseExpiresAt != nil {
			t.Fatalf("scheduled retry = %#v", scheduled)
		}
		notDue, err := store.ClaimFulfillmentSubmissions(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "worker-three", time.Minute, 10)
		if err != nil {
			t.Fatalf("claim not-due fulfillment submissions: %v", err)
		}
		if len(notDue) != 0 {
			t.Fatalf("claimed not-due submissions = %#v, want none", notDue)
		}

		duplicateActive := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-retry")
		duplicateActive.Provider = "fake"
		_, err = store.CreateFulfillmentSubmission(ctx, duplicateActive)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate active submission error = %v, want ErrConflict", err)
		}

		updated, err := store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusSubmitted, "ltr_fake_contract", "", "")
		if err != nil {
			t.Fatalf("update fulfillment status: %v", err)
		}
		if updated.ProviderSubmissionID != "ltr_fake_contract" {
			t.Fatalf("provider submission id = %q", updated.ProviderSubmissionID)
		}
		if updated.SubmittedAt == nil {
			t.Fatal("submitted timestamp should be set")
		}
		got, err = store.GetFulfillmentSubmissionByProviderID(ctx, "fake", "ltr_fake_contract")
		if err != nil {
			t.Fatalf("get fulfillment by provider id: %v", err)
		}
		if got.ID != submission.ID {
			t.Fatalf("provider lookup id = %s, want %s", got.ID, submission.ID)
		}

		unknown, err := store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusSubmissionUnknown, "ltr_fake_contract", "submission_unknown", "provider outcome unknown")
		if err != nil {
			t.Fatalf("mark fulfillment unknown: %v", err)
		}
		if unknown.Status != domain.FulfillmentStatusSubmissionUnknown {
			t.Fatalf("unknown status = %s, want %s", unknown.Status, domain.FulfillmentStatusSubmissionUnknown)
		}
		duplicateUnknown := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-unknown-retry")
		duplicateUnknown.Provider = "fake"
		_, err = store.CreateFulfillmentSubmission(ctx, duplicateUnknown)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate unknown submission error = %v, want ErrConflict", err)
		}
		exhausted, err := store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusRetryExhausted, "ltr_fake_contract", "retry_exhausted", "retry attempts exhausted")
		if err != nil {
			t.Fatalf("mark fulfillment retry exhausted: %v", err)
		}
		if exhausted.Status != domain.FulfillmentStatusRetryExhausted {
			t.Fatalf("retry exhausted status = %s, want %s", exhausted.Status, domain.FulfillmentStatusRetryExhausted)
		}
		duplicateExhausted := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-exhausted-retry")
		duplicateExhausted.Provider = "fake"
		_, err = store.CreateFulfillmentSubmission(ctx, duplicateExhausted)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate retry exhausted submission error = %v, want ErrConflict", err)
		}
		updated, err = store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusSubmitted, "ltr_fake_contract", "", "")
		if err != nil {
			t.Fatalf("restore fulfillment submitted: %v", err)
		}

		event := domain.NewFulfillmentEvent(updated, "evt_fulfill_contract", "letter.created", domain.FulfillmentStatusSubmitted)
		event.Message = "letter created"
		createdEvent, err := store.CreateFulfillmentEvent(ctx, event)
		if err != nil {
			t.Fatalf("create fulfillment event: %v", err)
		}
		if createdEvent.ID == "" {
			t.Fatal("fulfillment event id should be assigned")
		}
		gotEvent, err := store.GetFulfillmentEventByProviderEventID(ctx, "fake", "evt_fulfill_contract")
		if err != nil {
			t.Fatalf("get fulfillment event: %v", err)
		}
		if gotEvent.ID != createdEvent.ID {
			t.Fatalf("event id = %s, want %s", gotEvent.ID, createdEvent.ID)
		}
		_, err = store.CreateFulfillmentEvent(ctx, event)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("duplicate fulfillment event error = %v, want ErrConflict", err)
		}

		failed, err := store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusFailed, "ltr_fake_contract", "provider_error", "provider rejected letter")
		if err != nil {
			t.Fatalf("mark fulfillment failed: %v", err)
		}
		if failed.FailureCode != "provider_error" {
			t.Fatalf("failure code = %q", failed.FailureCode)
		}
	})

	t.Run("fulfillment claim filters provider", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()
		fakeSubmission := createStoretestFulfillmentSubmission(t, store, "fake", "fake-provider")
		lobSubmission := createStoretestFulfillmentSubmission(t, store, "lob", "lob-provider")

		claimed, err := store.ClaimFulfillmentSubmissionsByProvider(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "lob", "lob-worker", time.Minute, 10)
		if err != nil {
			t.Fatalf("claim Lob fulfillment submissions: %v", err)
		}
		if len(claimed) != 1 || claimed[0].ID != lobSubmission.ID || claimed[0].Provider != "lob" {
			t.Fatalf("claimed submissions = %#v, want only %s", claimed, lobSubmission.ID)
		}
		fakeAfter, err := store.GetFulfillmentSubmission(ctx, fakeSubmission.ID)
		if err != nil {
			t.Fatalf("get fake submission: %v", err)
		}
		if fakeAfter.LeaseOwner != "" || fakeAfter.LeaseExpiresAt != nil || fakeAfter.AttemptCount != 0 {
			t.Fatalf("fake submission was leased by Lob provider claim = %#v", fakeAfter)
		}

		claimedAgain, err := store.ClaimFulfillmentSubmissionsByProvider(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "fake", "fake-worker", time.Minute, 10)
		if err != nil {
			t.Fatalf("claim fake fulfillment submissions: %v", err)
		}
		if len(claimedAgain) != 1 || claimedAgain[0].ID != fakeSubmission.ID || claimedAgain[0].Provider != "fake" {
			t.Fatalf("claimed fake submissions = %#v, want only %s", claimedAgain, fakeSubmission.ID)
		}
	})

	t.Run("cross-user draft overwrite rejected", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		userA, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user A: %v", err)
		}
		userB, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user B: %v", err)
		}

		draft, err := store.SaveDraft(ctx, domain.NewDraft(userA.ID, domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")))
		if err != nil {
			t.Fatalf("save draft: %v", err)
		}

		draft.UserID = userB.ID
		_, err = store.SaveDraft(ctx, draft)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("error = %v, want ErrConflict", err)
		}
	})

	t.Run("cross-user letter overwrite rejected", func(t *testing.T) {
		store := factory(t)
		ctx := context.Background()

		userA, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user A: %v", err)
		}
		userB, err := store.CreateUser(ctx)
		if err != nil {
			t.Fatalf("create user B: %v", err)
		}

		letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
		letter.UserID = userA.ID
		letter, err = store.SaveLetter(ctx, letter)
		if err != nil {
			t.Fatalf("save letter: %v", err)
		}

		letter.UserID = userB.ID
		_, err = store.SaveLetter(ctx, letter)
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("error = %v, want ErrConflict", err)
		}
	})
}

func createStoretestFulfillmentSubmission(t *testing.T, store storage.Store, provider string, suffix string) domain.FulfillmentSubmission {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from "+suffix)
	letter.UserID = user.ID
	letter.State = domain.StatePaymentAuthorized
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
		letter,
		pdf.Format,
		pdf.ContentHash,
		pdf.PageCount,
		pdf.WrittenPageCount,
		pdf.Content,
		render.PreviewLines(pdf, 6),
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-"+suffix)
	intent.Provider = "fake"
	intent.ProviderIntentID = "pi_" + suffix
	intent.ProviderPaymentIntentID = "pi_" + suffix
	intent.Status = domain.PaymentIntentAuthorized
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.CustomerPageCount()
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	submission := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfill-"+suffix)
	submission.Provider = provider
	submission, err = store.CreateFulfillmentSubmission(ctx, submission)
	if err != nil {
		t.Fatalf("create fulfillment submission: %v", err)
	}
	return submission
}

func createStoreTestAddressValidation(t *testing.T, ctx context.Context, store storage.Store, userID domain.UserID, purpose domain.AddressValidationPurpose, name string, address domain.Address) domain.AddressValidation {
	t.Helper()
	validation := domain.NewAddressValidation(userID, purpose, name, address)
	validation.NormalizedName = name
	validation.NormalizedAddress = address
	validation.Country = "US"
	validation.Status = domain.AddressValidationDeliverable
	validation.CorrectionRequired = domain.AddressCorrectionNone
	validation.Provider = "fake"
	validation.ProviderRawStatus = "deliverable"
	validation.Deliverability = "deliverable"
	validation.EvidenceVersion = "storetest"
	validation.ProviderEvidenceJSON = "{}"
	validation.EvidenceHash = "storetest-hash"
	validation.DecisionOutcome = domain.AddressValidationDecisionAutoContinue
	validation.CorrectionClass = domain.AddressValidationCorrectionClassSafeStandardization
	validation.DecisionReasonCodes = []string{"storetest"}
	created, err := store.CreateAddressValidation(ctx, validation)
	if err != nil {
		t.Fatalf("create address validation: %v", err)
	}
	created, err = store.ApproveAddressValidation(ctx, created.ID)
	if err != nil {
		t.Fatalf("approve address validation: %v", err)
	}
	approval := domain.AddressValidationApproval{
		ValidationID:          created.ID,
		UserID:                created.UserID,
		Purpose:               created.Purpose,
		DecisionOutcome:       domain.AddressValidationDecisionAutoContinue,
		CorrectionClass:       domain.AddressValidationCorrectionClassSafeStandardization,
		ApprovalKind:          domain.AddressValidationApprovalAutoStandardized,
		SelectedName:          created.NormalizedName,
		SelectedAddress:       created.NormalizedAddress,
		SelectedCountry:       created.Country,
		SelectedAddressSource: domain.AddressValidationSelectedAddressEntered,
		ReasonCodes:           []string{"storetest"},
		EvidenceVersion:       created.EvidenceVersion,
		EvidenceHash:          created.EvidenceHash,
	}
	approval.SelectedAddressFingerprint = domain.AddressValidationFingerprint(approval.UserID, approval.Purpose, approval.SelectedName, approval.SelectedAddress, approval.SelectedCountry)
	if _, err := store.CreateAddressValidationApproval(ctx, approval); err != nil {
		t.Fatalf("create address validation approval: %v", err)
	}
	return created
}

func addressValidationUsageBucketKey(bucket domain.AddressValidationUsageBucket) string {
	return bucket.Provider + "|" +
		string(bucket.Purpose) + "|" +
		string(bucket.Status) + "|" +
		bucket.Deliverability + "|" +
		string(bucket.CorrectionRequired) + "|" +
		bucket.ProviderRawStatus
}

func totalAddressValidationRequests(buckets []domain.AddressValidationUsageBucket) int {
	total := 0
	for _, bucket := range buckets {
		total += bucket.RequestCount
	}
	return total
}
