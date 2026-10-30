package lingua

import "testing"

func TestChapterParsesOncePerText(t *testing.T) {
	text := "Nelwin crossed the empty square before the bells rang."
	first := Chapter(text)
	runs := ParseRuns()
	second := Chapter(text)
	if ParseRuns() != runs {
		t.Error("an unchanged chapter re-ran the model")
	}
	if len(first.Tokens) == 0 || len(first.Tokens) != len(second.Tokens) {
		t.Fatalf("cached tokens differ: %d vs %d", len(first.Tokens), len(second.Tokens))
	}
	if Chapter(text+" Nobody answered."); ParseRuns() == runs {
		t.Error("changed text did not re-run the model")
	}
}

func TestChapterTokensCarryOffsets(t *testing.T) {
	text := "Brindlemere kept its lights burning."
	for _, tok := range Chapter(text).Tokens {
		if tok.Start < 0 || tok.End > len(text) || text[tok.Start:tok.End] != tok.Text {
			t.Fatalf("token offsets wrong: %+v", tok)
		}
	}
}
