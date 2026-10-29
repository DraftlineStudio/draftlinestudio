// Word normalization for the personal dictionary and project names. The
// checks themselves run in Go (internal/speller), which mirrors these rules;
// this copy exists so menus and the settings dialog can render and dedupe
// entries synchronously.

export type SpellLanguage = 'en_US' | 'en_GB' | 'en_CA' | 'en_AU'

const apostrophePattern = /[’‘ʼ＇]/g
// Latin script (not bare ASCII) so accented prose — café, naïve, fiancée —
// keeps whole words instead of splitting at the diacritic.
export const spellWordPattern = /\p{Script=Latin}+(?:['’‘ʼ＇]\p{Script=Latin}+)*/gu

export function normalizeSpellWord(word: string): string {
  return word.replace(apostrophePattern, "'")
}

function cleanWord(word: string): string {
  return normalizeSpellWord(word).replace(/^[^\p{Script=Latin}0-9]+|[^\p{Script=Latin}0-9]+$/gu, '')
}

/** The form personal-dictionary entries are stored under: cleaned, with a
 * trailing possessive removed. */
export function getDictionaryRoot(word: string): string {
  return cleanWord(word).replace(/'s$/i, '')
}

export function normalizeCustomDictionary(words: string[]): string[] {
  const normalized = new Map<string, string>()
  words.forEach(word => {
    const root = getDictionaryRoot(word.trim())
    if (root) normalized.set(root.toLocaleLowerCase(), root)
  })
  return [...normalized.values()].sort((left, right) => left.localeCompare(right))
}
