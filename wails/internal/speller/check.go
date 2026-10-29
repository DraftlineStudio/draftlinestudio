package speller

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Keep in sync with the tokenizer the lint engine runs over block text and
// with suggestibleEntry in dict.go.
var (
	// WordPattern tokenizes prose the way the editor's spell underlines
	// expect: Latin script (not bare ASCII) so accented words — café, naïve,
	// fiancée — are checked whole instead of split at the diacritic.
	WordPattern        = regexp.MustCompile(`\p{Latin}+(?:['’‘ʼ＇]\p{Latin}+)*`)
	typedApostrophes   = regexp.MustCompile(`[’‘ʼ＇]`)
	wordEdges          = regexp.MustCompile(`^[^\p{Latin}0-9]+|[^\p{Latin}0-9]+$`)
	trailingPossessive = regexp.MustCompile(`(?i)'s$`)
	ordinalNumber      = regexp.MustCompile(`(?i)^\d+(?:st|nd|rd|th)$`)
)

// NormalizeWord canonicalizes typographic apostrophes before any lookup.
func NormalizeWord(word string) string {
	return typedApostrophes.ReplaceAllString(word, "'")
}

func CleanWord(word string) string {
	return wordEdges.ReplaceAllString(NormalizeWord(word), "")
}

// DictionaryRoot is the form personal-dictionary entries are stored under:
// cleaned, with a trailing possessive removed.
func DictionaryRoot(word string) string {
	return trailingPossessive.ReplaceAllString(CleanWord(word), "")
}

// ParseSupplement reads the bundled supplement: one word per line, `#`
// comments, lower-case keys.
func ParseSupplement(text string) []string {
	seen := map[string]struct{}{}
	var words []string
	for _, line := range strings.Split(text, "\n") {
		entry := strings.TrimSpace(line)
		if entry == "" || strings.HasPrefix(entry, "#") {
			continue
		}
		root := strings.ToLower(DictionaryRoot(entry))
		if root == "" {
			continue
		}
		if _, dup := seen[root]; !dup {
			seen[root] = struct{}{}
			words = append(words, root)
		}
	}
	return words
}

// NormalizeWordList reduces words to their unique dictionary roots, keeping
// the typed casing, sorted. It serves both the personal dictionary and the
// transient project names, whose multi-word entries are tokenized first.
func NormalizeWordList(words []string, tokenize bool) []string {
	normalized := map[string]string{}
	for _, word := range words {
		tokens := []string{strings.TrimSpace(word)}
		if tokenize {
			tokens = WordPattern.FindAllString(word, -1)
		}
		for _, token := range tokens {
			if root := DictionaryRoot(token); root != "" {
				normalized[strings.ToLower(root)] = root
			}
		}
	}
	roots := make([]string, 0, len(normalized))
	for _, root := range normalized {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	return roots
}

// WordConfig carries the writer's word lists into checks and suggestions,
// all keyed lower-case: the personal dictionary, the project's confirmed
// character names, and the bundled supplement.
type WordConfig struct {
	Custom  map[string]struct{}
	Ignored map[string]struct{}
	Bundled map[string]struct{}
}

func (c *WordConfig) has(key string) bool {
	if _, ok := c.Custom[key]; ok {
		return true
	}
	if _, ok := c.Ignored[key]; ok {
		return true
	}
	return false
}

func (c *WordConfig) nameStem(key string) bool {
	if _, ok := c.Ignored[key]; ok {
		return true
	}
	_, ok := c.Custom[key]
	return ok
}

// CheckWord decides whether a word is correctly spelled, with the same
// semantics the frontend checker had: custom and project words pass in any
// case, ordinals pass, and a known name wearing a bare trailing s (Maras for
// Mara's) is flagged as a possessive missing its apostrophe.
func (d *Dictionary) CheckWord(word string, cfg *WordConfig) bool {
	cleaned := CleanWord(word)
	if cleaned == "" || utf8.RuneCountInString(cleaned) < 2 {
		return true
	}
	if ordinalNumber.MatchString(cleaned) {
		return true
	}
	key := strings.ToLower(cleaned)
	root := DictionaryRoot(cleaned)
	rootKey := strings.ToLower(root)
	if cfg.has(key) || cfg.has(rootKey) {
		return true
	}
	if _, ok := cfg.Bundled[key]; ok {
		return true
	}
	if _, ok := cfg.Bundled[rootKey]; ok {
		return true
	}
	// A known name with a bare trailing s is near-always a possessive missing
	// its apostrophe. The dictionary cannot say so — Maras is a legitimate
	// surname — so the book's own names decide. A word the dictionary accepts
	// in lower case (roses, for a character named Rose) stays a word; a name
	// used as-is was accepted above.
	if strings.HasSuffix(key, "s") && utf8.RuneCountInString(key) > 3 {
		if cfg.nameStem(key[:len(key)-1]) && !d.Check(key) {
			return false
		}
	}
	return d.Check(cleaned) || (root != cleaned && d.Check(root))
}

// CaseCorrection is the casing the dictionary does accept for a word it
// rejects as typed: tuesday → Tuesday. Checks are case-sensitive and the
// suggestion index is all lower-case, so without this the one right answer
// for a miscapitalized word is the one suggestion that can never be made.
func (d *Dictionary) CaseCorrection(word string) string {
	cleaned := CleanWord(word)
	if utf8.RuneCountInString(cleaned) < 2 || d.Check(cleaned) {
		return ""
	}
	first, size := utf8.DecodeRuneInString(cleaned)
	capitalized := strings.ToUpper(string(first)) + strings.ToLower(cleaned[size:])
	for _, candidate := range []string{capitalized, strings.ToLower(cleaned)} {
		if candidate != cleaned && d.Check(candidate) {
			return candidate
		}
	}
	return ""
}
