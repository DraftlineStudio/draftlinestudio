package speller

import (
	"embed"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed data/*.aff data/*.dic data/en-supplement.txt
var dataFS embed.FS

// Languages the bundled dictionaries cover.
var bundledLanguages = map[string]bool{
	"en_US": true, "en_GB": true, "en_CA": true, "en_AU": true,
}

// Dictionary is one language's fully expanded word set plus the length-
// bucketed index the suggestion search runs over. It is immutable once
// built; dropping the pointer frees all of it.
type Dictionary struct {
	valid   map[string]struct{}
	buckets map[int][]string
}

// tableEntry replicates typo-js's dictionaryTable value states: hasNull with
// no sets is its null (an affix-generated form, always valid); flag sets came
// from base entries and are checked against ONLYINCOMPOUND.
type tableEntry struct {
	hasNull bool
	sets    []string
}

func (e *tableEntry) valid(onlyCompound string) bool {
	if len(e.sets) == 0 {
		return e.hasNull
	}
	if onlyCompound == "" {
		return true
	}
	for _, set := range e.sets {
		if !strings.Contains(set, onlyCompound) {
			return true
		}
	}
	return false
}

// Keep the apostrophes in sync with the editor tokenizer (wordPattern in
// check.go): an entry the tokenizer can produce but this rejects is a word
// that is checked and then never offered a suggestion.
var suggestibleEntry = regexp.MustCompile(`^\p{Latin}[\p{Latin}'’‘ʼ＇-]*$`)

// Load expands the bundled dictionary for a language. An unknown language
// falls back to en_US, matching the settings loader's default.
func Load(language string) (*Dictionary, error) {
	if !bundledLanguages[language] {
		language = "en_US"
	}
	affData, err := dataFS.ReadFile("data/" + language + ".aff")
	if err != nil {
		return nil, fmt.Errorf("read affix file: %w", err)
	}
	dicData, err := dataFS.ReadFile("data/" + language + ".dic")
	if err != nil {
		return nil, fmt.Errorf("read dictionary file: %w", err)
	}
	aff, err := parseAffix(string(affData))
	if err != nil {
		return nil, err
	}
	return expand(aff, string(dicData)), nil
}

// LoadSupplement parses the bundled supplement: vocabulary the SCOWL
// dictionaries lack, as lower-case root keys.
func LoadSupplement() map[string]struct{} {
	data, err := dataFS.ReadFile("data/en-supplement.txt")
	if err != nil {
		return map[string]struct{}{}
	}
	words := map[string]struct{}{}
	for _, word := range ParseSupplement(string(data)) {
		words[word] = struct{}{}
	}
	return words
}

var dicTabComment = regexp.MustCompile(`^\t`)

func expand(aff *affixFile, dicData string) *Dictionary {
	lines := strings.Split(dicData, "\n")
	table := make(map[string]*tableEntry, len(lines)*4)

	addWord := func(word, flags string) {
		entry := table[word]
		if entry == nil {
			entry = &tableEntry{hasNull: true}
			table[word] = entry
		}
		if flags != "" {
			if entry.hasNull && len(entry.sets) == 0 {
				entry.hasNull = false
			}
			entry.sets = append(entry.sets, flags)
		}
	}

	// The first line is the entry count.
	for _, line := range lines[1:] {
		line = strings.TrimRight(line, "\r")
		if line == "" || dicTabComment.MatchString(line) {
			continue
		}
		// Keep only "word" or "word/flags"; morphological fields follow a space.
		if space := strings.IndexAny(line, " \t"); space >= 0 {
			line = line[:space]
		}
		word, flags, _ := strings.Cut(line, "/")
		if flags == "" {
			addWord(strings.TrimSpace(word), "")
			continue
		}
		addWord(word, flags)
		codes := strings.Split(flags, "")
		for j, code := range codes {
			rule := aff.rules[code]
			if rule == nil {
				continue
			}
			for _, newWord := range aff.applyRule(word, rule) {
				addWord(newWord, "")
				if !rule.combineable {
					continue
				}
				for _, combineCode := range codes[j+1:] {
					combineRule := aff.rules[combineCode]
					if combineRule != nil && combineRule.combineable && combineRule.isSuffix != rule.isSuffix {
						for _, otherWord := range aff.applyRule(newWord, combineRule) {
							addWord(otherWord, "")
						}
					}
				}
			}
		}
	}

	dict := &Dictionary{
		valid:   make(map[string]struct{}, len(table)),
		buckets: map[int][]string{},
	}
	seen := make(map[string]struct{}, len(table))
	for word, entry := range table {
		if entry.valid(aff.onlyCompound) {
			dict.valid[word] = struct{}{}
		}
		// The suggestion index mirrors the old worker: built from every table
		// key, lower-cased and deduplicated, bucketed by length.
		if !suggestibleEntry.MatchString(word) {
			continue
		}
		lower := strings.ToLower(word)
		length := utf8.RuneCountInString(lower)
		if length < 2 {
			continue
		}
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		dict.buckets[length] = append(dict.buckets[length], lower)
	}
	return dict
}

func (d *Dictionary) checkExact(word string) bool {
	_, ok := d.valid[word]
	return ok
}

// Check reports whether a word or one of typo-js's capitalization variants is
// in the dictionary: the exact form; for an all-caps word, its capitalized
// and lower-case forms; for a capitalized word, its uncapitalized form.
func (d *Dictionary) Check(word string) bool {
	trimmed := strings.TrimSpace(word)
	if trimmed == "" {
		return false
	}
	if d.checkExact(trimmed) {
		return true
	}
	first, size := utf8.DecodeRuneInString(trimmed)
	if first == utf8.RuneError {
		return false
	}
	if trimmed == strings.ToUpper(trimmed) {
		capitalized := string(first) + strings.ToLower(trimmed[size:])
		if d.checkExact(capitalized) || d.checkExact(strings.ToLower(trimmed)) {
			return true
		}
	}
	uncapitalized := strings.ToLower(string(first)) + trimmed[size:]
	return uncapitalized != trimmed && d.checkExact(uncapitalized)
}
