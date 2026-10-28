package plotwalk

import (
	"strconv"
	"strings"

	"draftline/internal/types"
)

// The location producer: where a scene is. A place is proven by a
// preposition plus a curated place noun ("in the interrogation room"), or by
// a roster possessive in front of one ("Quill's workshop"). Each distinct
// place surfaces once per scene; narration carries no subject, attributed
// dialogue carries the speaker (a character naming a place is a claim of
// theirs, not the narrator's).

func locationFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	seen := map[string]bool{} // scene\x00place → already surfaced
	scene := 0
	for i, sent := range ctx.sents {
		if ctx.scene[i] != scene {
			scene = ctx.scene[i]
		}
		emit := func(start, end int, place string, confidence float64) {
			place = strings.Join(strings.Fields(place), " ")
			key := strconv.Itoa(scene) + "\x00" + strings.ToLower(place)
			if seen[key] {
				return
			}
			var subjects []string
			if ctx.quoted(i, start, end) {
				speaker, ok := ctx.speakerOf[i]
				if !ok {
					return // an unattributed voice cannot carry a place claim
				}
				subjects = []string{speaker}
			}
			seen[key] = true
			facts = append(facts, ctx.fact("setting.location", i, sent.Start+start, sent.Start+end,
				subjects, place, "", "lexicon:place", confidence))
		}

		for _, match := range locationRe.FindAllStringSubmatchIndex(sent.Text, -1) {
			emit(match[0], match[1], sent.Text[match[2]:match[3]], .75)
		}
		for _, mention := range ctx.mentions[i] {
			rest := sent.Text[mention.End:]
			if match := possessivePlaceRe.FindStringSubmatchIndex(rest); match != nil {
				owner := sent.Text[mention.Start:mention.End]
				place := owner + "'s " + rest[match[2]:match[3]]
				emit(mention.Start, mention.End+match[1], place, .8)
			}
		}
	}
	return facts
}
