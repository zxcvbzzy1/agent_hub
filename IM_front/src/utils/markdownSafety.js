import DOMPurify from 'dompurify'

const PURIFY_OPTS = { USE_PROFILES: { html: true }, ADD_ATTR: ['target', 'rel', 'class'] }

// All generated HTML, including Worker output, passes through this boundary.
export function sanitizeMarkdown(html) {
  return DOMPurify.sanitize(html, PURIFY_OPTS)
}
