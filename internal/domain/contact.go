package domain

import (
	"strings"
	"time"
)

type ContactID string

type Contact struct {
	ID                           ContactID
	UserID                       UserID
	Name                         string
	Address                      Address
	AddressValidationID          AddressValidationID
	AddressValidationCheckedAt   *time.Time
	AddressValidationFingerprint string
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
}

func NewContact(userID UserID, name string, address Address) Contact {
	return Contact{
		UserID:  userID,
		Name:    strings.TrimSpace(name),
		Address: address,
	}
}

func (c Contact) Valid() bool {
	return c.UserID != "" &&
		strings.TrimSpace(c.Name) != "" &&
		!c.Address.Empty() &&
		c.addressValidationMetadataValid()
}

func (c Contact) RecipientAddressValidationFingerprint() string {
	return AddressValidationFingerprint(c.UserID, AddressValidationPurposeRecipient, c.Name, c.Address, "US")
}

func (c Contact) HasReusableRecipientAddressValidation() bool {
	return c.AddressValidationID != "" &&
		c.AddressValidationCheckedAt != nil &&
		strings.TrimSpace(c.AddressValidationFingerprint) != "" &&
		strings.TrimSpace(c.AddressValidationFingerprint) == c.RecipientAddressValidationFingerprint()
}

func (c *Contact) ClearAddressValidation() {
	c.AddressValidationID = ""
	c.AddressValidationCheckedAt = nil
	c.AddressValidationFingerprint = ""
}

func (c *Contact) ApplyRecipientAddressValidation(id AddressValidationID, checkedAt time.Time) {
	if c == nil {
		return
	}
	if id == "" || checkedAt.IsZero() {
		c.ClearAddressValidation()
		return
	}
	checkedAt = checkedAt.UTC()
	c.AddressValidationID = id
	c.AddressValidationCheckedAt = &checkedAt
	c.AddressValidationFingerprint = c.RecipientAddressValidationFingerprint()
}

func (c Contact) addressValidationMetadataValid() bool {
	empty := c.AddressValidationID == "" &&
		c.AddressValidationCheckedAt == nil &&
		strings.TrimSpace(c.AddressValidationFingerprint) == ""
	if empty {
		return true
	}
	return c.HasReusableRecipientAddressValidation()
}
