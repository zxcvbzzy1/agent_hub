// 把等待用户允许的操作整理成容易看懂的内容。

const FILE_OPERATIONS = { write: '写入文件', append: '追加内容', edit: '修改文件', apply_patch: '应用补丁' }
const text = value => typeof value === 'string' ? value : JSON.stringify(value, null, 2)

function fileRows(value) {
  const operation = value.operation || ''
  const params = value[operation] || {}
  const { path, content, patch, old_string: before, new_string: after, ...rest } = params
  return [
    ['操作', FILE_OPERATIONS[operation] || operation], ['文件', path], ['内容', content ?? patch], ['原来的内容', before], ['改为', after],
    ['其他参数', Object.keys(rest).length ? rest : null],
  ]
}

function deployRows(value) {
  return [
    ['方式', value.kind === 'command' ? '启动一个后台服务' : '托管网页'], ['标题', value.title], ['目录', value.source_dir],
    ['启动命令', value.command], ['入口文件', value.entry], ['文件', value.files && Object.keys(value.files).join('\n')],
    ['环境变量', value.env && Object.keys(value.env).length ? value.env : null],
  ]
}

const builders = { file: fileRows, deploy: deployRows, bash: value => [['命令', value.command]] }

/** 返回 { label, value } 列表。没有登记的工具显示完整参数。 */
export function approvalRows(item) {
  const value = item.arguments || {}
  const build = builders[item.tool_name] || (() => [['参数', value]])
  const rows = build(value).filter(([, content]) => content !== undefined && content !== null && content !== '')
  return (rows.length ? rows : [['参数', value]]).map(([label, content]) => ({ label, value: text(content) }))
}
