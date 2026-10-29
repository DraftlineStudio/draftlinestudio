package speller

import (
	"sort"
	"strings"
	"unicode/utf8"
)

var commonCorrections = map[string][]string{
	"hte": {"the"},
	"teh": {"the"},
	"th":  {"the"},
	"ot":  {"to"},
}

func restoreApostrophes(candidate, source string) string {
	if apostrophe := typedApostrophes.FindString(source); apostrophe != "" {
		return strings.ReplaceAll(candidate, "'", apostrophe)
	}
	return candidate
}

func matchCase(candidate, source string) string {
	matched := candidate
	if source == strings.ToUpper(source) {
		matched = strings.ToUpper(candidate)
	} else if first, _ := utf8.DecodeRuneInString(source); first != utf8.RuneError && string(first) == strings.ToUpper(string(first)) {
		head, headSize := utf8.DecodeRuneInString(candidate)
		matched = strings.ToUpper(string(head)) + candidate[headSize:]
	}
	return restoreApostrophes(matched, source)
}

// ImmediateSuggestions are the cheap, high-confidence fixes: a possessive a
// known name lost its apostrophe to, the accepted casing, common typo
// corrections, a dropped leading e, and adjacent transpositions.
func (d *Dictionary) ImmediateSuggestions(word string, cfg *WordConfig, limit int) []string {
	cleaned := CleanWord(word)
	if cleaned == "" {
		return []string{}
	}
	key := strings.ToLower(cleaned)
	var ranked []string
	seen := map[string]struct{}{}
	add := func(candidate string) {
		if _, dup := seen[candidate]; !dup {
			seen[candidate] = struct{}{}
			ranked = append(ranked, candidate)
		}
	}
	addIfCorrect := func(candidate string) {
		if candidate != "" && candidate != key && d.Check(candidate) {
			add(candidate)
		}
	}

	// The possessive cannot pass addIfCorrect — the dictionary has no entry
	// for it — so it is ranked directly, and first: it is the reason the word
	// was flagged.
	if strings.HasSuffix(key, "s") && utf8.RuneCountInString(key) > 3 {
		if stem := key[:len(key)-1]; cfg.nameStem(stem) {
			add(stem + "'s")
		}
	}

	if correction := d.CaseCorrection(cleaned); correction != "" {
		add(correction)
	}

	for _, candidate := range commonCorrections[key] {
		addIfCorrect(candidate)
	}
	if strings.HasPrefix(key, "e") && utf8.RuneCountInString(key) > 2 {
		addIfCorrect(key[1:])
	}

	runes := []rune(key)
	for index := 0; index < len(runes)-1; index++ {
		swapped := make([]rune, len(runes))
		copy(swapped, runes)
		swapped[index], swapped[index+1] = swapped[index+1], swapped[index]
		addIfCorrect(string(swapped))
	}

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	suggestions := make([]string, len(ranked))
	for i, suggestion := range ranked {
		suggestions[i] = matchCase(suggestion, word)
	}
	return suggestions
}

type suggestionCandidate struct {
	word        string
	distance    int
	prefix      int
	lengthDelta int
}

func boundedDamerauLevenshtein(source, target []rune, maxDistance int) int {
	delta := len(source) - len(target)
	if delta < 0 {
		delta = -delta
	}
	if delta > maxDistance {
		return maxDistance + 1
	}
	if string(source) == string(target) {
		return 0
	}

	var previousPrevious []int
	previous := make([]int, len(target)+1)
	for i := range previous {
		previous[i] = i
	}

	for sourceIndex := 1; sourceIndex <= len(source); sourceIndex++ {
		current := make([]int, len(target)+1)
		current[0] = sourceIndex
		rowMinimum := current[0]

		for targetIndex := 1; targetIndex <= len(target); targetIndex++ {
			substitutionCost := 1
			if source[sourceIndex-1] == target[targetIndex-1] {
				substitutionCost = 0
			}
			distance := min(
				previous[targetIndex]+1,
				current[targetIndex-1]+1,
				previous[targetIndex-1]+substitutionCost,
			)
			if previousPrevious != nil && sourceIndex > 1 && targetIndex > 1 &&
				source[sourceIndex-1] == target[targetIndex-2] &&
				source[sourceIndex-2] == target[targetIndex-1] {
				distance = min(distance, previousPrevious[targetIndex-2]+1)
			}
			current[targetIndex] = distance
			rowMinimum = min(rowMinimum, distance)
		}

		if rowMinimum > maxDistance {
			return maxDistance + 1
		}
		previousPrevious = previous
		previous = current
	}
	return previous[len(target)]
}

func commonPrefixLength(left, right []rune) int {
	length := min(len(left), len(right))
	index := 0
	for index < length && left[index] == right[index] {
		index++
	}
	return index
}

// IndexedSuggestions searches the length-bucketed index for close words by
// bounded Damerau-Levenshtein distance, ranked by distance, shared prefix,
// length difference, then alphabetically.
func (d *Dictionary) IndexedSuggestions(word string, limit int) []string {
	normalized := []rune(strings.ToLower(word))
	maxDistance := 2
	if len(normalized) <= 4 {
		maxDistance = 1
	}
	var candidates []suggestionCandidate

	for length := max(2, len(normalized)-maxDistance); length <= len(normalized)+maxDistance; length++ {
		for _, candidate := range d.buckets[length] {
			if candidate == string(normalized) {
				continue
			}
			candidateRunes := []rune(candidate)
			distance := boundedDamerauLevenshtein(normalized, candidateRunes, maxDistance)
			if distance > maxDistance {
				continue
			}
			delta := len(normalized) - len(candidateRunes)
			if delta < 0 {
				delta = -delta
			}
			candidates = append(candidates, suggestionCandidate{
				word:        candidate,
				distance:    distance,
				prefix:      commonPrefixLength(normalized, candidateRunes),
				lengthDelta: delta,
			})
		}
	}

	sort.Slice(candidates, func(left, right int) bool {
		a, b := candidates[left], candidates[right]
		if a.distance != b.distance {
			return a.distance < b.distance
		}
		if a.prefix != b.prefix {
			return a.prefix > b.prefix
		}
		if a.lengthDelta != b.lengthDelta {
			return a.lengthDelta < b.lengthDelta
		}
		return a.word < b.word
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	suggestions := make([]string, len(candidates))
	for i, candidate := range candidates {
		suggestions[i] = candidate.word
	}
	return suggestions
}

// NearWords ranks the candidate words that sit within suggestion distance of
// the typed word, keeping each candidate's own casing: codex names are proper
// nouns whose canonical spelling is the suggestion.
func NearWords(word string, candidates []string, limit int) []string {
	normalized := []rune(strings.ToLower(CleanWord(word)))
	if len(normalized) < 2 || limit <= 0 {
		return nil
	}
	maxDistance := 2
	if len(normalized) <= 4 {
		maxDistance = 1
	}
	type nearCandidate struct {
		suggestionCandidate
		display string
	}
	var candidatesRanked []nearCandidate
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		lower := strings.ToLower(candidate)
		if _, dup := seen[lower]; dup || lower == string(normalized) {
			continue
		}
		candidateRunes := []rune(lower)
		distance := boundedDamerauLevenshtein(normalized, candidateRunes, maxDistance)
		if distance > maxDistance {
			continue
		}
		seen[lower] = struct{}{}
		delta := len(normalized) - len(candidateRunes)
		if delta < 0 {
			delta = -delta
		}
		candidatesRanked = append(candidatesRanked, nearCandidate{
			suggestionCandidate: suggestionCandidate{
				word:        lower,
				distance:    distance,
				prefix:      commonPrefixLength(normalized, candidateRunes),
				lengthDelta: delta,
			},
			display: candidate,
		})
	}
	sort.Slice(candidatesRanked, func(left, right int) bool {
		a, b := candidatesRanked[left], candidatesRanked[right]
		if a.distance != b.distance {
			return a.distance < b.distance
		}
		if a.prefix != b.prefix {
			return a.prefix > b.prefix
		}
		if a.lengthDelta != b.lengthDelta {
			return a.lengthDelta < b.lengthDelta
		}
		return a.word < b.word
	})
	if len(candidatesRanked) > limit {
		candidatesRanked = candidatesRanked[:limit]
	}
	suggestions := make([]string, len(candidatesRanked))
	for i, candidate := range candidatesRanked {
		suggestions[i] = candidate.display
	}
	return suggestions
}

// Suggest merges the immediate fixes with the indexed search, deduplicated
// and case-matched to the typed word, the accepted casing first.
func (d *Dictionary) Suggest(word string, cfg *WordConfig, limit int) []string {
	cleaned := CleanWord(word)
	if cleaned == "" {
		return []string{}
	}
	key := strings.ToLower(cleaned)
	broad := d.IndexedSuggestions(key, max(limit, 8))
	immediate := d.ImmediateSuggestions(cleaned, cfg, limit)

	type rankedEntry struct{ key, value string }
	var ranked []rankedEntry
	seen := map[string]struct{}{}
	// A case correction shares the lower-cased key with the word itself, so
	// it must be seeded before the dedupe below, and first: it is the
	// likeliest fix.
	if correction := d.CaseCorrection(cleaned); correction != "" {
		seen[key] = struct{}{}
		ranked = append(ranked, rankedEntry{key, restoreApostrophes(correction, word)})
	}
	add := func(suggestion string) {
		normalized := strings.ToLower(CleanWord(suggestion))
		if normalized == "" || normalized == key {
			return
		}
		if _, dup := seen[normalized]; dup {
			return
		}
		seen[normalized] = struct{}{}
		ranked = append(ranked, rankedEntry{normalized, matchCase(normalized, word)})
	}
	for _, suggestion := range immediate {
		add(suggestion)
	}
	for _, suggestion := range broad {
		add(suggestion)
	}
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	suggestions := make([]string, len(ranked))
	for i, entry := range ranked {
		suggestions[i] = entry.value
	}
	return suggestions
}
