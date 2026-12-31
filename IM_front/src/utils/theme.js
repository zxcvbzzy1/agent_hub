// 颜色在 assets/base.css 里定义。这里把它们转成 Ant Design 主题，图表也从这里取色。
export function cssColor(name) {
  return getComputedStyle(document.documentElement).getPropertyValue(`--${name}`).trim()
}

const CHART_COLORS = ['chart-1', 'chart-2', 'chart-3', 'chart-4', 'chart-5', 'chart-6']

/** 图表分类色。按固定顺序取用，超过六类时用 chartOtherColor 合并成“其他”。 */
export function chartColors() { return CHART_COLORS.map(cssColor) }
export function chartOtherColor() { return cssColor('chart-other') }

function statusTokens(name, color) {
  return {
    [`color${name}`]: cssColor(color), [`color${name}Text`]: cssColor(color),
    [`color${name}Bg`]: cssColor(`${color}-soft`), [`color${name}Border`]: cssColor(`${color}-soft`),
  }
}

export function antdTheme() {
  const accent = cssColor('accent')
  const hover = cssColor('accent-hover')
  const soft = cssColor('accent-soft')
  return {
    token: {
      ...statusTokens('Success', 'success'), ...statusTokens('Warning', 'warning'),
      ...statusTokens('Error', 'danger'), ...statusTokens('Info', 'accent'), colorInfoBorder: cssColor('line-strong'),
      colorPrimary: accent, colorPrimaryHover: hover, colorPrimaryActive: accent,
      colorPrimaryBg: soft, colorPrimaryBgHover: soft, colorPrimaryBorder: cssColor('line-strong'),
      colorLink: accent, colorLinkHover: hover, colorLinkActive: accent,
      colorText: cssColor('text'), colorTextSecondary: cssColor('muted'), colorTextDescription: cssColor('muted'),
      colorBorder: cssColor('line-strong'), colorBorderSecondary: cssColor('line'),
      controlItemBgActive: soft, controlItemBgActiveHover: soft, controlItemBgHover: cssColor('hover'),
      controlOutline: 'rgba(38, 48, 61, 0.12)', borderRadius: 8,
    },
  }
}
