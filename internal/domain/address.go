package domain

import "strings"

// Address is the normalized, line-oriented postal address shape used by the
// domain until a provider-backed validator can return richer deliverability data.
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
