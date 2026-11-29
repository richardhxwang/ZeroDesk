// Headless check of the zerodesk.cc app against a running service.
//
//   CERT_DOMAIN=zerodesk.cc CERT_RP_ID=localhost CERT_RP_ORIGINS=http://localhost:18740 \
//   CERT_LISTEN=127.0.0.1:18740 CERT_DATA_DIR=$(mktemp -d) ./zerodesk-cert &
//   node testdata/browser-check.mjs http://localhost:18740 [screenshot-dir]
//
// Use "localhost" (not 127.0.0.1) so passkeys work: WebAuthn needs the
// RP id to match the page's host. No Cloudflare token is needed.
// Needs playwright-core and a local Chrome; set PLAYWRIGHT_CORE_PATH and
// CHROME_PATH if they are not found.
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pbkdf2Sync, webcrypto } from 'node:crypto';

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE_PATH || 'playwright-core');
const here = dirname(fileURLToPath(import.meta.url));
const codeVectors = JSON.parse(readFileSync(join(here, 'code-vectors.json'), 'utf8'));
const vaultVectors = JSON.parse(readFileSync(join(here, 'vault-vectors.json'), 'utf8'));
const base = process.argv[2] || 'http://localhost:18740';
const shots = process.argv[3] || '';

let failures = 0;
const fail = (msg) => { failures++; console.log('FAIL ' + msg); };
const pass = (msg) => console.log('ok   ' + msg);
const check = (cond, msg) => (cond ? pass(msg) : fail(msg));

const browser = await chromium.launch({
  headless: true,
  ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
});

async function newPage(opts = {}, { guideSeen = true } = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, ...opts });
  if (guideSeen) await ctx.addInitScript(() => { try { localStorage.setItem('zd.guide.add', 'true'); } catch {} });
  const page = await ctx.newPage();
  const errors = [];
  page.on('console', (m) => { if (/Content Security Policy|Refused to/i.test(m.text())) errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push('pageerror: ' + e.message));
  return { ctx, page, errors };
}
const b64url = (b) => Buffer.from(b).toString('base64url');
async function sealBlob(encKeyHex, url) {
  const key = await webcrypto.subtle.importKey('raw', Buffer.from(encKeyHex, 'hex'), 'AES-GCM', false, ['encrypt']);
  const nonce = webcrypto.getRandomValues(new Uint8Array(12));
  const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce }, key, Buffer.from(JSON.stringify({ v: 1, url }))));
  return b64url(Buffer.concat([nonce, ct]));
}
function deriveNode(code) {
  const c = code.toUpperCase().replace(/[-\s]/g, '').replace(/[IL]/g, '1').replace(/O/g, '0');
  const m = pbkdf2Sync(c, 'zerodesk.cc/v1/code', 600000, 64, 'sha256');
  return { lookup: m.subarray(0, 16).toString('hex'), encKey: m.subarray(16, 48).toString('hex'), proof: b64url(m.subarray(48, 64)) };
}
async function waitStatus(page, id) {
  // Waits for a new, final message (not a "…" progress line) after the
  // action that preceded this call; clears the line first via a marker.
  // Polls with page.evaluate: waitForFunction evaluates its predicate as a
  // string inside the page, which the page's CSP (no unsafe-eval) blocks.
  const ready = (i) => { const el = document.getElementById(i); const tx = el ? el.textContent.trim() : ''; return !!el && !el.classList.contains('hidden') && tx.length > 2 && !tx.endsWith('…') && el.dataset.seen !== tx; };
  for (const end = Date.now() + 20000; !(await page.evaluate(ready, id)); ) {
    if (Date.now() > end) throw new Error('timed out waiting for #' + id);
    await page.waitForTimeout(100);
  }
  const tx = (await page.textContent('#' + id)).trim();
  await page.evaluate(([i, x]) => { document.getElementById(i).dataset.seen = x; }, [id, tx]);
  return tx;
}
const device = (id, name) => ({ v: 1, id, name, url: `https://192-168-1-2.${id}.zerodesk.cc:8686/`, token: 'tok-' + id, public: false });

// 1. Derivations match the shared vectors.
{
  const { ctx, page, errors } = await newPage();
  await page.goto(base + '/code');
  for (const v of codeVectors.vectors) {
    const got = await page.evaluate((c) => window.zerodeskDerive(c), v.input);
    check(got.code === v.code && got.lookup === v.lookup && got.enc_key === v.enc_key && got.proof === v.proof, `code vector ${JSON.stringify(v.input)}`);
  }
  const vv = await page.evaluate((v) => window.zerodeskVaultCheck(v), vaultVectors);
  check(vv.key === vaultVectors.account.key, 'account key encoding (Crockford)');
  check(vv.vault_id === vaultVectors.account.vault_id && vv.vault_key === vaultVectors.account.vault_key && vv.auth === vaultVectors.account.auth, 'vault derivation (HKDF)');
  check(vv.blob === vaultVectors.vault.blob, 'vault blob (AES-GCM with vault id as AAD)');
  check(vv.wrap_key === vaultVectors.wrap.wrap_key && vv.wrapped === vaultVectors.wrap.wrapped, 'passkey wrap (HKDF of PRF output)');
  check(vv.linked === vaultVectors.account.key, 'link blob opens (X25519 + HKDF + AES-GCM)');
  check(errors.length === 0, 'no CSP violations or page errors' + (errors.length ? ': ' + errors.join(' | ') : ''));
  await ctx.close();
}

// 2. Typed code: the device posts a blob, the page navigates with the proof.
{
  const v = codeVectors.vectors.find((x) => x.input === codeVectors.blob.input);
  const post = await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: v.lookup, blob: codeVectors.blob.blob }) });
  check(post.status === 201, 'POST /v1/codes');
  const { ctx, page } = await newPage();
  const target = new URL(codeVectors.blob.target);
  await ctx.route(target.origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  await page.goto(base + '/code');
  await page.fill('#code', codeVectors.blob.input.toLowerCase());
  await page.click('#code-go');
  try {
    await page.waitForURL((u) => u.href === codeVectors.blob.target, { timeout: 20000 });
    pass('typed code: navigated to the device with #p=<proof>');
  } catch { fail('typed code: no navigation; at ' + page.url()); }
  await ctx.close();
  for (const [locale, want] of [['en-US', "That sign-in code didn't work"], ['zh-CN', '这个登录码无效'], ['ja-JP', 'このサインインコードは使えませんでした']]) {
    const { ctx: c2, page: p2 } = await newPage({ locale });
    await p2.goto(base + '/code');
    await p2.fill('#code', codeVectors.blob.input);
    await p2.click('#code-go');
    const msg = await waitStatus(p2, 'code-status');
    check(msg.includes(want), `${locale}: used code refused ("${msg}")`);
    await c2.close();
  }
}

// 3. Claim flow: Add a device → command with a fresh claim → the tab waits,
//    then signs in when the device posts; then "#add=" comes back.
{
  const { ctx, page, errors } = await newPage();
  await page.goto(base + '/add');
  await page.click('[data-type="linux"]');
  const cmd = await page.textContent('#install-cmd');
  const m = cmd.match(/--claim ([0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4})$/);
  check(!!m && cmd.startsWith('curl -fsSL http'), 'install command carries a 16-character claim');
  await page.click('.opts summary');
  await page.fill('#opt-ts', 'tskey-auth-exampleONLY');
  const cmd2 = await page.textContent('#install-cmd');
  check(cmd2.includes("--tailscale-authkey 'tskey-auth-exampleONLY'"), 'Tailscale key added to the command, quoted');
  check(await page.isVisible('#add-wait'), 'waiting panel visible');
  // The service never sees the claim or the key: only GET /v1/codes/<lookup>.
  const seen = [];
  page.on('request', (r) => seen.push(r.url() + ' ' + (r.postData() || '')));
  await page.click('#copy-prompt').catch(() => {});
  const id = 'abcdefghijkm';
  const url = `https://192-168-1-9.${id}.zerodesk.cc:8686/`;
  await ctx.route(new URL(url).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  const d = deriveNode(m[1]);
  await new Promise((r) => setTimeout(r, 4000));
  await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
  try {
    await page.waitForURL((u) => u.href === url + 'q/code#p=' + d.proof, { timeout: 30000 });
    pass('claim: the waiting tab signed in by itself');
  } catch { fail('claim: no navigation; at ' + page.url()); }
  const leaked = seen.filter((s) => s.includes(m[1]) || s.includes(m[1].replace(/-/g, '')) || s.includes('tskey-auth'));
  check(leaked.length === 0, 'claim and Tailscale key never sent to the service');
  // The device sends the browser back with #add=; the origin was expected, so no question.
  const add = b64url(JSON.stringify({ v: 1, id, name: 'office-pi', url, token: 'secret-token', public: false }));
  await page.goto(base + '/#add=' + add);
  await page.waitForSelector('#dev-list li', { timeout: 10000 });
  check((await page.textContent('#dev-list')).includes('office-pi'), '#add= from the expected device is added without asking');
  check(!page.url().includes('#'), 'fragment cleared after reading');
  check(errors.length === 0, 'claim flow without CSP violations' + (errors.length ? ': ' + errors.join(' | ') : ''));
  await ctx.close();
}

// 4. "#add=" from an unexpected origin asks first.
{
  const { ctx, page } = await newPage();
  await page.goto(base + '/#add=' + b64url(JSON.stringify(device('qqqqqqqqqqqq', 'stranger'))));
  await page.waitForSelector('#dialog[open]', { timeout: 5000 });
  check((await page.textContent('#dialog-title')).length > 0, 'unexpected #add= shows a confirmation');
  await page.click('#dialog-cancel');
  check(!(await page.isVisible('#dev-list li')), 'declined device is not added');
  await ctx.close();
}

// 5. Account key, passkey and link, in three browsers.
let accountKey = '';
{
  const A = await newPage();
  await A.page.goto(base + '/');
  await A.page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), [device('aaaaaaaaaaaa', 'alpha'), device('bbbbbbbbbbbb', 'bravo')]);
  const sent = [];
  A.page.on('request', (r) => { if (r.url().includes('/v1/')) sent.push(r.method() + ' ' + r.url() + ' ' + (r.postData() || '')); });
  await A.page.goto(base + '/account');
  await A.page.click('#acc-create');
  await A.page.waitForSelector('#dialog[open]', { timeout: 10000 });
  accountKey = (await A.page.textContent('#dialog-key-text')).trim();
  check(/^([0-9A-Z]{4}-){5}[0-9A-Z]{4}$/.test(accountKey), 'account key shown once, 24 characters');
  await A.page.click('#dialog-ok');
  check(sent.some((s) => s.startsWith('PUT ') && s.includes('/v1/vaults/')), 'vault written');
  const plain = sent.filter((s) => s.includes('alpha') || s.includes('tok-aaaa') || s.includes(accountKey) || s.includes(accountKey.replace(/-/g, '')));
  check(plain.length === 0, 'vault upload holds no device names, tokens or the key in clear');

  // Passkey with PRF, on a virtual authenticator.
  const cdp = await A.ctx.newCDPSession(A.page);
  await cdp.send('WebAuthn.enable');
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', { options: {
    protocol: 'ctap2', ctap2Version: 'ctap2_1', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, hasPrf: true, automaticPresenceSimulation: true,
  } });
  sent.length = 0;
  await A.page.click('#acc-add-passkey');
  const pkMsg = await waitStatus(A.page, 'acc-status');
  check(/Passkey added/.test(pkMsg), `passkey registered ("${pkMsg}")`);
  const finish = sent.find((s) => s.includes('/register/finish')) || '';
  check(finish && !/"prf"|"results"|"first"/.test(finish), 'PRF output not sent to the service on registration');
  // Sign out of A (local list and key gone), then back in with the passkey alone.
  // (A virtual authenticator's PRF secret cannot be copied to another browser.)
  await A.page.click('#acc-signout');
  await A.page.click('#dialog-ok');
  await A.page.waitForSelector('#acc-out:not([hidden])');
  check(await A.page.evaluate(() => !localStorage.getItem('zd.account') && !localStorage.getItem('zd.vault')), 'sign out clears this browser');
  sent.length = 0;
  await A.page.click('#acc-passkey');
  const bMsg = await waitStatus(A.page, 'acc-status');
  check(/Signed in/.test(bMsg), `passkey sign-in with nothing stored locally ("${bMsg}")`);
  const loginFinish = sent.find((s) => s.includes('/login/finish')) || '';
  check(loginFinish && !/"prf"|"results"|"first"/.test(loginFinish), 'PRF output not sent to the service on sign-in');
  await A.page.goto(base + '/');
  await A.page.waitForSelector('#dev-list li', { timeout: 10000 });
  check((await A.page.textContent('#dev-list')).includes('bravo'), 'devices come back from the vault');
  void authenticatorId;

  // Browser C: account key typed in.
  const C = await newPage();
  await C.page.goto(base + '/account');
  await C.page.fill('#acc-key', accountKey.toLowerCase());
  await C.page.click('#acc-key-form button[type=submit]');
  const cMsg = await waitStatus(C.page, 'acc-status');
  check(/Signed in/.test(cMsg), `account key sign-in ("${cMsg}")`);
  await C.ctx.close();

  // Browser D links from A through the relay.
  const D = await newPage();
  const sentD = [];
  D.page.on('request', (r) => { if (r.url().includes('/v1/')) sentD.push(r.url() + ' ' + (r.postData() || '')); });
  await D.page.goto(base + '/account');
  await D.page.click('#acc-link');
  await D.page.waitForSelector('#acc-link-panel:not([hidden]) svg', { timeout: 10000 });
  const link = (await D.page.textContent('#acc-link-url')).trim();
  check(/\/link#s=[0-9a-f]{32}&k=[A-Za-z0-9_-]{43}$/.test(link), 'link with slot and X25519 public key, and a QR code');
  await A.page.goto(link.replace(/^https?:\/\/[^/]+/, base));
  await A.page.waitForSelector('#dialog[open]', { timeout: 10000 });
  await A.page.click('#dialog-ok');
  const aMsg = await waitStatus(A.page, 'acc-status');
  check(/Sent/.test(aMsg), `signed-in browser sent the key ("${aMsg}")`);
  const dMsg = await waitStatus(D.page, 'acc-status');
  check(/Signed in/.test(dMsg), `linked browser signed in ("${dMsg}")`);
  check(!sentD.some((s) => s.includes(accountKey.replace(/-/g, ''))), 'relay carried no account key in clear');

  // Sign out keeps the vault; delete removes it.
  await D.page.click('#acc-signout');
  await D.page.click('#dialog-ok');
  await D.page.waitForSelector('#acc-out:not([hidden])');
  pass('sign out');
  await A.page.goto(base + '/account');
  await A.page.click('#acc-delete');
  await A.page.click('#dialog-ok');
  const delMsg = await waitStatus(A.page, 'acc-status');
  check(/Deleted/.test(delMsg), 'saved devices deleted');
  await C.ctx.close().catch(() => {});
  const E = await newPage();
  await E.page.goto(base + '/account');
  await E.page.fill('#acc-key', accountKey);
  await E.page.click('#acc-key-form button[type=submit]');
  const eMsg = await waitStatus(E.page, 'acc-status');
  check(/Nothing is saved/.test(eMsg), 'deleted vault is gone');
  for (const x of [A, D, E]) await x.ctx.close();
}

// 6. The guide shows on the first visit to Add a device.
{
  const { ctx, page, errors } = await newPage({}, { guideSeen: false });
  await page.goto(base + '/add');
  await page.waitForSelector('.driver-popover.zd-pop', { timeout: 10000 });
  const title = await page.textContent('.driver-popover.zd-pop .driver-popover-title');
  check(title.includes('Choose your device'), 'guide opens on the first visit');
  if (shots) await page.screenshot({ path: join(shots, 'guide-1.png') });
  await page.click('.driver-popover-next-btn');
  await page.waitForTimeout(500);
  check((await page.textContent('.driver-popover.zd-pop .driver-popover-title')).includes('Set it up'), 'guide step 2');
  await page.click('.driver-popover-next-btn');
  await page.waitForTimeout(500);
  await page.click('.driver-popover-next-btn');
  await page.waitForTimeout(500);
  check(!(await page.isVisible('.driver-popover')), 'guide closes');
  await page.reload();
  await page.waitForTimeout(1500);
  check(!(await page.isVisible('.driver-popover')), 'guide not shown again');
  check(errors.length === 0, 'guide without CSP violations' + (errors.length ? ': ' + errors.join(' | ') : ''));
  await ctx.close();
}

// 7. Layout: light/dark x 1440/375, every screen.
const layoutCheck = () => {
  const out = [];
  const doc = document.documentElement;
  if (doc.scrollWidth > doc.clientWidth + 1) out.push(`page ${doc.scrollWidth} > ${doc.clientWidth}`);
  const visible = (el) => {
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none' && !el.closest('[hidden]') && !el.closest('details:not([open]) > :not(summary)');
  };
  for (const el of document.querySelectorAll('body *')) {
    if (!visible(el)) continue;
    const r = el.getBoundingClientRect();
    if (r.right > doc.clientWidth + 1 || r.left < -1) out.push(`${el.tagName}.${el.className} outside the viewport`);
  }
  const leaves = [...document.querySelectorAll('h1,h2,p,a,button,input,code,summary,svg.motif,.brand,.type-t,.type-s,.steps li,.row-title,.row-sub,label > span,small,.howto li,.wait-row')]
    .filter(visible).filter((el) => !el.closest('.status.hidden'))
    .filter((el) => !(el.tagName === 'A' && el.closest('p')) && !el.closest('.type') || el.classList.contains('type-t') || el.classList.contains('type-s'));
  const rgb = (s) => (s.match(/[\d.]+/g) || []).map(Number);
  const lum = ([r, g, b]) => { const f = (c) => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
  const bgOf = (el) => { for (let e = el; e; e = e.parentElement) { const c = rgb(getComputedStyle(e).backgroundColor); if (c.length >= 3 && (c.length < 4 || c[3] > 0.5)) return c; } return rgb(getComputedStyle(document.body).backgroundColor); };
  for (const el of leaves) {
    if (el.tagName === 'svg' || !el.textContent.trim() || el.tagName === 'INPUT') continue;
    const fg = rgb(getComputedStyle(el).color), bg = bgOf(el);
    const a = lum(fg), b = lum(bg);
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    if (ratio < 4.5) out.push(`contrast ${el.tagName} "${el.textContent.trim().slice(0, 24)}" ${ratio.toFixed(2)}`);
  }
  const box = leaves.map((el) => [el, el.getBoundingClientRect()]);
  for (let i = 0; i < box.length; i++) for (let j = i + 1; j < box.length; j++) {
    const [ea, a] = box[i], [eb, b] = box[j];
    if (ea.contains(eb) || eb.contains(ea)) continue;
    const h = Math.min(a.right, b.right) - Math.max(a.left, b.left);
    const v = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
    let gap = null;
    if (h > 0 && v > 0) gap = -1;
    else if (h > 0) gap = Math.max(a.top, b.top) - Math.min(a.bottom, b.bottom);
    else if (v > 0) gap = Math.max(a.left, b.left) - Math.min(a.right, b.right);
    if (gap !== null && gap < 11.5) out.push(`gap ${ea.tagName}"${(ea.textContent || '').trim().slice(0, 14)}" ↔ ${eb.tagName}"${(eb.textContent || '').trim().slice(0, 14)}" ${gap.toFixed(1)}px`);
  }
  for (const card of document.querySelectorAll('.panel, .type, .dialog-body')) {
    if (!visible(card)) continue;
    const c = card.getBoundingClientRect();
    for (const el of card.querySelectorAll('p, h2, .cmd, .type-t, .type-s, .wait-row, .field, .howto')) {
      if (!visible(el)) continue;
      const r = el.getBoundingClientRect();
      const d = Math.min(r.left - c.left, c.right - r.right, r.top - c.top, c.bottom - r.bottom);
      if (d < 19.5) out.push(`padding ${el.tagName}.${el.className} ${d.toFixed(1)}px from its card edge`);
    }
  }
  return out;
};

const screens = [
  ['devices-empty', '/', null],
  ['devices-list', '/', async (p) => { await p.evaluate(() => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: [
    { id: 'aaaaaaaaaaaa', name: 'office-pi', url: 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/', token: 't', public: false },
    { id: 'bbbbbbbbbbbb', name: 'vps-singapore', url: 'https://bbbbbbbbbbbb.zerodesk.cc:8686/', token: 't', public: true }] }))); await p.reload(); }],
  ['add', '/add', null],
  ['add-linux', '/add', async (p) => { await p.click('[data-type="linux"]'); await p.click('.opts summary'); }],
  ['add-pi', '/add', async (p) => { await p.click('[data-type="pi"]'); }],
  ['code', '/code', null],
  ['account', '/account', null],
];
for (const scheme of ['light', 'dark']) {
  for (const width of [1440, 375]) {
    for (const locale of ['en-US', 'zh-CN', 'ja-JP']) {
      for (const [name, path, setup] of screens) {
        if (locale !== 'en-US' && !['devices-list', 'add-linux', 'account'].includes(name)) continue;
        const { ctx, page, errors } = await newPage({ colorScheme: scheme, viewport: { width, height: width > 800 ? 900 : 812 }, locale, reducedMotion: 'reduce' });
        await page.goto(base + path);
        if (setup) await setup(page);
        await page.evaluate(() => { window.scrollTo(0, 0); return document.fonts.ready; });
        await page.waitForTimeout(200);
        const problems = await page.evaluate(layoutCheck);
        const label = `${scheme} ${width} ${locale} ${name}`;
        problems.length ? fail(`${label}: ${problems.join('; ')}`) : pass(`${label}`);
        if (errors.length) fail(`${label}: ${errors.join(' | ')}`);
        if (shots) await page.screenshot({ path: join(shots, `${name}-${scheme}-${width}-${locale}.png`), fullPage: true });
        await ctx.close();
      }
    }
  }
}

await browser.close();
console.log(failures ? `\n${failures} failure(s)` : '\nall checks passed');
process.exit(failures ? 1 : 0);
