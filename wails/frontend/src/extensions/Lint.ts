import { Extension } from '@tiptap/core'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import type { EditorView } from '@tiptap/pm/view'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import { lintBlocks, onLintInvalidated, type LintIssue } from '../services/lintClient'
import { useLintStore, type LintedBlock } from '../store/lintStore'

export const LintPluginKey = new PluginKey<DecorationSet>('lint')

/** The text the lint offsets are valid against, shared with the editor's
 * context menu so the underline and the menu agree on positions. Analyze
 * whole blocks, not text nodes: a mark boundary mid-sentence would otherwise
 * start a "paragraph" for the sentence-capitalization rule. A leaf node
 * stands in as one space so offsets stay aligned. */
export function blockText(node: ProseMirrorNode): string {
  return node.textBetween(0, node.content.size, undefined, ' ')
}

export const Lint = Extension.create({
  name: 'lint',

  addProseMirrorPlugins() {
    // Results are keyed by block text: placement walks the current document,
    // so a result is valid wherever that exact text sits, edits included. A
    // block whose text changed while its request was in flight simply misses
    // the cache and stays dirty for the next tick — out-of-order responses
    // cannot misplace an underline because no positions are ever stored.
    const cache = new Map<string, LintIssue[]>()
    const pending = new Set<string>()

    const buildDecorations = (doc: ProseMirrorNode): DecorationSet => {
      const decorations: Decoration[] = []
      doc.descendants((node, pos) => {
        if (!node.isTextblock) return
        const issues = cache.get(blockText(node))
        if (issues) {
          for (const issue of issues) {
            decorations.push(Decoration.inline(pos + 1 + issue.from, pos + 1 + issue.to, {
              class: issue.kind === 'style' ? 'style-error'
                : issue.kind === 'spelling' ? 'spelling-error' : 'grammar-error',
              title: issue.message,
            }))
          }
        }
        return false
      })
      return DecorationSet.create(doc, decorations)
    }

    // The shared catalog: the Proofread walk and the context menu read what
    // the underlines show, from here. Sweeps cache entries the chapter no
    // longer contains.
    const publishCatalog = (doc: ProseMirrorNode) => {
      const blocks: LintedBlock[] = []
      const current = new Set<string>()
      doc.descendants((node, pos) => {
        if (!node.isTextblock) return
        const text = blockText(node)
        current.add(text)
        const issues = cache.get(text)
        if (issues) blocks.push({ blockFrom: pos, text, issues })
        return false
      })
      for (const text of cache.keys()) {
        if (!current.has(text) && !pending.has(text)) cache.delete(text)
      }
      useLintStore.getState().setBlocks(blocks)
    }

    return [
      new Plugin<DecorationSet>({
        key: LintPluginKey,
        state: {
          init: (_, { doc }) => buildDecorations(doc),
          apply: (transaction, decorations, _oldState, newState) => {
            if (transaction.getMeta(LintPluginKey)) return buildDecorations(newState.doc)
            return transaction.docChanged
              ? decorations.map(transaction.mapping, transaction.doc)
              : decorations
          },
        },
        props: {
          decorations(state) {
            return LintPluginKey.getState(state)
          },
        },
        view(editorView) {
          let refreshTimer: ReturnType<typeof setTimeout> | null = null

          const scheduleRefresh = () => {
            if (refreshTimer) clearTimeout(refreshTimer)
            refreshTimer = setTimeout(() => {
              refreshTimer = null
              refresh()
            }, 180)
          }

          const requestMissing = (view: EditorView) => {
            const missing: string[] = []
            view.state.doc.descendants(node => {
              if (!node.isTextblock) return
              const text = blockText(node)
              if (text && !cache.has(text) && !pending.has(text)) {
                pending.add(text)
                missing.push(text)
              }
              return false
            })
            if (!missing.length) return
            void lintBlocks(missing.map((text, index) => ({ id: String(index), text })))
              .then(({ stale, results }) => {
                for (const text of missing) pending.delete(text)
                if (view.isDestroyed) return
                if (stale) {
                  scheduleRefresh()
                  return
                }
                for (const result of results) {
                  const text = missing[Number(result.id)]
                  if (text !== undefined) cache.set(text, result.issues)
                }
                view.dispatch(view.state.tr.setMeta(LintPluginKey, true))
                publishCatalog(view.state.doc)
              })
              .catch(() => {
                for (const text of missing) pending.delete(text)
              })
          }

          const refresh = () => {
            if (editorView.isDestroyed) return
            requestMissing(editorView)
            editorView.dispatch(editorView.state.tr.setMeta(LintPluginKey, true))
            publishCatalog(editorView.state.doc)
          }

          const unsubscribe = onLintInvalidated(() => {
            cache.clear()
            scheduleRefresh()
          })

          // Every mount lints the whole chapter: results do not survive an
          // editor teardown, so the rebuilt editor repopulates the underlines
          // and the sidebar without waiting for an edit.
          refresh()

          return {
            update(view, previousState) {
              if (view.state.doc !== previousState.doc) scheduleRefresh()
            },
            destroy() {
              if (refreshTimer) clearTimeout(refreshTimer)
              unsubscribe()
              useLintStore.getState().clear()
            },
          }
        },
      }),
    ]
  },
})
