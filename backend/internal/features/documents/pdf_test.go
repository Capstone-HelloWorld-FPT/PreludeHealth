package documents

import (
	"testing"
	"time"
)

func TestPDFDatesAreReadWithAndWithoutATimeZone(t *testing.T) {
	for value, want := range map[string]string{
		"D:20140819093000+07'00'": "2014-08-19T09:30:00+07:00",
		"D:20140819093000+07'00":  "2014-08-19T09:30:00+07:00",
		"D:20140819093000Z":       "2014-08-19T09:30:00Z",
		"D:20140819093000":        "2014-08-19T09:30:00Z",
		"D:20140819":              "2014-08-19T00:00:00Z",
	} {
		if got := parsePDFDate(value); got == nil || got.Format(time.RFC3339) != want {
			t.Errorf("%s gives %v, want %s", value, got, want)
		}
	}
	if got := parsePDFDate("19/08/2014"); got != nil {
		t.Errorf("got %v, want nothing", got)
	}
}
