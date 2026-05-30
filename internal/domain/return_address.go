package domain

import (
	"strings"
	"time"
)

type ReturnAddressID string

type ReturnAddress struct {
	ID                  ReturnAddressID
	UserID              UserID
	Name                string
	Address             Address
	Country             string
	ReceiptEmail        string
	AddressValidationID AddressValidationID
	CreatedAt           time.Time
	UpdatedAt           time.Time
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
		strings.TrimSpace(a.Country) != ""
}
