import js from '@eslint/js'
import vue from 'eslint-plugin-vue'
import globals from 'globals'

// 只检查错误和代码组织规范里的大小限制，不检查排版。
export default [
  { ignores: ['dist/**'] },
  js.configs.recommended,
  ...vue.configs['flat/essential'],
  {
    languageOptions: { globals: { ...globals.browser, ...globals.node } },
    rules: {
      'max-lines': ['error', 800],
      'max-lines-per-function': ['error', 80],
    },
  },
]
