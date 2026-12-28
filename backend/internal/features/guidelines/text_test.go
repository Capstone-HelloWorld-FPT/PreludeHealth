package guidelines

import "testing"

func TestOneDocumentNumberTypedDifferentlyNormalizesTheSame(t *testing.T) {
	for typed, want := range map[string]string{
		"3109/QĐ-BYT": "3109/QĐ-BYT", " 3109 / qđ - byt ": "3109/QĐ-BYT", "Số: 3109/QĐ-BYT": "3109/QĐ-BYT",
		"3109/Q\u00d0-BYT": "3109/QĐ-BYT", "3109/QD-BYT": "3109/QĐ-BYT", "5/QĐ-BYT": "05/QĐ-BYT",
	} {
		if got, ok := NormalizeNumber(typed); !ok || got != want {
			t.Errorf("%q: got %q", typed, got)
		}
	}
	for _, typed := range []string{"23/2024/TT-BYT", "hello", "0/QĐ-BYT", "-5/QĐ-BYT", ""} {
		if got, ok := NormalizeNumber(typed); ok {
			t.Errorf("%q: got %q", typed, got)
		}
	}
}

func TestQuestionsAreSearchedByPairsOfSyllables(t *testing.T) {
	for question, want := range map[string]string{
		"Chống chỉ định, chống chỉ?": "'chống' <-> 'chỉ' | 'chỉ' <-> 'định' | 'định' <-> 'chống'",
		"Bobath":                     "'bobath'",
		"?!":                         "",
	} {
		if got := syllablePairs(question); got != want {
			t.Errorf("%q: got %q", question, got)
		}
	}
}

func TestTextHasOneSpelling(t *testing.T) {
	if got := NormalizeText(" Ngƣời be\u0323\u0302nh "); got != "Người bệnh" {
		t.Errorf("got %q", got)
	}
}
