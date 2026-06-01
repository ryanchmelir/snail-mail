package domain

import (
	"regexp"
	"strings"
)

// Address is the normalized, line-oriented postal address shape used for
// rendered mailing lines, fingerprints, audit snapshots, and legacy records.
type Address struct {
	lines []string
}

func NewAddress(raw string) Address {
	return NewAddressLines(strings.Split(raw, "\n"))
}

func NewAddressLines(lines []string) Address {
	clean := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		clean = append(clean, line)
	}
	return Address{lines: clean}
}

func (a Address) Empty() bool {
	return len(a.lines) == 0
}

func (a Address) Lines() []string {
	lines := make([]string, len(a.lines))
	copy(lines, a.lines)
	return lines
}

func (a Address) String() string {
	return strings.Join(a.lines, "\n")
}

// StructuredAddress is the primary app/domain contract for US/Lob mailing
// addresses. Address remains the line-rendered compatibility shape used by
// artifacts, fingerprints, and older records.
type StructuredAddress struct {
	Street1    string
	Street2    string
	City       string
	State      string
	PostalCode string
	Country    string
}

func NewStructuredAddress(street1, street2, city, state, postalCode, country string) StructuredAddress {
	address := StructuredAddress{
		Street1:    street1,
		Street2:    street2,
		City:       city,
		State:      state,
		PostalCode: postalCode,
		Country:    country,
	}
	return address.Normalize()
}

func (a StructuredAddress) Normalize() StructuredAddress {
	a.Street1 = strings.TrimSpace(a.Street1)
	a.Street2 = strings.TrimSpace(a.Street2)
	a.City = strings.TrimSpace(a.City)
	a.State = strings.ToUpper(strings.TrimSpace(a.State))
	a.PostalCode = strings.TrimSpace(a.PostalCode)
	a.Country = strings.ToUpper(strings.TrimSpace(a.Country))
	if a.Country == "" {
		a.Country = "US"
	}
	return a
}

func (a StructuredAddress) Empty() bool {
	a = a.Normalize()
	return a.Street1 == "" &&
		a.Street2 == "" &&
		a.City == "" &&
		a.State == "" &&
		a.PostalCode == ""
}

func (a StructuredAddress) ValidUS() bool {
	a = a.Normalize()
	return a.Street1 != "" &&
		a.City != "" &&
		len(a.State) == 2 &&
		validUSPostalCode(a.PostalCode) &&
		a.Country == "US"
}

func (a StructuredAddress) MailingAddress() Address {
	return RenderStructuredUSMailingAddress(a)
}

func RenderStructuredUSMailingAddress(address StructuredAddress) Address {
	address = address.Normalize()
	if address.Empty() {
		return Address{}
	}
	lines := []string{address.Street1}
	if address.Street2 != "" {
		lines = append(lines, address.Street2)
	}
	city := strings.TrimRight(address.City, ",")
	lastLine := strings.TrimSpace(city)
	if lastLine != "" && address.State != "" {
		lastLine += ", " + address.State
	} else if address.State != "" {
		lastLine = address.State
	}
	if address.PostalCode != "" {
		if lastLine != "" {
			lastLine += " "
		}
		lastLine += address.PostalCode
	}
	if lastLine != "" {
		lines = append(lines, lastLine)
	}
	return NewAddressLines(lines)
}

// StructuredAddressFromLegacyLines is a compatibility helper for imported or
// pre-structured records. New app boundaries should pass StructuredAddress.
func StructuredAddressFromLegacyLines(address Address, country string) (StructuredAddress, bool) {
	lines := address.Lines()
	if len(lines) < 2 {
		return StructuredAddress{}, false
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	matches := legacyUSLastLinePattern.FindStringSubmatch(last)
	if len(matches) != 4 {
		return StructuredAddress{}, false
	}
	secondary := ""
	if len(lines) > 2 {
		secondary = strings.Join(lines[1:len(lines)-1], " ")
	}
	structured := NewStructuredAddress(lines[0], secondary, matches[1], matches[2], matches[3], country)
	if !structured.ValidUS() {
		return StructuredAddress{}, false
	}
	return structured, true
}

var legacyUSLastLinePattern = regexp.MustCompile(`^(.+?),?\s+([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`)

func validUSPostalCode(value string) bool {
	if len(value) != 5 && len(value) != 10 {
		return false
	}
	for i, ch := range value {
		if i == 5 {
			if ch != '-' {
				return false
			}
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
