import { parseMarkdown } from '../utils/markdownRenderer.js'

self.onmessage = ({ data: { id, text } }) => {
  try {
    self.postMessage({ id, html: parseMarkdown(text) })
  } catch (error) {
    self.postMessage({ id, error: error?.message || 'Markdown rendering failed' })
  }
}
