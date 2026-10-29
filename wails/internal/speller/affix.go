package speller

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type affixEntry struct {
	add          string
	continuation []string
	match        *regexp.Regexp // nil matches every word
	stripSuffix  *regexp.Regexp // SFX strip, anchored at the end; nil for "0"
	stripPrefix  string         // PFX strip; first-occurrence replace, as typo-js does
}

type affixRule struct {
	isSuffix    bool
	combineable bool
	entries     []affixEntry
}

type affixFile struct {
	rules        map[string]*affixRule
	onlyCompound string // flag marking entries valid only inside compounds
	noSuggest    string // flag marking entries excluded from suggestions
}

var affixComment = regexp.MustCompile(`^\s*#`)

// parseAffix reads the hunspell directive subset the bundled SCOWL files use.
// Directives the checker would need but cannot honor fail loudly rather than
// silently producing a wrong dictionary.
func parseAffix(data string) (*affixFile, error) {
	file := &affixFile{rules: map[string]*affixRule{}}
	lines := strings.Split(data, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if affixComment.MatchString(line) {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		switch parts[0] {
		case "PFX", "SFX":
			if len(parts) < 4 {
				return nil, fmt.Errorf("malformed affix header: %q", line)
			}
			code := parts[1]
			count, err := strconv.Atoi(parts[3])
			if err != nil {
				return nil, fmt.Errorf("affix %s: bad entry count %q", code, parts[3])
			}
			rule := &affixRule{isSuffix: parts[0] == "SFX", combineable: parts[2] == "Y"}
			for j := i + 1; j <= i+count && j < len(lines); j++ {
				entry, err := parseAffixEntry(rule.isSuffix, strings.TrimRight(lines[j], "\r"))
				if err != nil {
					return nil, fmt.Errorf("affix %s: %w", code, err)
				}
				rule.entries = append(rule.entries, entry)
			}
			file.rules[code] = rule
			i += count
		case "ONLYINCOMPOUND":
			if len(parts) > 1 {
				file.onlyCompound = parts[1]
			}
		case "NOSUGGEST":
			if len(parts) > 1 {
				file.noSuggest = parts[1]
			}
		case "FLAG":
			// The expander assumes single-character flags, as the bundled
			// dictionaries do; any other format would misread every entry.
			return nil, fmt.Errorf("unsupported FLAG format %q", strings.Join(parts[1:], " "))
		default:
			// SET, TRY, ICONV, WORDCHARS, REP, COMPOUND*: not needed for the
			// check semantics being replicated. ICONV is handled upstream by
			// apostrophe normalization; compounds by the ordinal check.
		}
	}
	return file, nil
}

func parseAffixEntry(isSuffix bool, line string) (affixEntry, error) {
	parts := strings.Fields(line)
	if len(parts) < 5 {
		return affixEntry{}, fmt.Errorf("malformed entry: %q", line)
	}
	strip, addField, condition := parts[2], parts[3], parts[4]

	entry := affixEntry{}
	addParts := strings.SplitN(addField, "/", 2)
	if addParts[0] != "0" {
		entry.add = addParts[0]
	}
	if len(addParts) > 1 && addParts[1] != "" {
		entry.continuation = strings.Split(addParts[1], "")
	}
	if condition != "." {
		anchored := condition + "$"
		if !isSuffix {
			anchored = "^" + condition
		}
		match, err := regexp.Compile(anchored)
		if err != nil {
			return affixEntry{}, fmt.Errorf("condition %q: %w", condition, err)
		}
		entry.match = match
	}
	if strip != "0" {
		if isSuffix {
			stripper, err := regexp.Compile(strip + "$")
			if err != nil {
				return affixEntry{}, fmt.Errorf("strip %q: %w", strip, err)
			}
			entry.stripSuffix = stripper
		} else {
			entry.stripPrefix = strip
		}
	}
	return entry, nil
}

// applyRule generates every form an affix rule derives from a word, following
// continuation classes the way typo-js does.
func (f *affixFile) applyRule(word string, rule *affixRule) []string {
	var words []string
	for i := range rule.entries {
		entry := &rule.entries[i]
		if entry.match != nil && !entry.match.MatchString(word) {
			continue
		}
		newWord := word
		if rule.isSuffix {
			if entry.stripSuffix != nil {
				newWord = entry.stripSuffix.ReplaceAllString(newWord, "")
			}
			newWord += entry.add
		} else {
			if entry.stripPrefix != "" {
				newWord = strings.Replace(newWord, entry.stripPrefix, "", 1)
			}
			newWord = entry.add + newWord
		}
		words = append(words, newWord)
		for _, code := range entry.continuation {
			if continuation := f.rules[code]; continuation != nil {
				words = append(words, f.applyRule(newWord, continuation)...)
			}
		}
	}
	return words
}
