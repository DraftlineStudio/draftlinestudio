// Package speller is Draftline's spell checker: it expands the bundled SCOWL
// hunspell dictionaries into an in-memory word set and answers the editor's
// word checks and did-you-mean suggestions. The expansion and check semantics
// deliberately replicate the typo-js checker the frontend previously used,
// quirks included, so the move changed no writer-visible behavior.
package speller
