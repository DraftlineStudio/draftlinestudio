import { useShallow } from 'zustand/react/shallow'
import { useMemo, useState, useEffect } from 'react'
import { useBookStore } from '../../store/bookStore'
import { useAppStore } from '../../store/appStore'
import { useRelationshipStore } from '../../store/relationshipStore'
import { characterColor, characterInitials } from '../../utils/characterVisuals'
import { hexToRgba } from '../../utils/accentColor'
import { confirmedCharacterIds, confirmedEvents, confirmedRelationships, isConfirmedCharacter } from '../../utils/characterStatus'
import type { BookData, Character, CharacterRole, CharacterEvent, MentionRecord } from '../../types/draftline'
import CharacterInterweave from './CharacterInterweave'
import DetailPane, { CharacterForm, MergeCharacterModal, SplitPanel } from './DetailPane'
import NarratorCallout from './NarratorCallout'

import { allChapters, chapterName, cellAlpha, chapterLocation, takeCharacterFocus } from './shared'
import { htmlToText } from '../../utils/textUtils'


const EMPTY_CELL = 'rgba(255,255,255,0.03)'

type SortMode = 'first' | 'mentions-desc' | 'mentions-asc'
type ViewMode = 'grid' | 'heat' | 'weave'
type StatusFilter = 'accepted' | 'review' | 'all'

export default function CharactersView() {
  const {
    book, setViewMode, setCurrentChapter, indexBook, isIndexing, updateBook,
    addCharacter, updateCharacter, deleteCharacter, clearAllCharacters,
    mergeEntities, splitEntity,
  } = useBookStore(useShallow(s => ({
    book: s.book, setViewMode: s.setViewMode, setCurrentChapter: s.setCurrentChapter,
    indexBook: s.indexBook, isIndexing: s.isIndexing, updateBook: s.updateBook,
    addCharacter: s.addCharacter, updateCharacter: s.updateCharacter,
    deleteCharacter: s.deleteCharacter, clearAllCharacters: s.clearAllCharacters,
    mergeEntities: s.mergeEntities, splitEntity: s.splitEntity,
  })))
  const { isAnalyzing, analyzeRelationships } = useRelationshipStore(useShallow(s => ({ isAnalyzing: s.isAnalyzing, analyzeRelationships: s.analyzeRelationships })))
  const { settings, saveSettings } = useAppStore(useShallow(s => ({ settings: s.settings, saveSettings: s.saveSettings })))

  const savedLane: ViewMode = settings.characters_lane_view === 'heat' || settings.characters_lane_view === 'weave'
    ? settings.characters_lane_view
    : 'grid'
  // A pending focus (sidebar's "Open in Characters") wins over auto-select.
  const [selectedId, setSelectedId] = useState<string | null>(() => takeCharacterFocus())
  const [query, setQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('accepted')
  const [sortMode, setSortMode] = useState<SortMode>(savedLane === 'heat' ? 'mentions-desc' : 'first')
  const [laneView, setLaneView] = useState<ViewMode>(savedLane)
  const [mergeFrom, setMergeFrom] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  const [adding, setAdding] = useState(false)
  const [splitting, setSplitting] = useState(false)
  const [confirmClear, setConfirmClear] = useState(false)

  const busy = isIndexing || isAnalyzing

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      if (mergeFrom) setMergeFrom(null)
      else setViewMode('editor')
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [mergeFrom, setViewMode])

  const characters = book?.story_bible?.characters ?? []
  const reviewCount = characters.filter(c => c.detection_status === 'review').length
  const characterIdsForSidebar = useMemo(() => confirmedCharacterIds(characters), [characters])
  const relationships = useMemo(
    () => confirmedRelationships(book?.analysis?.relationships?.relationships ?? [], characterIdsForSidebar),
    [book, characterIdsForSidebar],
  )
  const events = useMemo(
    () => confirmedEvents(book?.analysis?.relationships?.events ?? [], characterIdsForSidebar),
    [book, characterIdsForSidebar],
  )
  const entityIds = useMemo(
    () => new Set((book?.analysis?.entity_resolution?.entities ?? []).map(e => e.id)),
    [book],
  )

  const charMap = useMemo(() => {
    const m = new Map<string, Character>()
    for (const c of characters) m.set(c.id, c)
    return m
  }, [characters])

  const sorted = useMemo(() => {
    const q = query.trim().toLowerCase()
    const byStatus = characters.filter(c =>
      statusFilter === 'all' ||
      (statusFilter === 'review' ? c.detection_status === 'review' : isConfirmedCharacter(c)))
    const list = q
      ? byStatus.filter(c =>
          c.name.toLowerCase().includes(q) ||
          (c.aliases || []).some(a => a.toLowerCase().includes(q)))
      : [...byStatus]
    const byMentions = (a: Character, b: Character) => (b.mention_count || 0) - (a.mention_count || 0)
    if (sortMode === 'first') {
      list.sort((a, b) =>
        (a.first_chapter ?? Number.MAX_SAFE_INTEGER) - (b.first_chapter ?? Number.MAX_SAFE_INTEGER) ||
        byMentions(a, b))
    } else if (sortMode === 'mentions-asc') {
      list.sort((a, b) => -byMentions(a, b))
    } else {
      list.sort(byMentions)
    }
    return list
  }, [characters, query, sortMode, statusFilter])

  // The pane always shows someone when characters exist (matches the design).
  useEffect(() => {
    if (!selectedId && sorted.length > 0) setSelectedId(sorted[0].id)
    else if (selectedId && !sorted.some(c => c.id === selectedId)) setSelectedId(sorted[0]?.id ?? null)
  }, [selectedId, sorted, charMap])

  const selected = selectedId ? charMap.get(selectedId) ?? null : null
  const chapters = book ? allChapters(book) : []
  const chapterCount = chapters.length

  // Detect characters and weave relationships in one action.
  const detect = async () => {
    if (!book) return
    await indexBook()
    const fresh = useBookStore.getState().book
    if (!fresh?.analysis?.entity_resolution?.entities?.length) return
    const updated = await analyzeRelationships(fresh)
    // Graft only the relationships onto the book as it stands now, so edits
    // made during the slow call are never overwritten.
    const now = useBookStore.getState().book
    if (updated && now) {
      updateBook({ ...now, analysis: { ...now.analysis, relationships: updated.analysis?.relationships } })
    }
  }

  // Assigning the narrator re-detects immediately so "I" starts counting as
  // their mentions.
  const assignNarrator = async (characterId: string) => {
    if (!book || !characterId) return
    // Choosing a narrator vouches for the character, so a review-status
    // detection is confirmed first and can never vanish behind the filter.
    const chosen = charMap.get(characterId)
    if (chosen && chosen.is_auto_detected && chosen.detection_status === 'review') {
      updateCharacter({ ...chosen, detection_status: 'accepted' })
    }
    const fresh = useBookStore.getState().book ?? book
    updateBook({
      ...fresh,
      story_bible: { characters: [], plot_notes: '', timeline: '', ...fresh.story_bible, narrator_character_id: characterId },
    })
    await detect()
  }

  // A rarely named narrator may never be detected: create them on the spot
  // so indexing can start matching the name and crediting their narration.
  const assignNewNarrator = async (name: string) => {
    if (!book || !name) return
    const created = { id: `char-manual-${Date.now()}`, name, role: 'supporting', description: '', notes: '' } as Character
    addCharacter(created)
    await assignNarrator(created.id)
  }

  const clearNarrator = async () => {
    if (!book?.story_bible) return
    updateBook({
      ...book,
      story_bible: { ...book.story_bible, narrator_character_id: undefined },
    })
    await detect()
  }

  const narratorId = book?.story_bible?.narrator_character_id ?? ''

  const pickRow = (id: string) => {
    setSelectedId(id)
    setEditing(false)
    setSplitting(false)
  }

  const jumpToChapter = (chapterIndex: number) => {
    if (!book) return
    const loc = chapterLocation(book, chapterIndex)
    setCurrentChapter(loc.section, loc.index)
    setViewMode('editor')
  }

  const doMerge = async (targetId: string): Promise<boolean> => {
    if (!mergeFrom || targetId === mergeFrom) return false
    const ok = await mergeEntities([targetId, mergeFrom], '')
    if (ok) {
      setSelectedId(targetId)
      setMergeFrom(null)
    }
    return ok
  }

  if (!book) return null

  const gridCols = `repeat(${chapterCount}, 18px)`
  const heatCols = `repeat(${chapterCount}, 14px)`
  const heatWidth = chapterCount * 14

  return (
    <div className="chars-view">
      <header className="chars-header">
        <span className="chars-heading">Characters</span>
        <span className="chars-count">
          {characters.length - reviewCount} characters{reviewCount ? ` · ${reviewCount} need review` : ''}{relationships.length ? ` · ${relationships.length} relationships` : ''}
        </span>
        <div className="chars-header-actions">
          <button className="tool-card-btn" onClick={detect} disabled={busy}>
            {busy ? 'Working…' : characters.length ? 'Re-Detect' : 'Detect Characters'}
          </button>
          <button className="tool-card-btn secondary" onClick={() => setViewMode('editor')} title="Back to writing (Esc)">
            Close
          </button>
        </div>
      </header>

      {narratorId !== '' && (
        <div className="chars-narrator-strip">
          <span>Narrator:</span>
          {charMap.has(narratorId) ? (
            <button
              className="ai-link-btn"
              title="Show this character"
              onClick={() => { setStatusFilter('all'); pickRow(narratorId) }}
            >
              {charMap.get(narratorId)!.name}
            </button>
          ) : (
            <span>a character no longer in the codex</span>
          )}
          <span style={{ flex: 1 }} />
          <button className="tool-card-btn secondary" onClick={() => void clearNarrator()}>Clear narrator</button>
        </div>
      )}

      <NarratorCallout
        book={book}
        characters={characters}
        busy={busy}
        onAssign={id => void assignNarrator(id)}
        onAssignNew={name => void assignNewNarrator(name)}
      />

      <div className="chars-body">
        <div className="chars-main">
          <div className="chars-toolbar">
            <input
              className="dialog-input"
              placeholder="Filter characters…"
              value={query}
              onChange={e => setQuery(e.target.value)}
            />
            <select
              className="dialog-select"
              value={laneView}
              onChange={e => {
                const v = e.target.value as ViewMode
                setLaneView(v)
                void saveSettings({ characters_lane_view: v })
                // Heatmap reads as a ranked order — put the biggest presences on top.
                if (v === 'heat') setSortMode('mentions-desc')
              }}
            >
              <option value="grid">Grid view</option>
              <option value="heat">Heatmap view</option>
              <option value="weave">Intertwined view</option>
            </select>
            <select className="dialog-select" value={statusFilter} onChange={e => setStatusFilter(e.target.value as StatusFilter)}>
              <option value="accepted">Characters</option>
              <option value="review">Needs review ({reviewCount})</option>
              <option value="all">All candidates</option>
            </select>
            <button className="ai-link-btn" onClick={() => { setAdding(true); setEditing(false); setSplitting(false) }}>+ Add character</button>
            {characters.length > 0 && (confirmClear ? (
              <>
                <button className="ai-link-btn" style={{ color: '#E06C75' }} onClick={() => { clearAllCharacters(); setConfirmClear(false); setSelectedId(null) }}>
                  Clear {characters.length}?
                </button>
                <button className="ai-link-btn" onClick={() => setConfirmClear(false)}>keep</button>
              </>
            ) : (
              <button className="ai-link-btn" onClick={() => setConfirmClear(true)} title="Remove all characters for a fresh detection">
                Clear all
              </button>
            ))}
            <span style={{ flex: 1 }} />
            <span className="chars-sort-label">SORTED BY</span>
            <select className="dialog-select" value={sortMode} onChange={e => setSortMode(e.target.value as SortMode)}>
              <option value="first">First appearance</option>
              <option value="mentions-desc">Mentions (descending)</option>
              <option value="mentions-asc">Mentions (ascending)</option>
            </select>
          </div>

          {sorted.length === 0 ? (
            <div className="chars-empty">
              <p>
                {characters.length === 0
                  ? 'Detect your characters to see who appears where across the book.'
                  : 'No matches.'}
              </p>
              {characters.length === 0 && (
                <>
                  <button className="tool-card-btn" onClick={detect} disabled={busy}>
                    {busy ? 'Working…' : 'Detect Characters'}
                  </button>
                  <p className="chars-empty-note">Detection runs entirely on your machine — no AI, no network.</p>
                </>
              )}
            </div>
          ) : laneView === 'weave' ? (
            <CharacterInterweave
              book={book}
              characters={sorted}
              relationships={relationships}
              selectedId={selectedId}
              onSelect={pickRow}
              onOpenChapter={(section, index) => { setCurrentChapter(section, index); setViewMode('editor') }}
            />
          ) : (
            <div className="chars-lanes">
              <div className="chars-lane-head">
                <div className="chars-lane-sticky">
                  <div className="chars-col-label" style={{ width: 200 }}>CHARACTER</div>
                  {laneView === 'heat' && <div className="chars-col-label" style={{ width: 92 }}>ROLE</div>}
                </div>
                {laneView === 'grid' ? (
                  <div className="chars-cells" style={{ gridTemplateColumns: gridCols }}>
                    {chapters.map((_, i) => (
                      <div key={i} className="chars-ch-label">{i + 1}</div>
                    ))}
                  </div>
                ) : (
                  <div className="chars-heat-scale" style={{ width: heatWidth }}>
                    <span>CH 1</span><span>CH {chapterCount}</span>
                  </div>
                )}
              </div>
              {sorted.map(c => {
                const color = characterColor(c.name)
                const on = c.id === selectedId
                return (
                  <div
                    key={c.id}
                    className={`chars-row${on ? ' selected' : ''}`}
                    onClick={() => pickRow(c.id)}
                  >
                    <div className="chars-lane-sticky">
                      <div className="chars-name-cell">
                        <span className="chars-dot" style={{ background: color }} />
                        <span className="chars-name">{c.name}</span>
                        {c.id === narratorId && <span className="chars-narrator-badge" title="Credited with the story's first-person narration">NARRATOR</span>}
                        {c.detection_status === 'review' && <span className="chars-review-badge" title="Detection is uncertain; verify this story entity">REVIEW</span>}
                        <span className="chars-mentions">{c.mention_count || ''}</span>
                      </div>
                      {laneView === 'heat' && (
                        <select
                          className="chars-role-select"
                          value={c.role || 'minor'}
                          onClick={e => e.stopPropagation()}
                          onChange={e => updateCharacter({ ...c, role: e.target.value as CharacterRole })}
                        >
                          <option value="protagonist">Protagonist</option>
                          <option value="antagonist">Antagonist</option>
                          <option value="supporting">Supporting</option>
                          <option value="minor">Minor</option>
                          <option value="other">Other</option>
                        </select>
                      )}
                    </div>
                    {laneView === 'grid' ? (
                      <div className="chars-cells" style={{ gridTemplateColumns: gridCols }}>
                        {chapters.map((_, i) => {
                          const v = c.chapter_mentions?.[i] || 0
                          return (
                            <div
                              key={i}
                              className="chars-cell"
                              title={`${chapterName(book, i)} · ${v} ${v === 1 ? 'mention' : 'mentions'}`}
                              style={{ background: v > 0 ? hexToRgba(color, cellAlpha(v)) : (on ? 'rgba(255,255,255,0.07)' : EMPTY_CELL) }}
                            />
                          )
                        })}
                      </div>
                    ) : (
                      <div className="chars-heat" style={{ gridTemplateColumns: heatCols, width: heatWidth }}>
                        {chapters.map((_, i) => {
                          const v = c.chapter_mentions?.[i] || 0
                          return (
                            <div
                              key={i}
                              title={`${chapterName(book, i)} · ${v} ${v === 1 ? 'mention' : 'mentions'}`}
                              style={{ background: v > 0 ? hexToRgba(color, Math.min(0.92, 0.15 + v * 0.09)) : EMPTY_CELL }}
                            />
                          )
                        })}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </div>

        {(selected || adding) && (
          <aside className="chars-pane">
            {adding ? (
              <CharacterForm
                char={null}
                onSave={c => { addCharacter(c); setAdding(false); setSelectedId(c.id) }}
                onCancel={() => setAdding(false)}
              />
            ) : editing && selected ? (
              <CharacterForm
                char={selected}
                onSave={c => { updateCharacter(c); setEditing(false) }}
                onCancel={() => setEditing(false)}
              />
            ) : splitting && selected ? (
              <SplitPanel
                book={book}
                char={selected}
                onDone={() => setSplitting(false)}
                onSplit={splitEntity}
              />
            ) : selected ? (
              <DetailPane
                book={book}
                char={selected}
                charMap={charMap}
                relationships={relationships}
                events={events}
                entityBacked={entityIds.has(selected.id)}
                onSelect={setSelectedId}
                onEdit={() => setEditing(true)}
                onConfirm={() => updateCharacter({ ...selected, detection_status: 'accepted' })}
                onSplit={() => setSplitting(true)}
                onMerge={() => setMergeFrom(selected.id)}
                onDelete={() => { deleteCharacter(selected.id); setSelectedId(null) }}
                onJump={jumpToChapter}
                narratorId={narratorId}
                onSetNarrator={id => void assignNarrator(id)}
                onClearNarrator={() => void clearNarrator()}
              />
            ) : null}
          </aside>
        )}
      </div>

      {mergeFrom && charMap.has(mergeFrom) && (
        <MergeCharacterModal
          source={charMap.get(mergeFrom)!}
          candidates={characters.filter(character => character.id !== mergeFrom && entityIds.has(character.id))}
          onMerge={doMerge}
          onClose={() => setMergeFrom(null)}
        />
      )}
    </div>
  )
}
