package indexing

import (
	"fmt"
	"math"
	"strings"

	"draftline/internal/entityresolution"
	"draftline/internal/types"
)

var entitySuffixKinds = map[string]string{
	"street": "place", "road": "place", "avenue": "place", "drive": "place",
	"lobby": "place", "mountains": "place", "tower": "place", "towers": "place",
	"ranch": "place", "city": "place", "river": "place", "falls": "place", "wacker": "place",
	"bank": "organization", "tribune": "organization", "press": "organization",
	"publishing": "organization", "works": "organization", "network": "organization",
	"department": "organization", "command": "organization", "fleetcom": "organization",
	"liaison": "organization", "telephone": "organization", "bar": "organization",
	"maps": "object", "accord": "object", "series": "object", "system": "object",
	"client": "object", "windows": "object", "atvs": "object", "leds": "object", "tvs": "object",
	"nodes": "object", "strike": "object",
}

// ApplyEntityDecisions restores explicit author choices after re-resolution.
// A rule is deliberately ignored when its names match multiple entities: an
// ambiguous old decision must never silently reject or accept a new person.
func ApplyEntityDecisions(entities []types.EntityRecord, decisions []types.EntityDecision) {
	for _, decision := range decisions {
		if decision.Status != "accepted" && decision.Status != "rejected" {
			continue
		}
		ruleNames := normalizedNameSet(decision.Names)
		if len(ruleNames) == 0 {
			continue
		}

		if matched := decidedEntity(entities, decision, ruleNames); matched != -1 {
			entities[matched].DetectionStatus = decision.Status
		}
	}
}

// decidedEntity finds the one entity a decision is about, or -1 when that is unclear.
func decidedEntity(entities []types.EntityRecord, decision types.EntityDecision, ruleNames map[string]bool) int {
	primary := normalizedName(decision.Names[0])
	exact, exactMatches := -1, 0
	matched, matches := -1, 0
	for i, entity := range entities {
		canonical := normalizedName(entity.Canonical)
		if primary != "" && canonical == primary {
			exact = i
			exactMatches++
		}
		// A rejected duplicate may share an alias with a real character, so aliases never spread a rejection.
		applies := ruleNames[canonical]
		if !applies && decision.Status == "accepted" {
			applies = nameSetsIntersect(ruleNames, normalizedNameSet(entity.Aliases))
		}
		if applies {
			matched = i
			matches++
		}
	}
	if exactMatches == 1 {
		return exact
	}
	if matches != 1 {
		return -1
	}
	return matched
}

func normalizedNameSet(names []string) map[string]bool {
	result := make(map[string]bool, len(names))
	for _, name := range names {
		normalized := strings.ToLower(strings.TrimSpace(name))
		if normalized != "" {
			result[normalized] = true
		}
	}
	return result
}

func nameSetsIntersect(a, b map[string]bool) bool {
	for name := range a {
		if b[name] {
			return true
		}
	}
	return false
}

var obviousNonActorWords = map[string]bool{
	"boom": true, "bang": true, "route": true, "streets": true, "footsteps": true,
	"system": true, "code": true, "windows": true, "transactions": true,
	"language": true, "paper": true, "smoke": true, "fire": true, "stone": true,
	"hours": true, "days": true, "words": true, "plan": true, "plans": true,
	"response": true, "guide": true, "official": true, "presidential": true, "access": true,
}

// ClassifyResolvedEntities separates identity resolution from Codex admission.
// The resolver answers "which mentions belong together"; this pass answers
// "what sort of story entity is this, and is the evidence strong enough to
// display automatically?" Rejected candidates remain in analysis for audit.
func ClassifyResolvedEntities(entities []entityresolution.Entity, mentions []entityresolution.Mention) {
	mentionByID := make(map[string]entityresolution.Mention, len(mentions))
	for _, mention := range mentions {
		mentionByID[mention.ID] = mention
	}

	for i := range entities {
		entity := &entities[i]
		personEvidence, nonPersonEvidence, strongEvidence, placeEvidence := 0, 0, 0, 0
		personContexts := map[string]bool{}
		actorContexts := map[string]bool{}
		supportedContexts := map[string]bool{}
		seenMentions := map[string]bool{}
		for _, id := range entity.MentionIDs {
			mention, exists := mentionByID[id]
			if !exists || seenMentions[id] {
				continue
			}
			seenMentions[id] = true
			context := ""
			if mention.SentenceID != "" {
				context = fmt.Sprintf("%d:%s", mention.Chapter, mention.SentenceID)
			}
			if context != "" && (mention.PersonEvidence || mention.ActorEvidence) {
				supportedContexts[context] = true
			}
			if context != "" && mention.PersonEvidence {
				personContexts[context] = true
			}
			if context != "" && mention.ActorEvidence {
				actorContexts[context] = true
			}
			if mention.PersonEvidence {
				personEvidence++
			}
			if mention.NonPersonEvidence && !mention.ActorEvidence {
				nonPersonEvidence++
			}
			if mention.StrongPersonEvidence {
				strongEvidence++
			}
			if mention.PlaceEvidence {
				placeEvidence++
			}
		}

		kind := lexicalEntityKind(entity.Canonical)
		// Usage outvotes name shape: an entity never seen speaking or acting
		// whose mentions sit behind locative prepositions or place
		// predication is a place, whatever its name looks like.
		placeUsage := len(actorContexts) == 0 && len(entity.Titles) == 0 &&
			(placeEvidence >= 2 && placeEvidence >= personEvidence ||
				placeEvidence == 1 && personEvidence == 0 && strongEvidence == 0)
		if placeUsage && (kind == "" || kind == "person") {
			kind = "place"
		}
		if kind == "" && (len(entity.Titles) > 0 || len(actorContexts) > 0 || personEvidence > nonPersonEvidence) {
			kind = "person"
		}
		if kind == "" {
			kind = "unknown"
		}

		score := math.Min(0.35, float64(len(entity.MentionIDs))*0.04)
		if len(strings.Fields(entity.Canonical)) >= 2 {
			score += 0.10
		}
		if personEvidence > 0 {
			score += 0.25
		}
		if len(actorContexts) > 0 {
			score += 0.20
		}
		if strongEvidence > 0 {
			score += 0.20
		}
		if len(entity.Titles) > 0 {
			score += 0.20
		}
		if nonPersonEvidence > personEvidence {
			score -= 0.30
		}

		status := "review"
		corroborated := len(actorContexts) >= 2 || (len(personContexts) >= 2 && (len(actorContexts) > 0 || len(entity.Titles) > 0))
		if kind == "person" && corroborated && nonPersonEvidence < len(supportedContexts) && score >= 0.55 {
			status = "accepted"
		}
		lowerCanonical := strings.ToLower(strings.TrimSpace(entity.Canonical))
		if kind == "object" && personEvidence == 0 && (obviousNonActorWords[lowerCanonical] || score < 0.25) {
			status = "rejected"
		}
		if score < 0 {
			score = 0
		}
		if score > 1 {
			score = 1
		}

		entity.Kind = kind
		entity.DetectionStatus = status
		entity.DetectionScore = score
	}
}

func lexicalEntityKind(name string) string {
	words := strings.Fields(strings.ToLower(name))
	if len(words) == 0 {
		return "unknown"
	}
	if kind := entitySuffixKinds[words[len(words)-1]]; kind != "" {
		return kind
	}
	if obviousNonActorWords[strings.Join(words, " ")] {
		return "object"
	}
	return ""
}
