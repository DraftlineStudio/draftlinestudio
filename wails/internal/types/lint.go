package types

// LintBlock is one editor text block submitted for linting. Text is the
// block's plain text exactly as the editor extracted it.
type LintBlock struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// LintIssue is one detection inside a block. From and To are UTF-16 code-unit
// offsets into the submitted block text, matching editor coordinates.
type LintIssue struct {
	Rule         string   `json:"rule"`
	Kind         string   `json:"kind"` // "spelling" | "grammar" | "style"
	From         int      `json:"from"`
	To           int      `json:"to"`
	Message      string   `json:"message"`
	Replacements []string `json:"replacements"`
}

// LintBlockResult carries one block's issues back under the block's ID.
type LintBlockResult struct {
	ID     string      `json:"id"`
	Issues []LintIssue `json:"issues"`
}

// LintRequest carries editor blocks to the lint engine. Mode "lint" honors
// the writer's check toggles; "typography" runs the typography rules alone.
type LintRequest struct {
	Blocks []LintBlock `json:"blocks"`
	Mode   string      `json:"mode"`
}

// LintResponse returns the linted blocks with the engine epoch they were
// produced under, so stale results can be discarded after a config change.
type LintResponse struct {
	Epoch      int64             `json:"epoch"`
	SpellReady bool              `json:"spell_ready"`
	Results    []LintBlockResult `json:"results"`
}
