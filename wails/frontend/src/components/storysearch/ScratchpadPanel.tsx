// The Planner's scratchpad, reachable from the writing window: notes on the
// left, the note on the right, editable in place. It is the same notes the
// Planner shows, stored in planner.json, so a note written here is the note
// Propose Cards reads. Nothing here touches the manuscript.

import { useState } from 'react'
import { useShallow } from 'zustand/react/shallow'
import { useBookStore } from '../../store/bookStore'
import { useAppStore } from '../../store/appStore'
import { usePlannerStore } from '../../store/plannerStore'
import { countWords, ensurePlanner, groupedNotes, relativeStamp, scratchFontPx, SCRATCH_FONT_MIN, SCRATCH_FONT_MAX } from '../planner/plannerModel'
import type { BookData } from '../../types/draftline'
import type { PlannerNote } from '../../types/planner'

interface Props {
  book: BookData
}

export default function ScratchpadPanel({ book }: Props) {
  const { noteId, setNoteId, newNote, updateNote, noteMono, toggleNoteMono } = usePlannerStore(useShallow(s => ({
    noteId: s.noteId, setNoteId: s.setNoteId, newNote: s.newNote,
    updateNote: s.updateNote, noteMono: s.noteMono, toggleNoteMono: s.toggleNoteMono,
  })))
  const setViewMode = useBookStore(s => s.setViewMode)
  const { fontSetting, saveSettings } = useAppStore(useShallow(s => ({ fontSetting: s.settings.scratchpad_font_size, saveSettings: s.saveSettings })))
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set())
  const planner = ensurePlanner(book)
  const groups = groupedNotes(planner.notes)
  const notes = groups.flatMap(g => g.notes)
  const note = notes.find(n => n.id === noteId) ?? notes[0] ?? null

  const fontPx = scratchFontPx(fontSetting)
  const stepFont = (delta: number) => {
    const current = fontPx || 13
    const next = Math.min(SCRATCH_FONT_MAX, Math.max(SCRATCH_FONT_MIN, current + delta))
    void saveSettings({ scratchpad_font_size: String(next) })
  }

  const toggleGroup = (name: string) => {
    setCollapsed(previous => {
      const next = new Set(previous)
      if (next.has(name)) next.delete(name)
      else next.add(name)
      return next
    })
  }

  if (!notes.length) {
    return (
      <div className="story-search-empty">
        <p>No notes yet. The scratchpad is for ideas you may or may not use.</p>
        <button type="button" className="dialog-btn" onClick={() => newNote()}>New note</button>
      </div>
    )
  }

  const noteRow = (n: PlannerNote) => {
    const snippet = (n.body.split('\n').find(l => l.trim() && !/^#/.test(l)) ?? 'Empty').replace(/^[-*]\s+/, '')
    return (
      <button
        type="button"
        key={n.id}
        className={`scratchpad-dock-row${n.id === note?.id ? ' active' : ''}`}
        onClick={() => setNoteId(n.id)}
      >
        <span className="scratchpad-dock-row-title">{n.title || 'Untitled note'}</span>
        <span className="scratchpad-dock-row-snippet">{snippet}</span>
        <span className="scratchpad-dock-row-meta">{countWords(n.body)} words · {relativeStamp(n.updated)}</span>
      </button>
    )
  }

  return (
    <div className="scratchpad-dock">
      <div className="scratchpad-dock-list">
        <div className="scratchpad-dock-list-head">
          <span className="chapter-section-label">Notes</span>
          <button type="button" className="pl-side-add" title="New note" onClick={() => newNote()}>+</button>
        </div>
        {groups.map((group, index) => group.name ? (
          <div key={`g-${group.name}`}>
            <button type="button" className="scratchpad-dock-group" onClick={() => toggleGroup(group.name)}>
              <span className="scratchpad-dock-group-arrow">{collapsed.has(group.name) ? '▸' : '▾'}</span>
              {group.name}
              <span className="scratchpad-dock-group-count">{group.notes.length}</span>
            </button>
            {!collapsed.has(group.name) && group.notes.map(noteRow)}
          </div>
        ) : (
          <div key={`u-${index}`}>{group.notes.map(noteRow)}</div>
        ))}
      </div>

      <div className="scratchpad-dock-body">
        {note && (
          <>
            <div className="scratchpad-dock-bar">
              <input
                className="scratchpad-dock-title"
                value={note.title}
                placeholder="Untitled note"
                readOnly={!!note.system}
                onChange={e => { if (!note.system) updateNote(note.id, { title: e.target.value }) }}
              />
              {!note.system && (
                <input
                  className="scratchpad-dock-groupname"
                  value={note.group ?? ''}
                  placeholder="Group"
                  title="Notes sharing a group name are listed together"
                  onChange={e => updateNote(note.id, { group: e.target.value })}
                />
              )}
              <button type="button" className="toolbar-btn" title="Smaller text" onClick={() => stepFont(-1)}>A−</button>
              <button type="button" className="toolbar-btn" title="Larger text" onClick={() => stepFont(1)}>A+</button>
              <button
                type="button"
                className={`toolbar-btn${noteMono ? ' active' : ''}`}
                title="Monospace"
                onClick={toggleNoteMono}
              >
                Mono
              </button>
              <button
                type="button"
                className="toolbar-btn"
                title="Open this note in the Planner"
                onClick={() => { setNoteId(note.id); usePlannerStore.setState({ view: 'scratch', panelOpen: true }); setViewMode('planner') }}
              >
                Open in Planner
              </button>
            </div>
            <textarea
              className={`scratchpad-dock-text${noteMono ? ' mono' : ''}`}
              style={fontPx ? { fontSize: `${fontPx}px` } : undefined}
              value={note.body}
              onChange={e => updateNote(note.id, { body: e.target.value })}
              placeholder="Write anything. Nothing here touches the manuscript."
              spellCheck={false}
            />
          </>
        )}
      </div>
    </div>
  )
}
