import { describe, expect, it, vi } from 'vitest'
import { getSchema } from '@tiptap/core'
import type { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { EditorState, type Transaction } from '@tiptap/pm/state'
import type { StyleFinding } from '../types/draftline'
import type { LintIssue } from './lintClient'
import type { LintedBlock } from '../store/lintStore'
import { fixChapterTypography } from './typographyFix'
import { collectDetections, detectionKey, globalChapterIndex, isTypographyRule, typographyFixableCount } from './proofread'

// The lint rules live in Go (internal/lint, with their own parity tests);
// these tests exercise the merging, keying, and async application around
// them, so the mock lints just enough typography to drive the sweep.
vi.mock('./lintClient', () => ({
  lintBlocks: async (blocks: { id: string; text: string }[]) => ({
    epoch: 1,
    stale: false,
    spellReady: false,
    results: blocks.map(block => ({ id: block.id, issues: fakeTypographyIssues(block.text) })),
  }),
  onLintInvalidated: () => () => {},
}))

function fakeTypographyIssues(text: string): LintIssue[] {
  const issues: LintIssue[] = []
  let doubleQuoteOpen = true
  for (let i = 0; i < text.length; i++) {
    if (text[i] === '"') {
      issues.push(styleIssue('straight-quote', i, i + 1, doubleQuoteOpen ? '“' : '”'))
      doubleQuoteOpen = !doubleQuoteOpen
    } else if (text[i] === "'") {
      issues.push(styleIssue('straight-quote', i, i + 1, '’'))
    }
  }
  for (const [pattern, rule, fix] of [[/\.{3,}/g, 'ellipsis', '…'], [/--/g, 'double-hyphen', '—']] as const) {
    for (const match of text.matchAll(pattern)) {
      issues.push(styleIssue(rule, match.index!, match.index! + match[0].length, fix))
    }
  }
  return issues.sort((left, right) => left.from - right.from)
}

function styleIssue(rule: string, from: number, to: number, fix: string): LintIssue {
  return { rule, kind: 'style', from, to, message: rule, replacements: [fix] }
}

const schema = getSchema([StarterKit])

function docOf(...paragraphs: string[]) {
  return schema.nodeFromJSON({
    type: 'doc',
    content: paragraphs.map(text => ({
      type: 'paragraph',
      content: text ? [{ type: 'text', text }] : [],
    })),
  })
}

function editorOf(...paragraphs: string[]): Editor {
  return { state: { doc: docOf(...paragraphs) } } as unknown as Editor
}

/** An editor whose dispatch applies, for exercising the typography sweep. */
function liveEditorOf(...paragraphs: string[]): Editor {
  let state = EditorState.create({ doc: docOf(...paragraphs) })
  return {
    get state() { return state },
    view: {
      dispatch(tr: Transaction) { state = state.apply(tr) },
    },
  } as unknown as Editor
}

/** The catalog the Lint extension would publish for these paragraphs: one
 * linted block per paragraph, with the supplied issues. */
function lintedFor(editor: Editor, issuesByText: Record<string, LintIssue[]>): LintedBlock[] {
  const blocks: LintedBlock[] = []
  editor.state.doc.descendants((node, pos) => {
    if (!node.isTextblock) return
    const text = node.textBetween(0, node.content.size, undefined, ' ')
    blocks.push({ blockFrom: pos, text, issues: issuesByText[text] ?? [] })
    return false
  })
  return blocks
}

function grammarIssue(rule: string, from: number, to: number, replacement: string): LintIssue {
  return { rule, kind: 'grammar', from, to, message: rule, replacements: [replacement] }
}

describe('collectDetections', () => {
  const sentence = 'He said "its been a long day..." and left.'
  const sentenceIssues: LintIssue[] = [
    grammarIssue('its-contraction', sentence.indexOf('its'), sentence.indexOf('its') + 3, 'it’s'),
    ...fakeTypographyIssues(sentence),
  ].sort((left, right) => left.from - right.from)

  it('collects grammar and style issues in reading order with context', () => {
    const editor = editorOf(sentence)
    const detections = collectDetections(editor, [], lintedFor(editor, { [sentence]: sentenceIssues }))
    const rules = detections.map(detection => detection.rule)
    expect(rules).toContain('its-contraction')
    expect(rules).toContain('straight-quote')
    expect(rules).toContain('ellipsis')
    for (let i = 1; i < detections.length; i++) {
      expect(detections[i].from).toBeGreaterThanOrEqual(detections[i - 1].from)
    }
    const its = detections.find(detection => detection.rule === 'its-contraction')!
    expect(its.text).toBe('its')
    expect(its.before.endsWith('"')).toBe(true)
  })

  it('matches linted blocks by text, not position, so a stale catalog still places correctly', () => {
    const editor = editorOf('An untouched opening paragraph.', sentence)
    // The catalog was published when the sentence sat in a different block.
    const staleCatalog: LintedBlock[] = [{ blockFrom: 0, text: sentence, issues: sentenceIssues }]
    const detections = collectDetections(editor, [], staleCatalog)
    const its = detections.find(detection => detection.rule === 'its-contraction')!
    expect(editor.state.doc.textBetween(its.from, its.to)).toBe('its')
  })

  it('folds placed backend findings into the walk', () => {
    const editor = editorOf('The lantern guttered. A second lantern answered.')
    const finding: StyleFinding = {
      id: 'x1', rule: 'echo-word', severity: 'suggestion', chapter_index: 0,
      start_offset: 0, end_offset: 0, message: 'echo', snippet: 'lantern',
      prefix: 'second ', suffix: ' answered',
    }
    const detections = collectDetections(editor, [finding], [])
    const echo = detections.find(detection => detection.rule === 'echo-word')
    expect(echo?.finding?.id).toBe('x1')
    expect(echo?.before.endsWith('second ')).toBe(true)
  })

  it('counts what the typography fix would resolve', () => {
    const text = 'He paused--then "stopped" and waited...'
    const editor = editorOf(text)
    const detections = collectDetections(editor, [], lintedFor(editor, { [text]: fakeTypographyIssues(text) }))
    expect(typographyFixableCount(detections)).toBe(4)
  })
})

describe('detection keys and chapter indexing', () => {
  const its = 'Its been a day.'
  const itsIssues = [grammarIssue('its-contraction', 0, 3, 'It’s')]

  it('keys are stable across position shifts', () => {
    const editorA = editorOf(its)
    const [a] = collectDetections(editorA, [], lintedFor(editorA, { [its]: itsIssues }))
    const editorB = editorOf('Filler before it.', its)
    const [b] = collectDetections(editorB, [], lintedFor(editorB, { [its]: itsIssues }))
    expect(a.rule).toBe('its-contraction')
    expect(detectionKey(a)).not.toBe('')
    // Same flagged text and local context, different positions — same key.
    expect(detectionKey({ ...a, from: 99, to: 102 })).toBe(detectionKey(a))
    expect(b.from).not.toBe(a.from)
  })

  it('maps sections onto the analysis chapter walk', () => {
    expect(globalChapterIndex('front_matter', 1, 2, 5)).toBe(1)
    expect(globalChapterIndex('body', 3, 2, 5)).toBe(5)
    expect(globalChapterIndex('back_matter', 0, 2, 5)).toBe(7)
    expect(globalChapterIndex('copyright', 0, 2, 5)).toBe(-1)
  })

  it('assigns a unique list key to every detection, even repeated contexts', () => {
    const text = '"word" "word" "word" "word"'
    const editor = editorOf(text)
    const detections = collectDetections(editor, [], lintedFor(editor, { [text]: fakeTypographyIssues(text) }))
    const keys = detections.map(detection => detection.key)
    expect(new Set(keys).size).toBe(keys.length)
  })
})

describe('fixChapterTypography', () => {
  it('clears every typography detection it reports fixing', async () => {
    const paragraphs = [
      '"Run," she said. "Its late..."',
      "He paused--then 'stopped' and waited...",
      'A page of dialogue: ' + '"word" '.repeat(50),
    ]
    const editor = liveEditorOf(...paragraphs)
    const before = paragraphs.reduce((count, text) => count + fakeTypographyIssues(text).length, 0)
    expect(before).toBeGreaterThan(100)
    expect(await fixChapterTypography(editor)).toBe(before)
    const remaining = [] as LintIssue[]
    editor.state.doc.descendants(node => {
      if (!node.isTextblock) return
      remaining.push(...fakeTypographyIssues(node.textBetween(0, node.content.size, undefined, ' ')))
      return false
    })
    expect(remaining).toEqual([])
  })

  it('applies nothing when the chapter has no typography issues', async () => {
    const editor = liveEditorOf('A clean paragraph with curly quotes — “done.”')
    expect(await fixChapterTypography(editor)).toBe(0)
  })
})

describe('isTypographyRule', () => {
  it('names exactly the rules the one-click fix resolves', () => {
    expect(isTypographyRule('straight-quote')).toBe(true)
    expect(isTypographyRule('ellipsis')).toBe(true)
    expect(isTypographyRule('double-hyphen')).toBe(true)
    expect(isTypographyRule('its-contraction')).toBe(false)
  })
})
