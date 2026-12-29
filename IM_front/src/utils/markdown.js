// Synchronous compatibility API for pages outside the chat timeline.
import { parseMarkdown } from './markdownRenderer.js'
import { sanitizeMarkdown } from './markdownSafety.js'
import 'highlight.js/styles/github.css'
import '@/assets/markdown.css'
export { looksLikeMarkdownDoc } from './markdownDocument.js'

export function renderMarkdown(text) {
  if (text == null || text === '') return ''
  try { return sanitizeMarkdown(parseMarkdown(text)) } catch { return '' }
}

export function renderMarkdownInline(text) {
  if (text == null || text === '') return ''
  try { return sanitizeMarkdown(parseMarkdown(text, true)) } catch { return '' }
}
