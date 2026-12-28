package chat

import "testing"

func TestOnlyRepliesThatCiteTheirPassagesAreSupported(t *testing.T) {
	found := []string{"k2f9c", "k81b3"}
	for reply, want := range map[string]bool{
		"Kéo giãn 30 giây [k2f9c], ngày 2 lần [k2f9c, k81b3].": true,
		"Xem [Hình 1], kéo giãn 30 giây [k2f9c][k81b3].":       true,
		"Kéo giãn 30 giây.":                         false,
		"Kéo giãn 30 giây [k2f9c], ngày 2 lần [2].": false,
	} {
		if citesOnly(reply, found) != want {
			t.Errorf("%q: want %v", reply, want)
		}
	}
}
