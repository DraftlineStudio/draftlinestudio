package plotwalk

import (
	"strings"

	prose "github.com/jdkato/prose/v3"
)

// The prose/v3 named-entity layer, computed once per chapter on first use.
// It labels capitalized spans PERSON or non-person (places, organizations),
// which the proper-noun producers use as a judge: the pattern finds the
// candidate, the model vetoes people and endorses places.

type nerSpan struct {
	start, end int
	person     bool
}

// taggedToken is one prose token with its POS tag, offsets chapter-absolute.
type taggedToken struct {
	text, tag  string
	start, end int
}

// linguistics parses the chapter once, keeping both the entity spans and the
// POS-tagged tokens bucketed per sentence.
func (c *chapterContext) linguistics() {
	if c.nerReady {
		return
	}
	c.nerReady = true
	doc, err := prose.NewDocument(c.input.Text, prose.WithSegmentation(false))
	if err != nil {
		// Extraction stays safe without the model; proper-noun facts just
		// keep their pattern-level confidence and the focus thread stays off.
		return
	}
	for _, entity := range doc.Entities() {
		c.ner = append(c.ner, nerSpan{start: entity.Start, end: entity.End(), person: strings.ToUpper(entity.Label) == "PERSON"})
	}
	c.tokensBySent = make([][]taggedToken, len(c.sents))
	si := 0
	for _, tok := range doc.Tokens() {
		for si < len(c.sents) && tok.Start >= c.sents[si].End {
			si++
		}
		if si >= len(c.sents) {
			break
		}
		if tok.Start < c.sents[si].Start {
			continue
		}
		c.tokensBySent[si] = append(c.tokensBySent[si], taggedToken{text: tok.Text, tag: tok.Tag, start: tok.Start, end: tok.End()})
	}
}

func (c *chapterContext) nerSpans() []nerSpan {
	c.linguistics()
	return c.ner
}

// sentenceTokens returns the POS-tagged tokens of one sentence.
func (c *chapterContext) sentenceTokens(sentIdx int) []taggedToken {
	c.linguistics()
	if c.tokensBySent == nil {
		return nil
	}
	return c.tokensBySent[sentIdx]
}

// finiteVerbTags are the tags of a conjugated verb; a sentence without one
// outside a relative clause is a fragment.
var finiteVerbTags = map[string]bool{"VB": true, "VBD": true, "VBP": true, "VBZ": true, "MD": true}

func (c *chapterContext) hasFiniteVerb(sentIdx int) bool {
	toks := c.sentenceTokens(sentIdx)
	for k, tok := range toks {
		if !finiteVerbTags[tok.tag] {
			continue
		}
		if k >= 1 {
			prev := toks[k-1]
			// A finite verb after a relative pronoun, or after "noun +
			// personal pronoun" ("a low pulse you felt"), sits inside a
			// relative clause and does not make the sentence a clause.
			if prev.tag == "WDT" || prev.tag == "WP" || prev.tag == "WRB" {
				continue
			}
			if prev.tag == "PRP" && k >= 2 && (toks[k-2].tag == "NN" || toks[k-2].tag == "NNS") {
				continue
			}
		}
		return true
	}
	return false
}

// nerClassification reports whether any entity overlapping the chapter-
// absolute span is a person, and whether any is a non-person entity.
func (c *chapterContext) nerClassification(start, end int) (person, nonPerson bool) {
	for _, span := range c.nerSpans() {
		if span.end <= start || span.start >= end {
			continue
		}
		if span.person {
			person = true
		} else {
			nonPerson = true
		}
	}
	return person, nonPerson
}
