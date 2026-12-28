package outline

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Abbreviations in Bộ Y tế's guidelines that are written with a dot in the middle of a sentence.
var abbreviations = func() map[string]bool {
	words := map[string]bool{}
	for word := range strings.FieldsSeq(`gs pgs ts ths bs bscki bsckii ds đd ktv cn ks số qđ byt nđ tt tr vd vv tp stt
		mg ml mcg kg cm mm mmhg iu ui đv iv im sc po tid bid qd prn etc vs approx max min sp spp ii iii vi vii viii ix`) {
		words[word] = true
	}
	return words
}()

func isAbbreviation(word string) bool {
	word = strings.ToLower(word)
	return abbreviations[word] || (length(word) == 1 && unicode.IsLetter(lastRune(word)))
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }

func lastWord(text string) string {
	end := strings.LastIndexFunc(text, func(r rune) bool { return !isWordRune(r) })
	if end < 0 {
		return text
	}
	_, width := utf8.DecodeRuneInString(text[end:])
	return text[end+width:]
}

// splitSentences doesn't cut after abbreviations ("PGS. TS."), inside decimals and codes ("0.5", "J18.9"), or after a
// number that may open a list ("1. ").
func splitSentences(text string) []string {
	runes := []rune(text)
	var sentences []string
	add := func(from, to int) {
		if sentence := strings.TrimSpace(string(runes[from:to])); sentence != "" {
			sentences = append(sentences, sentence)
		}
	}
	start := 0
	for i := 0; i < len(runes); i++ {
		if !strings.ContainsRune(".?!…", runes[i]) {
			continue
		}
		end := i + 1
		for end < len(runes) && strings.ContainsRune(`"”)]`, runes[end]) {
			end++
		}
		next := end
		for next < len(runes) && unicode.IsSpace(runes[next]) {
			next++
		}
		if next == len(runes) {
			break
		}
		if next == end || !(unicode.IsUpper(runes[next]) || strings.ContainsRune(`0123456789(["“-`, runes[next])) {
			continue
		}
		if runes[i] == '.' {
			word := lastWord(string(runes[start:i]))
			if isAbbreviation(word) || (word != "" && strings.Trim(word, "0123456789") == "") {
				continue
			}
		}
		add(start, end)
		start, i = next, next-1
	}
	add(start, len(runes))
	return sentences
}

// splitAnywhere is for long text without punctuation, such as a page the extractor misread.
func splitAnywhere(text string, target, limit int) []string {
	var parts []string
	for length(text) > limit {
		runes := []rune(text)
		window, earliest := string(runes[:limit]), len(string(runes[:target/2]))
		cut := len(window)
		for _, delimiter := range []string{"; ", ", ", " "} {
			if at := strings.LastIndex(window, delimiter); at >= earliest {
				cut = at + len(delimiter)
				break
			}
		}
		if head := strings.TrimSpace(text[:cut]); head != "" {
			parts = append(parts, head)
		}
		text = strings.TrimSpace(text[cut:])
	}
	if text != "" {
		parts = append(parts, text)
	}
	return parts
}
