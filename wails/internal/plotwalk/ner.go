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

func (c *chapterContext) nerSpans() []nerSpan {
	if c.nerReady {
		return c.ner
	}
	c.nerReady = true
	doc, err := prose.NewDocument(c.input.Text, prose.WithSegmentation(false))
	if err != nil {
		// Extraction stays safe without NER; proper-noun facts just keep
		// their pattern-level confidence.
		return nil
	}
	for _, entity := range doc.Entities() {
		c.ner = append(c.ner, nerSpan{start: entity.Start, end: entity.End(), person: strings.ToUpper(entity.Label) == "PERSON"})
	}
	return c.ner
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
