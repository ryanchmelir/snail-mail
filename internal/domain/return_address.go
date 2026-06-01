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

func (a ReturnAddress) Valid() bool {
	return a.UserID != "" &&
		strings.TrimSpace(a.Name) != "" &&
		!a.Address.Empty() &&
		strings.TrimSpace(a.Country) != "" &&
		a.addressValidationMetadataValid()
}

func (a ReturnAddress) ReturnAddressValidationFingerprint() string {
	return AddressValidationFingerprint(a.UserID, AddressValidationPurposeReturn, a.Name, a.Address, a.Country)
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
