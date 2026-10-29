// Package lint runs Draftline's continuous prose checks: the grammar and
// typography rules behind the editor underlines and the Proofread walk.
// Rules receive block text exactly as the editor extracted it and report
// issues with UTF-16 offsets into that same text, so placement never needs
// a separate mapping step.
package lint
