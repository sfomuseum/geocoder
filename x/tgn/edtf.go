package tgn

import (
	"fmt"
	"math"
)

// TgnToEdtfYear converts a Getty TGN integer year (using -1 for 1 BCE, 1 for 1 CE) into an EDTF year string.
func TgnToEdtfYear(tgn_year int) (string, error) {

	if tgn_year > 0 {
		// Positive year: format directly to a minimum of 4 digits padded with zeros
		return fmt.Sprintf("%04d", tgn_year), nil
	} else if tgn_year < 0 {
		// Negative year: shift by 1 for astronomical year zero alignment.
		// 1 BCE (-1) maps to canonical EDTF/ISO 8601-1 "0000" (no leading minus).
		shifted := tgn_year + 1

		if shifted == 0 {
			return "0000", nil
		}

		// Take the absolute value for padding math
		abs_year := int(math.Abs(float64(shifted)))

		// Return with an explicit negative sign prefix
		return fmt.Sprintf("-%04d", abs_year), nil
	} else {
		// TGN data uses -1 for 1 BCE and 1 for 1 CE; a raw 0 is invalid data
		return "", fmt.Errorf("TGN data should not contain a raw 0 integer")
	}
}
