// 判断一个 document 产物是否应按 markdown 渲染：依据 format / mime_type / 文件后缀，
// 「明显不是 markdown 的其它格式」（py/js/json 等）保持原样的纯文本/代码预览。
export function looksLikeMarkdownDoc(artifact = {}) {
  const fmt = String(artifact.format || '').toLowerCase()
  const mime = String(artifact.mime_type || '').toLowerCase()
  const fp = String(artifact.file_path || artifact?.metadata?.file_path || '').toLowerCase()
  return (
    fmt === 'md' ||
    fmt === 'markdown' ||
    mime.includes('markdown') ||
    fp.endsWith('.md') ||
    fp.endsWith('.markdown')
  )
}
