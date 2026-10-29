import type { Editor } from '@tiptap/core'
import { lintBlocks } from './lintClient'
import { blockText } from '../extensions/Lint'

/**
 * Applies every typography fix in the chapter — straight quotes curled,
 * typed ellipses and double hyphens converted — as one transaction, so a
 * single undo reverts the whole sweep. Returns how many fixes were applied.
 *
 * The issues come from the same engine the underlines use (blockText keeps
 * the offsets aligned), applied back to front so earlier fixes cannot shift
 * later ones. If the writer edits during the round trip, the sweep re-lints
 * once against the new text instead of applying stale positions.
 */
export async function fixChapterTypography(editor: Editor): Promise<number> {
  for (let attempt = 0; attempt < 2; attempt++) {
    const docAtSend = editor.state.doc
    const blocks: { pos: number; text: string }[] = []
    docAtSend.descendants((node, pos) => {
      if (!node.isTextblock) return
      const text = blockText(node)
      if (text) blocks.push({ pos, text })
      return false
    })
    if (blocks.length === 0) return 0

    const { results } = await lintBlocks(
      blocks.map((block, index) => ({ id: String(index), text: block.text })),
      'typography',
    )
    if (editor.isDestroyed) return 0
    if (editor.state.doc !== docAtSend) continue

    const fixes: { from: number; to: number; text: string }[] = []
    for (const result of results) {
      const block = blocks[Number(result.id)]
      if (!block) continue
      for (const issue of result.issues) {
        if (!issue.replacements.length) continue
        fixes.push({
          from: block.pos + 1 + issue.from,
          to: block.pos + 1 + issue.to,
          text: issue.replacements[0],
        })
      }
    }
    if (fixes.length === 0) return 0

    const transaction = editor.state.tr
    for (const fix of fixes.sort((left, right) => right.from - left.from)) {
      transaction.insertText(fix.text, fix.from, fix.to)
    }
    editor.view.dispatch(transaction)
    return fixes.length
  }
  return 0
}
