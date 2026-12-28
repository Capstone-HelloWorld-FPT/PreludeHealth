package guidelines

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var glyphs = strings.NewReplacer("ƣ", "ư", "Ƣ", "Ư")

// NormalizeText gives every letter one spelling, as the database requires: macOS and some PDFs store accents apart from
// their letters, and legacy Vietnamese fonts give "ƣ" (Latin oi, which Vietnamese never uses) for "ư".
func NormalizeText(text string) string {
	return norm.NFC.String(glyphs.Replace(strings.TrimSpace(text)))
}

// NormalizeNumber turns "Số: 3109 /qđ-byt" into "3109/QĐ-BYT", so that one decree typed two ways is found to be the
// same. It returns false for anything but a Bộ Y tế decree's number.
func NormalizeNumber(number string) (string, bool) {
	number = strings.ToUpper(norm.NFC.String(strings.Join(strings.Fields(number), "")))
	number = strings.TrimPrefix(strings.TrimPrefix(number, "SỐ"), ":")
	digits, symbol, _ := strings.Cut(number, "/")
	switch symbol {
	// PDFs and keyboards often give Ð (U+00D0, Icelandic eth) or a bare D for Đ (U+0110).
	case "QĐ-BYT", "Q\u00d0-BYT", "QD-BYT":
	default:
		return "", false
	}
	value, err := strconv.ParseUint(digits, 10, 32)
	if err != nil || value == 0 {
		return "", false
	}
	// Nghị định 30/2020/NĐ-CP writes numbers below 10 with a zero, which many sites drop.
	return fmt.Sprintf("%02d/QĐ-BYT", value), true
}
