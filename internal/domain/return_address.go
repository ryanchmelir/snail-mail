package domain

import (
	"strings"
	"time"
)

type ReturnAddressID string

type ReturnAddress struct {
	ID                           ReturnAddressID
	UserID                       UserID
	Name                         string
	Address                      Address
	StructuredAddress            StructuredAddress
	Country                      string
	ReceiptEmail                 string
	AddressValidationApprovalID  AddressValidationApprovalID
	AddressValidationID          AddressValidationID
	AddressValidationFingerprint string
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
}

func NewReturnAddress(userID UserID, name string, address Address, country string) ReturnAddress {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		country = "US"
	}
	return ReturnAddress{
		UserID:  userID,
		Name:    strings.TrimSpace(name),
		Address: address,
		Country: country,
	}
}

func NewStructuredReturnAddress(userID UserID, name string, address StructuredAddress) ReturnAddress {
	address = address.Normalize()
	return ReturnAddress{
		UserID:            userID,
		Name:              strings.TrimSpace(name),
		Address:           address.MailingAddress(),
		StructuredAddress: address,
		Country:           address.Country,
	}
}

func (a ReturnAddress) Valid() bool {
	address := a.Address
	if !a.StructuredAddress.Empty() && !a.StructuredAddress.ValidUS() {
		return false
	}
	if a.StructuredAddress.ValidUS() {
		address = a.StructuredAddress.MailingAddress()
	}
	return a.UserID != "" &&
		strings.TrimSpace(a.Name) != "" &&
		!address.Empty() &&
		strings.TrimSpace(a.Country) != "" &&
		a.addressValidationMetadataValid()
}

func (a ReturnAddress) ReturnAddressValidationFingerprint() string {
	return AddressValidationFingerprint(a.UserID, AddressValidationPurposeReturn, a.Name, a.MailingAddress(), a.Country)
}

func (a ReturnAddress) MailingAddress() Address {
	if a.StructuredAddress.ValidUS() {
		rendered := a.StructuredAddress.MailingAddress()
		if a.Address.Empty() || a.Address.String() == rendered.String() {
			return rendered
		}
	}
	return a.Address
}

func (a ReturnAddress) HasReusableReturnAddressValidation() bool {
	return a.AddressValidationApprovalID != "" &&
		a.AddressValidationID != "" &&
		strings.TrimSpace(a.AddressValidationFingerprint) != "" &&
		strings.TrimSpace(a.AddressValidationFingerprint) == a.ReturnAddressValidationFingerprint()
}

func (a *ReturnAddress) ClearAddressValidation() {
	a.AddressValidationApprovalID = ""
	a.AddressValidationID = ""
	a.AddressValidationFingerprint = ""
}

func (a *ReturnAddress) ApplyReturnAddressValidationApproval(approvalID AddressValidationApprovalID, validationID AddressValidationID) {
	if a == nil {
		return
	}
	if approvalID == "" || validationID == "" {
		a.ClearAddressValidation()
		return
	}
	a.AddressValidationApprovalID = approvalID
	a.AddressValidationID = validationID
	a.AddressValidationFingerprint = a.ReturnAddressValidationFingerprint()
}

func (a ReturnAddress) addressValidationMetadataValid() bool {
	empty := a.AddressValidationApprovalID == "" &&
		a.AddressValidationID == "" &&
		strings.TrimSpace(a.AddressValidationFingerprint) == ""
	if empty {
		return true
	}
	if a.AddressValidationID == "" {
		return false
	}
	if a.AddressValidationApprovalID == "" {
		return true
	}
	return a.HasReusableReturnAddressValidation()
}
