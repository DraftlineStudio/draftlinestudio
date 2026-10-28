// Package plotwalk turns chapter plaintext into the sentence fact ledger:
// every provable atomic fact — presence, speech, names, time, attributes,
// dialect, knowledge — in chronological order, each with its source span,
// confidence, and producer. Inspections are deterministic rules over the
// ledger, so a fact is extracted only when its producer can prove it, and
// uncertainty is carried to the writer rather than guessed away.
package plotwalk
