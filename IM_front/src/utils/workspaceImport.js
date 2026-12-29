export const defaultWorkspaceLimits = { file_bytes: 20 * 1024 * 1024, total_bytes: 200 * 1024 * 1024, files: 5000 }

const validPath = path => Boolean(path) && !/[\\:\0]/.test(path)
  && path.split('/').every(part => part && part !== '.' && part !== '..')

/** 检查要导入的文件并生成清单。空目录不会导入。 */
export function workspaceManifest(files, limits = defaultWorkspaceLimits) {
  if (!files.length) throw new Error('目录里没有文件')
  checkLimits(files, limits)
  const paths = files.map(item => item.path)
  if (!paths.every(validPath)) throw new Error('目录包含无效相对路径')
  if (new Set(paths).size !== paths.length) throw new Error('目录包含重复目标路径')
  return { paths }
}

function checkLimits(files, limits) {
  if (files.length > limits.files) throw new Error('目录里的文件数量超过上限')
  if (files.some(item => item.file.size > limits.file_bytes)) throw new Error('目录里有文件超过大小上限')
  if (files.reduce((sum, item) => sum + item.file.size, 0) > limits.total_bytes) throw new Error('目录总大小超过上限')
}

const readBatch = reader => new Promise((resolve, reject) => reader.readEntries(resolve, reject))
const readFile = entry => new Promise((resolve, reject) => entry.file(resolve, reject))

export async function collectDirectoryDrop(items, limits = defaultWorkspaceLimits, signal) {
  // 拖放内容只在事件处理期间可读，所以要先同步取出全部条目。
  const entries = Array.from(items).filter(item => item.kind === 'file').map(item => item.getAsEntry?.() || item.webkitGetAsEntry?.())
  if (!entries.length || entries.some(entry => !entry?.isDirectory)) throw new Error('请拖入文件夹；也可点击选择文件夹')
  const files = []
  async function visit(entry, parent = '') {
    if (signal?.aborted) throw new Error('目录导入已取消')
    const path = parent + entry.name
    if (!entry.isDirectory) {
      files.push({ path, file: await readFile(entry) })
      checkLimits(files, limits)
      return
    }
    const reader = entry.createReader()
    for (let batch = await readBatch(reader); batch.length; batch = await readBatch(reader)) {
      for (const child of batch) await visit(child, `${path}/`)
    }
  }
  for (const entry of entries) await visit(entry)
  return { files, ...workspaceManifest(files, limits) }
}

export function workspaceForm(imported) {
  const form = new FormData()
  form.append('manifest', JSON.stringify({ paths: imported.paths }))
  for (const item of imported.files) form.append('files', item.file, item.file.name)
  return form
}
