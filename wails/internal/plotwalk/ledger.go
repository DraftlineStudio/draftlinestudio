package plotwalk

import (
	"fmt"
	"io"
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

// The ledger view: the chapter's sentences in order, each with the facts it
// produced — the shape the diagnostic CLI prints and inspections walk.

type LedgerSentence struct {
	Index     int
	Paragraph int
	Start     int
	End       int
	Text      string
	Facts     []types.Fact
}

type Ledger struct {
	Sentences []LedgerSentence
	Facts     []types.Fact
}

// BuildLedger extracts a chapter and groups its facts by sentence.
func BuildLedger(input ChapterInput, roster []dialogue.RosterEntry) Ledger {
	facts := ExtractChapter(input, roster)
	sents := dialogue.AttributeChapter(input.Text, roster)
	ledger := Ledger{Facts: facts}
	bySentence := map[int][]types.Fact{}
	for _, fact := range facts {
		bySentence[fact.SentenceIndex] = append(bySentence[fact.SentenceIndex], fact)
	}
	for i, sent := range sents {
		ledger.Sentences = append(ledger.Sentences, LedgerSentence{
			Index:     i,
			Paragraph: sent.Block,
			Start:     sent.Start,
			End:       sent.End,
			Text:      sent.Text,
			Facts:     bySentence[i],
		})
	}
	return ledger
}

// FormatLedger writes the human-readable ledger: a header line per sentence,
// one fact per line beneath it.
func FormatLedger(w io.Writer, ledger Ledger) {
	for _, sent := range ledger.Sentences {
		fmt.Fprintf(w, "¶%d s%d  %s\n", sent.Paragraph+1, sent.Index+1, oneLine(sent.Text))
		for _, fact := range sent.Facts {
			fmt.Fprintf(w, "       %-20s %s(%s, %.2f)\n", fact.Type, factBody(fact), fact.Producer, fact.Confidence)
		}
	}
}

func factBody(fact types.Fact) string {
	var parts []string
	if len(fact.SubjectNames) > 0 {
		parts = append(parts, strings.Join(fact.SubjectNames, " & "))
	}
	if fact.Object != "" && !(len(fact.SubjectNames) == 1 && fact.Object == fact.SubjectNames[0]) {
		parts = append(parts, fact.Object)
	}
	if fact.Qualifier != "" {
		parts = append(parts, "["+fact.Qualifier+"]")
	}
	body := strings.Join(parts, " · ")
	if body == "" {
		return ""
	}
	return body + "  "
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
