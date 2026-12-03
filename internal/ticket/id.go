package ticket

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/njverse/Ticket.md/internal/config"
)

type ID struct {
	Prefix string
	Number uint64
}

func (id ID) String() string {
	return id.Prefix + "-" + strconv.FormatUint(id.Number, 10)
}

func ParseID(value, projectPrefix string) (ID, error) {
	prefix, digits, full := strings.Cut(value, "-")
	if full {
		normalized, err := config.NormalizePrefix(prefix)
		if err != nil || normalized != projectPrefix {
			return ID{}, fmt.Errorf("invalid ticket ID %q for project %s", value, projectPrefix)
		}
	} else {
		digits = value
	}
	number, err := ParseNumber(digits)
	if err != nil || number == 0 {
		return ID{}, fmt.Errorf("invalid ticket ID %q", value)
	}
	return ID{Prefix: projectPrefix, Number: number}, nil
}

func ParseNumber(digits string) (uint64, error) {
	if digits == "" || (len(digits) > 1 && digits[0] == '0') {
		return 0, errors.New("expected a decimal number without leading zeros")
	}
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return 0, errors.New("expected ASCII decimal digits")
		}
	}
	return strconv.ParseUint(digits, 10, 64)
}
