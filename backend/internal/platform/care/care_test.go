package care

import (
	"testing"
	"time"
)

func TestAddMonthsStaysInTheMonthItReaches(t *testing.T) {
	for _, c := range []struct {
		from   string
		months int
		want   string
	}{{"2026-11-30", 3, "2027-02-28"}, {"2026-08-31", 3, "2026-11-30"}, {"2026-01-15", 6, "2026-07-15"}} {
		if got := AddMonths(ParseDay(c.from), c.months).Format(time.DateOnly); got != c.want {
			t.Errorf("%s and %d months is %s, want %s", c.from, c.months, got, c.want)
		}
	}
}
