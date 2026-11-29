// Checks every page of the built site in headless Chrome, at 1440 and 375 px,
// in light and dark: console errors, failed requests, images that do not load,
// horizontal overflow, scrolling inside panels, low text contrast and crowded
// header items. Writes a screenshot of each case.
//
//   node scripts/check-pages.mjs [base-url] [screenshot-dir]
//
// base-url defaults to http://localhost:4173 (npm run preview).

import fs from 'node:fs'
import path from 'node:path'
import { chromium } from 'playwright-core'

const base = (process.argv[2] || 'http://localhost:4173').replace(/\/$/, '')
const outDir = process.argv[3] || 'check-screenshots'
fs.mkdirSync(outDir, { recursive: true })

const VIEWPORTS = [
  { name: '1440', width: 1440, height: 900 },
  { name: '375', width: 375, height: 812 },
]
const SCHEMES = ['light', 'dark']

async function pageList() {
  const xml = await (await fetch(`${base}/sitemap.xml`)).text()
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => new URL(m[1]).pathname)
}

// Runs in the page. Returns a list of problems found in the current state.
function inspect() {
  const problems = []
  const vw = document.documentElement.clientWidth
  const visible = (el) => {
    const s = getComputedStyle(el)
    if (s.visibility === 'hidden' || s.display === 'none' || Number(s.opacity) === 0) return false
    const r = el.getBoundingClientRect()
    return r.width > 0 && r.height > 0
  }
  const label = (el) => {
    const cls = typeof el.className === 'string' ? el.className.trim().split(/\s+/).slice(0, 2).join('.') : ''
    return `${el.tagName.toLowerCase()}${cls ? '.' + cls : ''} "${(el.textContent || '').trim().slice(0, 40)}"`
  }

  if (document.documentElement.scrollWidth > vw + 1) {
    problems.push(`page scrolls sideways: ${document.documentElement.scrollWidth} > ${vw}`)
  }

  const all = [...document.body.querySelectorAll('*')]
  for (const el of all) {
    if (!visible(el)) continue
    const r = el.getBoundingClientRect()
    const s = getComputedStyle(el)
    // Elements sticking out of the viewport (unless a clipping ancestor hides them).
    if (r.right > vw + 1 && s.position !== 'fixed') {
      let clipped = false
      for (let a = el.parentElement; a; a = a.parentElement) {
        const o = getComputedStyle(a).overflowX
        if (o === 'hidden' || o === 'clip') {
          clipped = a.getBoundingClientRect().right <= vw + 1
          break
        }
      }
      if (!clipped && !el.closest('.VPSidebar, .VPNavScreen, .VPLocalSearchBox')) {
        problems.push(`sticks out on the right by ${Math.round(r.right - vw)}px: ${label(el)}`)
      }
    }
    // Containers that scroll sideways (a scrollbar inside a panel).
    if ((s.overflowX === 'auto' || s.overflowX === 'scroll') && el.scrollWidth > el.clientWidth + 1) {
      problems.push(`scrolls sideways inside: ${label(el)} (${el.scrollWidth} > ${el.clientWidth})`)
    }
    // Text cut off by an ellipsis or a clipping box.
    if (s.textOverflow === 'ellipsis' && el.scrollWidth > el.clientWidth + 1) {
      problems.push(`text cut off: ${label(el)}`)
    }
  }

  // Contrast of visible text against its effective background.
  const parse = (c) => {
    const m = c.match(/rgba?\(([^)]+)\)/)
    if (!m) return null
    const [r, g, b, a = 1] = m[1].split(/[ ,/]+/).filter(Boolean).map(Number)
    return { r, g, b, a }
  }
  const lum = ({ r, g, b }) => {
    const f = (v) => ((v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
    return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
  }
  const bgOf = (el) => {
    for (let a = el; a; a = a.parentElement) {
      const c = parse(getComputedStyle(a).backgroundColor)
      if (c && c.a > 0.5) return c
    }
    return parse(getComputedStyle(document.body).backgroundColor) || { r: 255, g: 255, b: 255, a: 1 }
  }
  const seen = new Set()
  for (const el of all) {
    if (!visible(el)) continue
    const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())
    if (!own || el.closest('[aria-hidden="true"], .header-anchor, .shiki, pre, .visually-hidden')) continue
    const s = getComputedStyle(el)
    const fg = parse(s.color)
    if (!fg) continue
    const bg = bgOf(el)
    const fgMix = { r: fg.r * fg.a + bg.r * (1 - fg.a), g: fg.g * fg.a + bg.g * (1 - fg.a), b: fg.b * fg.a + bg.b * (1 - fg.a) }
    const [l1, l2] = [lum(fgMix), lum(bg)].sort((a, b) => b - a)
    const ratio = (l1 + 0.05) / (l2 + 0.05)
    const size = parseFloat(s.fontSize)
    const large = size >= 24 || (size >= 18.66 && Number(s.fontWeight) >= 700)
    if (ratio < (large ? 3 : 4.5)) {
      const key = `${s.color}|${label(el)}`
      if (!seen.has(key)) {
        seen.add(key)
        problems.push(`contrast ${ratio.toFixed(2)}: ${label(el)}`)
      }
    }
  }

  // Header items: at least 12 px between neighbours on one row, measured on
  // what is drawn (text and icons), not on padded boxes.
  const bar = document.querySelector('.VPNavBar .content-body') || document.querySelector('.VPNavBar')
  if (bar) {
    const boxes = []
    const walker = document.createTreeWalker(bar, NodeFilter.SHOW_TEXT)
    for (let n; (n = walker.nextNode()); ) {
      if (!n.textContent.trim() || !visible(n.parentElement)) continue
      const range = document.createRange()
      range.selectNodeContents(n)
      const r = range.getBoundingClientRect()
      if (r.width) boxes.push({ r, what: n.textContent.trim().slice(0, 20), node: n.parentElement })
    }
    for (const svg of bar.querySelectorAll('svg, .vpi-social-github, [class*="vpi-"]')) {
      if (!visible(svg)) continue
      boxes.push({ r: svg.getBoundingClientRect(), what: svg.getAttribute('class') || 'icon', node: svg })
    }
    boxes.sort((a, b) => a.r.left - b.r.left)
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i].r
        const b = boxes[j].r
        const sameRow = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 4
        if (!sameRow) continue
        // Parts of one control (an icon and its chevron) are one neighbour.
        const control = (n) => n.closest('button, a')
        if (control(boxes[i].node) && control(boxes[i].node) === control(boxes[j].node)) break
        const gap = b.left - a.right
        if (gap >= 0 && gap < 12 && !(a.left >= b.left && a.right <= b.right)) {
          problems.push(`header gap ${gap.toFixed(1)}px between "${boxes[i].what}" and "${boxes[j].what}"`)
        }
        break
      }
    }
  }
  return problems
}

async function loadAllImages(page) {
  await page.evaluate(async () => {
    for (let y = 0; y < document.body.scrollHeight; y += window.innerHeight / 2) {
      window.scrollTo(0, y)
      await new Promise((r) => setTimeout(r, 60))
    }
    await Promise.all(
      [...document.images].map((img) =>
        img.complete ? null : new Promise((r) => { img.onload = img.onerror = r; setTimeout(r, 8000) }),
      ),
    )
    window.scrollTo(0, 0)
  })
  return page.evaluate(() =>
    [...document.images].filter((i) => !(i.complete && i.naturalWidth > 0)).map((i) => i.currentSrc || i.src),
  )
}

async function checkSearch(browser, route, query) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const page = await ctx.newPage()
  await page.goto(base + route, { waitUntil: 'networkidle' })
  await page.click('#local-search button, .VPNavBarSearchButton')
  await page.fill('.VPLocalSearchBox input', query)
  await page.waitForTimeout(800)
  const results = await page.$$eval('.VPLocalSearchBox .result', (els) => els.map((e) => e.textContent.trim().slice(0, 60)))
  await page.screenshot({ path: path.join(outDir, `search${route.replace(/\//g, '_')}.png`) })
  await ctx.close()
  return results
}

const browser = await chromium.launch({ channel: 'chrome', headless: true })
const routes = await pageList()
let failures = 0
for (const route of routes) {
  for (const vp of VIEWPORTS) {
    for (const scheme of SCHEMES) {
      const ctx = await browser.newContext({ viewport: { width: vp.width, height: vp.height }, colorScheme: scheme })
      const page = await ctx.newPage()
      const errors = []
      page.on('console', (m) => m.type() === 'error' && errors.push(`console: ${m.text()}`))
      page.on('pageerror', (e) => errors.push(`page error: ${e.message}`))
      page.on('response', (r) => r.status() >= 400 && errors.push(`HTTP ${r.status()}: ${r.url()}`))
      page.on('requestfailed', (r) => errors.push(`request failed: ${r.url()} ${r.failure()?.errorText}`))
      await page.goto(base + route, { waitUntil: 'networkidle' })
      const broken = await loadAllImages(page)
      const problems = [...errors, ...broken.map((s) => `image not loaded: ${s}`), ...(await page.evaluate(inspect))]
      const name = `${route.replace(/^\/$/, 'home').replace(/^\//, '').replace(/\//g, '_') || 'home'}-${vp.name}-${scheme}.png`
      await page.screenshot({ path: path.join(outDir, name), fullPage: true })
      const tag = `${route} ${vp.name} ${scheme}`
      if (problems.length) {
        failures++
        console.log(`FAIL ${tag}`)
        for (const p of problems.slice(0, 25)) console.log(`  - ${p}`)
        if (problems.length > 25) console.log(`  … ${problems.length - 25} more`)
      } else console.log(`ok   ${tag}`)
      await ctx.close()
    }
  }
}

for (const [route, q] of [['/', 'Tailscale'], ['/zh/', '隧道']]) {
  const results = await checkSearch(browser, route, q)
  console.log(`${results.length ? 'ok  ' : 'FAIL'} search "${q}" on ${route}: ${results.length} results${results.length ? ` (first: ${results[0]})` : ''}`)
  if (!results.length) failures++
}

await browser.close()
console.log(failures ? `\n${failures} case(s) with problems` : '\nall pages passed')
process.exit(failures ? 1 : 0)
