// Package lingua is the one linguistic parse. A chapter's prose/v3 analysis
// — POS-tagged tokens with byte offsets and named-entity spans — is computed
// once, cached by text hash, and read by every analysis layer instead of
// each layer parsing the text itself. Every parse covers one chapter alone,
// so output never depends on batch seams or worker count, and the fact
// ledger built on it stays deterministic across machines.
package lingua

import (
	"crypto/sha256"
	"strings"
	"sync"
	"sync/atomic"

	prose "github.com/jdkato/prose/v3"
)

// Span is one named-entity span, offsets into the source text.
type Span struct {
	Start, End int
	Label      string
}

// Person reports whether the span was labeled a person.
func (s Span) Person() bool { return s.Label == "PERSON" }

// Token is one POS-tagged token, offsets into the source text.
type Token struct {
	Text, Tag  string
	Start, End int
}

// Result is a chapter's full linguistic layer.
type Result struct {
	Spans  []Span
	Tokens []Token
}

// parseRuns counts model passes, for the cache's tests.
var parseRuns atomic.Int64

// ParseRuns returns how many prose parses have run in this process.
func ParseRuns() int64 { return parseRuns.Load() }

type cacheEntry struct {
	once   sync.Once
	result Result
	size   int
}

// The cache holds recent chapters' results keyed by exact text, budgeted by
// source bytes: a full novel fits, and a long session editing many books
// cannot grow without bound.
var cache = struct {
	sync.Mutex
	entries map[[sha256.Size]byte]*cacheEntry
	order   [][sha256.Size]byte
	bytes   int
}{entries: map[[sha256.Size]byte]*cacheEntry{}}

const cacheByteLimit = 4 << 20

// Chapter returns the chapter's linguistic layer, parsing at most once per
// distinct text process-wide.
func Chapter(text string) Result {
	if strings.TrimSpace(text) == "" {
		return Result{}
	}
	key := sha256.Sum256([]byte(text))
	cache.Lock()
	entry, ok := cache.entries[key]
	if !ok {
		entry = &cacheEntry{size: len(text)}
		cache.entries[key] = entry
		cache.order = append(cache.order, key)
		cache.bytes += len(text)
		for cache.bytes > cacheByteLimit && len(cache.order) > 1 {
			oldest := cache.order[0]
			cache.order = cache.order[1:]
			if oldest == key {
				cache.order = append(cache.order, oldest)
				continue
			}
			if evicted, present := cache.entries[oldest]; present {
				cache.bytes -= evicted.size
				delete(cache.entries, oldest)
			}
		}
	}
	cache.Unlock()
	entry.once.Do(func() { entry.result = parse(text) })
	return entry.result
}

func parse(text string) Result {
	parseRuns.Add(1)
	// Entity extraction needs tokenization and POS tagging but not sentence
	// segmentation. Models are immutable and shared process-wide by prose,
	// so repeated parses do not reload them.
	doc, err := prose.NewDocument(text, prose.WithSegmentation(false))
	if err != nil {
		// Downstream layers degrade safely without the model.
		return Result{}
	}
	result := Result{
		Spans:  make([]Span, 0, len(doc.Entities())),
		Tokens: make([]Token, 0, len(doc.Tokens())),
	}
	for _, entity := range doc.Entities() {
		result.Spans = append(result.Spans, Span{Start: entity.Start, End: entity.End(), Label: strings.ToUpper(entity.Label)})
	}
	for _, tok := range doc.Tokens() {
		result.Tokens = append(result.Tokens, Token{Text: tok.Text, Tag: tok.Tag, Start: tok.Start, End: tok.End()})
	}
	return result
}
