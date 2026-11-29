// Code highlighting in the site's own palette: ink and greys, with one warm
// tone for strings. No blue.

function theme(name: string, type: 'light' | 'dark', c: Record<string, string>) {
  return {
    name,
    type,
    colors: { 'editor.foreground': c.ink, 'editor.background': c.bg },
    tokenColors: [
      { settings: { foreground: c.ink } },
      { scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: c.sub, fontStyle: 'italic' } },
      { scope: ['string', 'string.quoted', 'string.template'], settings: { foreground: c.warm } },
      { scope: ['constant.numeric', 'constant.language', 'constant.character'], settings: { foreground: c.warm } },
      {
        scope: ['keyword', 'storage', 'storage.type', 'keyword.control', 'support.function.builtin'],
        settings: { foreground: c.ink, fontStyle: 'bold' },
      },
      { scope: ['entity.name.function', 'support.function', 'entity.name.command'], settings: { foreground: c.ink } },
      { scope: ['variable', 'variable.other', 'variable.parameter'], settings: { foreground: c.body } },
      { scope: ['punctuation', 'keyword.operator'], settings: { foreground: c.sub } },
      { scope: ['entity.name.tag', 'support.type.property-name', 'entity.other.attribute-name'], settings: { foreground: c.body } },
    ],
  }
}

export const codeLight = theme('zerodesk-light', 'light', {
  bg: '#f5f5f7',
  ink: '#1c1b19',
  body: '#3a3a3c',
  sub: '#6e6e73',
  warm: '#8a4b1f',
})

export const codeDark = theme('zerodesk-dark', 'dark', {
  bg: '#2a2a2c',
  ink: '#f5f5f7',
  body: '#d9d9de',
  sub: '#a1a1a6',
  warm: '#e0a77a',
})
