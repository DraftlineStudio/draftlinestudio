# Book Package

`internal/book/` handles reading and writing `.draftline` project files.

## File Format

`.draftline` files are ZIP archives containing:
- `manifest.json` - Project metadata and chapter index
- `copyright.html` - Copyright page content
- `story_bible.json` - Character and world data
- `analysis.json` - Entity and relationship analysis (optional/rebuildable)
- `history/index.json` - Chapter snapshot metadata (optional, format 2.2+)
- `history/snapshots/*.html` - Deduplicated chapter versions (optional)
- `beat_sheet.json` - Plot structure beats (optional)
- `foreshadowing.json` - Setup/payoff tracking (optional)
- `knowledge_matrix.json` - Character knowledge states (optional)
- `read_aloud_cast.json` - Per-book Read Aloud voice casting (optional)
- `front_matter/NNN.html` - Front matter chapter content
- `body/NNN.html` - Main chapter content
- `back_matter/NNN.html` - Back matter chapter content

- `planner.json` holds optional Planner data.
- `editions/index.json` indexes optional edition records, artwork, and frozen manuscripts under `editions/`.

See the [Data Model](../../data-model/DATA-MODEL.md) for the full layout.

## Functions

### Open(path string) (types.BookData, error)
Reads a `.draftline` file and returns the complete BookData structure.

**Handles:**
- v1.0 → v2.0 migration (old `chapters/` → new `body/`)
- Missing optional files (story_bible, beat_sheet, etc.)
- Character array initialization
- Stable chapter-ID assignment for legacy archives

### Write(sourcePath, destPath string, book types.BookData, appVersion string) types.SaveResult
Writes a BookData structure to a `.draftline` file.

**Behavior:**
- Backs up the destination before overwriting. Save As reads preserved members from the open source archive and writes them to the new destination.
- Updates `metadata.modified` timestamp
- Writes all chapters and optional data files
- Preserves embedded chapter history as compressed ZIP entries
- Returns SaveResult with success/error status

### ReadZipEntry(r *zip.ReadCloser, name string) ([]byte, error)
Helper to read a named entry from an open ZIP archive.

### RefreshWordCount(b *types.BookData)
(`wordcount.go`) Recomputes the manuscript word count into `metadata.word_count`. Runs on open and save so the frontend never re-counts the whole manuscript on its main thread.

### WriteWithSnapshots(sourcePath, destPath string, book types.BookData, appVersion string, snapshots []types.ChapterSnapshotRequest) types.SaveResult

Atomically saves the book and adds deduplicated, bounded chapter snapshots to the archive. AI review application supplies its before/after chapter states together so both recovery boundaries and the resulting manuscript are committed in one archive replacement. A writer-initiated snapshot (Chapter History dialog or the project menu) uses the same call with a single request carrying the writer's label as its reason. `ListChapterHistory` reads metadata for a stable chapter ID; `GetChapterHistorySnapshot` resolves one indexed snapshot and returns its HTML.

## Archive Format Versions

- **2.2** - Stable chapter IDs and embedded chapter version history
- **2.1** - Persisted entity and relationship analysis
- **2.0** - Front-matter/body/back-matter sections
- **1.0** - Legacy format with single `chapters/` directory

## Archive read limits

The ZIP reader bounds entry count and decompressed size. The book reader separately caps the combined chapter and section references and the total decompressed content loaded during an open. These limits also cover repeated manifest references to the same ZIP entry.

## Book locking

Saving to a new path claims that destination before writing. A failed write releases the new claim and leaves the open book's claim in place. A successful write transfers ownership to the destination. A save to the current path keeps its existing claim.

An unattended takeover requires agreement with the last written content fingerprint. The asking device checks this before claiming on a timeout. When the writer approves a handover, the frontend must finish saving before asking Go to grant the request. For an unattended request, the holder stamps its fingerprint as soon as it notices the request and retries if a sync client temporarily holds the file. The holder publishes its reply and fingerprint before releasing the claim so the requester can evaluate the reply when it sees the release. A device treats itself as dispossessed only after consecutive observations agree that another session holds the book, allowing time for cloud-sync propagation.

A refusal ends the wait. After a grant, the requester waits for the matching archive to arrive. Only silence times out. Two consecutive missing-claim checks distinguish a release from a transient sidecar read failure.
