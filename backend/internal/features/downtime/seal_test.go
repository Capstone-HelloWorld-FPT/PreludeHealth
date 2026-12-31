package downtime

import (
	"strings"
	"testing"
)

func TestTheFileHoldsNothingReadable(t *testing.T) {
	page, err := sealed("Người bệnh A, 0901234567", "mat-khau-dai-10")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "0901234567") || strings.Contains(string(page), "{data}") {
		t.Fatal("the content is not sealed")
	}
}
