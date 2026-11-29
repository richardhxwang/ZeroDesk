// Makes repository Markdown (README regions, docs/*.md) work when it is
// included into site pages with <!--@include: …-->.
//
// A page marks where included content comes from with a comment on its own
// line, followed by a blank line and the include:
//
//   <!-- source: README.md shift=1 -->
//
//   <!--@include: ../README.md#install-->
//
// Everything after the marker (until the next marker) is treated as text of
// that repository file: relative links and images are resolved against it,
// links to other included sections become site links, links to files that are
// not on the site go to GitHub, and headings move up by `shift` levels.

import fs from 'node:fs'
import path from 'node:path'
import MarkdownIt from 'markdown-it'
import GithubSlugger, { slug as githubSlug } from 'github-slugger'

export const GITHUB = 'https://github.com/richardhxwang/ZeroDesk'
const BRANCH = 'main'

const here = path.dirname(new URL(import.meta.url).pathname)
export const siteDir = path.resolve(here, '..')
export const repoRoot = path.resolve(siteDir, '..')

// Files that exist in two languages with the same structure.
const COUNTERPARTS: Record<string, string> = {
  'README.md': 'README.zh-CN.md',
  'docs/PRIVACY.md': 'docs/PRIVACY.zh-CN.md',
}
for (const [en, zh] of Object.entries(COUNTERPARTS)) COUNTERPARTS[zh] = en

const READMES: Record<string, string> = { 'README.md': '/', 'README.zh-CN.md': '/zh/' }

// Paragraphs that only switch language ("**English** | [简体中文](…)").
const LANGUAGE_LINK_TEXT = new Set(['English', '简体中文', '中文'])
// Table-of-contents sections, replaced on the site by the sidebar.
const CONTENTS_HEADINGS = new Set(['Contents', '目录'])

const MARKER_RE = /^<!--\s*source:\s*(\S+)(?:\s+shift=(\d))?\s*-->\s*$/
const INCLUDE_RE = /^<!--\s*@include:\s*(.*?)\s*-->\s*$/

export const slugify = (s: string) => githubSlug(s)

type Locale = 'root' | 'zh'
const localeOfPage = (relativePath: string): Locale => (relativePath.startsWith('zh/') ? 'zh' : 'root')
const localeOfFile = (file: string): Locale => (/\.zh-CN\.md$/.test(file) ? 'zh' : 'root')

const routeOf = (relativePath: string) =>
  '/' + relativePath.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '')

const posix = (p: string) => p.split(path.sep).join('/')

// ---------------------------------------------------------------------------
// Headings of repository files, with their GitHub anchors

interface Heading { line: number; text: string; ghSlug: string }

const parser = new MarkdownIt({ html: true })
const headingCache = new Map<string, { mtime: number; headings: Heading[] }>()

function inlineText(children: any[] | null): string {
  return (children || [])
    .filter((t) => t.type === 'text' || t.type === 'code_inline')
    .map((t) => t.content)
    .join('')
}

export function headingsOf(file: string): Heading[] {
  const abs = path.join(repoRoot, file)
  const mtime = fs.statSync(abs).mtimeMs
  const hit = headingCache.get(file)
  if (hit && hit.mtime === mtime) return hit.headings
  const tokens = parser.parse(fs.readFileSync(abs, 'utf8'), {})
  const slugger = new GithubSlugger()
  const headings: Heading[] = []
  tokens.forEach((t, i) => {
    if (t.type !== 'heading_open' || !t.map) return
    const text = inlineText(tokens[i + 1].children)
    headings.push({ line: t.map[0], text, ghSlug: slugger.slug(text) })
  })
  headingCache.set(file, { mtime, headings })
  return headings
}

// ---------------------------------------------------------------------------
// Which page shows which heading of which file

interface Target { route: string; slug?: string; locale: Locale }

interface AnchorMap {
  anchors: Map<string, Target[]> // "file#ghSlug" -> page and page anchor
  files: Map<string, Target[]> // "file" -> pages that include part of it
}

function listPages(dir = siteDir, prefix = ''): string[] {
  const out: string[] = []
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (e.name.startsWith('.') || e.name === 'node_modules' || e.name === 'public') continue
    const rel = prefix + e.name
    if (e.isDirectory()) out.push(...listPages(path.join(dir, e.name), rel + '/'))
    else if (e.name.endsWith('.md') && rel !== 'README.md') out.push(rel)
  }
  return out
}

function findRegion(lines: string[], name: string): [number, number] | null {
  const start = lines.findIndex((l) => l.trim() === `<!-- #region ${name} -->`)
  if (start < 0) return null
  const end = lines.findIndex((l, i) => i > start && l.trim() === `<!-- #endregion ${name} -->`)
  return [start + 1, end < 0 ? lines.length : end]
}

// Resolves an @include argument the way VitePress does: returns the repository
// file and the [start, end) line range it inserts.
function resolveInclude(pageAbs: string, arg: string): { file: string; range: [number, number] } | null {
  let rest = arg
  const range = rest.match(/\{(\d*),(\d*)\}$/)
  if (range) rest = rest.slice(0, -range[0].length)
  const region = rest.match(/#([\w-]+)$/)
  if (region) rest = rest.slice(0, -region[0].length)
  const abs = path.resolve(path.dirname(pageAbs), rest)
  if (!fs.existsSync(abs)) return null
  const lines = fs.readFileSync(abs, 'utf8').split(/\r?\n/)
  let lo = 0
  let hi = lines.length
  if (region) {
    const r = findRegion(lines, region[1])
    if (!r) return null
    ;[lo, hi] = r
  }
  if (range) {
    const a = range[1] ? parseInt(range[1], 10) - 1 : 0
    const b = range[2] ? parseInt(range[2], 10) : hi - lo
    hi = Math.min(hi, lo + b)
    lo = lo + a
  }
  return { file: posix(path.relative(repoRoot, abs)), range: [lo, hi] }
}

function push<K, V>(m: Map<K, V[]>, k: K, v: V) {
  const a = m.get(k)
  if (a) a.push(v)
  else m.set(k, [v])
}

function buildAnchorMap(): AnchorMap {
  const anchors = new Map<string, Target[]>()
  const files = new Map<string, Target[]>()
  for (const rel of listPages()) {
    const pageAbs = path.join(siteDir, rel)
    const route = routeOf(rel)
    const locale = localeOfPage(rel)
    const pageSlugger = new GithubSlugger()
    let headingsSeen = 0
    let pageTitle: string | null = null
    let inFence = false
    for (const line of fs.readFileSync(pageAbs, 'utf8').split(/\r?\n/)) {
      if (/^\s*(```|~~~)/.test(line)) inFence = !inFence
      if (inFence) continue
      const own = line.match(/^#{1,6}\s+(.*?)\s*#*\s*$/)
      if (own) {
        const text = inlineText(parser.parseInline(own[1], {})[0]?.children ?? null)
        pageSlugger.slug(text)
        if (!headingsSeen) pageTitle = text
        headingsSeen++
        continue
      }
      const inc = line.match(INCLUDE_RE)
      if (!inc) continue
      const r = resolveInclude(pageAbs, inc[1])
      if (!r) continue
      push(files, r.file, { route, locale })
      for (const h of headingsOf(r.file)) {
        if (h.line < r.range[0] || h.line >= r.range[1]) continue
        if (h.text === pageTitle) {
          // Dropped on the page (it repeats the page title): a link to it is a link to the page.
          push(anchors, `${r.file}#${h.ghSlug}`, { route, locale })
          continue
        }
        const slug = pageSlugger.slug(h.text)
        // A link to the page's first heading is a link to the page.
        push(anchors, `${r.file}#${h.ghSlug}`, { route, slug: headingsSeen++ ? slug : undefined, locale })
      }
    }
  }
  return { anchors, files }
}

let cached: { key: string; map: AnchorMap } | null = null
function anchorMap(): AnchorMap {
  // Rebuilt when any page or included file changes (dev server).
  const key = listPages()
    .map((p) => fs.statSync(path.join(siteDir, p)).mtimeMs)
    .concat(['README.md', 'README.zh-CN.md'].map((f) => fs.statSync(path.join(repoRoot, f)).mtimeMs))
    .join(',')
  if (!cached || cached.key !== key) cached = { key, map: buildAnchorMap() }
  return cached.map
}

// ---------------------------------------------------------------------------
// Link resolution

const pick = (list: Target[] | undefined, locale: Locale) =>
  list?.find((t) => t.locale === locale) ?? list?.[0]

function counterpartAnchor(file: string, ghSlug: string): [string, string] | null {
  const other = COUNTERPARTS[file]
  if (!other) return null
  const a = headingsOf(file)
  const b = headingsOf(other)
  const i = a.findIndex((h) => h.ghSlug === ghSlug)
  if (i < 0 || a.length !== b.length) return null
  return [other, b[i].ghSlug]
}

const warned = new Set<string>()
function warn(msg: string) {
  if (warned.has(msg)) return
  warned.add(msg)
  console.warn(`[repo-content] ${msg}`)
}

export function resolveLink(base: string, href: string, relativePath: string): string {
  if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith('//') || href.startsWith('/')) return href
  const hashAt = href.indexOf('#')
  const pathPart = hashAt < 0 ? href : href.slice(0, hashAt)
  let anchor = hashAt < 0 ? '' : href.slice(hashAt + 1)
  try { anchor = decodeURIComponent(anchor) } catch { /* keep as written */ }
  let file = pathPart ? path.posix.normalize(path.posix.join(path.posix.dirname(base), pathPart)) : base
  file = file.replace(/\/$/, '')
  const locale = localeOfPage(relativePath)
  const { anchors, files } = anchorMap()

  // Prefer the version of the file in the page's language.
  if (localeOfFile(file) !== locale && COUNTERPARTS[file]) {
    if (anchor) {
      const c = counterpartAnchor(file, anchor)
      if (c) [file, anchor] = c
    } else file = COUNTERPARTS[file]
  }

  if (anchor) {
    const t = pick(anchors.get(`${file}#${anchor}`), locale)
    if (t) return t.slug ? `${t.route}#${t.slug}` : t.route
  }
  if (READMES[file] !== undefined) {
    if (anchor) warn(`${relativePath}: ${href} (from ${base}) has no section on the site`)
    return locale === 'zh' ? '/zh/' : '/'
  }
  const page = pick(files.get(file), locale)
  if (page) {
    if (anchor) warn(`${relativePath}: ${href} (from ${base}) has no anchor on ${page.route}`)
    return page.route
  }
  const abs = path.join(repoRoot, file)
  if (!fs.existsSync(abs)) warn(`${relativePath}: ${href} (from ${base}) points to a missing file`)
  const kind = fs.existsSync(abs) && fs.statSync(abs).isDirectory() ? 'tree' : 'blob'
  return `${GITHUB}/${kind}/${BRANCH}/${file}${anchor ? '#' + encodeURIComponent(anchor) : ''}`
}

// Returns null for an image that is not in the repository yet; the page then
// leaves it out instead of failing the build.
function resolveImage(base: string, src: string, relativePath: string): string | null {
  if (/^[a-z][a-z0-9+.-]*:/i.test(src) || src.startsWith('/')) return src
  const file = path.posix.normalize(path.posix.join(path.posix.dirname(base), src))
  if (!fs.existsSync(path.join(repoRoot, file))) {
    warn(`${relativePath}: image ${src} (from ${base}) is missing; left out`)
    return null
  }
  const pageDir = path.dirname(path.join(siteDir, relativePath))
  const rel = posix(path.relative(pageDir, path.join(repoRoot, file)))
  return rel.startsWith('.') ? rel : './' + rel
}

// ---------------------------------------------------------------------------
// markdown-it plugin

export function repoContentPlugin(md: MarkdownIt) {
  md.core.ruler.after('inline', 'zerodesk-repo-content', (state) => {
    const relativePath: string | undefined = state.env?.relativePath
    if (!relativePath) return
    const tokens = state.tokens
    let base: string | null = null
    let shift = 0
    let pageTitle: string | null = null
    const drop = new Set<number>()

    for (let i = 0; i < tokens.length; i++) {
      const t = tokens[i]
      if (drop.has(i)) continue
      if (t.type === 'html_block') {
        const m = t.content.trim().match(MARKER_RE)
        if (m) {
          base = m[1]
          shift = m[2] ? parseInt(m[2], 10) : 0
          drop.add(i)
        }
        continue
      }
      if (!base) {
        if (t.type === 'heading_open' && pageTitle === null) pageTitle = inlineText(tokens[i + 1].children)
        continue
      }

      if (t.type === 'heading_open') {
        const text = inlineText(tokens[i + 1].children)
        if (text === pageTitle) {
          drop.add(i).add(i + 1).add(i + 2)
          continue
        }
        if (CONTENTS_HEADINGS.has(text)) {
          // Drop the heading and the list that follows it.
          let j = i
          for (; j < i + 3; j++) drop.add(j)
          if (tokens[j]?.type === 'bullet_list_open') {
            const level = tokens[j].level
            for (; j < tokens.length; j++) {
              drop.add(j)
              if (tokens[j].type === 'bullet_list_close' && tokens[j].level === level) break
            }
          }
          continue
        }
      }
      if ((t.type === 'heading_open' || t.type === 'heading_close') && shift) {
        const level = Math.max(1, parseInt(t.tag.slice(1), 10) - shift)
        t.tag = `h${level}`
        t.markup = '#'.repeat(level)
      }

      if (t.type === 'paragraph_open' && tokens[i + 1]?.type === 'inline') {
        const inline = tokens[i + 1]
        const kids = inline.children || []
        const linkTexts = kids
          .map((k, j) => (k.type === 'link_open' ? kids[j + 1]?.content : null))
          .filter((x): x is string => x != null)
        if (linkTexts.length && linkTexts.every((x) => LANGUAGE_LINK_TEXT.has(x)) && inline.content.length < 60) {
          drop.add(i).add(i + 1).add(i + 2)
          continue
        }
      }

      if (t.type !== 'inline' || !t.children) continue
      for (const k of t.children) {
        if (k.type === 'link_open') {
          const href = k.attrGet('href')
          if (href) k.attrSet('href', resolveLink(base, href, relativePath))
        } else if (k.type === 'image') {
          const src = k.attrGet('src')
          const resolved = src ? resolveImage(base, src, relativePath) : null
          if (resolved) k.attrSet('src', resolved)
          else Object.assign(k, { type: 'text', tag: '', content: '', children: null, attrs: null })
        }
      }
      // A paragraph that only held a left-out image.
      if (tokens[i - 1]?.type === 'paragraph_open' && t.children.every((k) => k.type === 'text' && !k.content.trim())) {
        drop.add(i - 1).add(i).add(i + 1)
      }
    }
    if (drop.size) state.tokens = tokens.filter((_, i) => !drop.has(i))
  })
}
