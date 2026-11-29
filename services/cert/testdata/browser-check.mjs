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
import { createHmac, pbkdf2Sync, webcrypto } from 'node:crypto';

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE_PATH || 'playwright-core');
const here = dirname(fileURLToPath(import.meta.url));
const codeVectors = JSON.parse(readFileSync(join(here, 'code-vectors.json'), 'utf8'));
const vaultVectors = JSON.parse(readFileSync(join(here, 'vault-vectors.json'), 'utf8'));
const tokenVectors = JSON.parse(readFileSync(join(here, 'token-vectors.json'), 'utf8'));
const cfToken = tokenVectors.cloudflare.find((v) => v.valid && v.name.startsWith('standard base64')).value;
const tsOptions = tokenVectors.tailscale.find((v) => v.valid && v.value.includes('?')).value;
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
// sealBlob seals {"v":1,"url":…}, or with several addresses (an array)
// {"v":1,"url":urls[0],"urls":urls}, as a device does (agent/signincode.go).
async function sealBlob(encKeyHex, url) {
  const key = await webcrypto.subtle.importKey('raw', Buffer.from(encKeyHex, 'hex'), 'AES-GCM', false, ['encrypt']);
  const nonce = webcrypto.getRandomValues(new Uint8Array(12));
  const msg = Array.isArray(url) ? { v: 1, url: url[0], urls: url } : { v: 1, url };
  const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce }, key, Buffer.from(JSON.stringify(msg))));
  return b64url(Buffer.concat([nonce, ct]));
}
// receiptFor is the "receipt" a device puts in "#done=" and "#add=" for a
// sign-in it accepted (agent/https_api.go, signinReceipt).
const receiptFor = (proof, id, state) => createHmac('sha256', Buffer.from(proof)).update('zerodesk/v1/signed-in\n' + id + '\n' + state).digest('base64url');
// signInParts splits <url>q/code#p=<proof>&s=<state>.
function signInParts(href) {
  const u = new URL(href);
  const h = new URLSearchParams(u.hash.slice(1));
  return { base: u.origin + '/', path: u.pathname, proof: h.get('p'), state: h.get('s') };
}
const STATE = /^[A-Za-z0-9_-]{22}$/;
// A typed code whose blob the test serves itself (no POST to the service,
// which allows 20 per address per hour): the page's GET of its lookup is
// answered with this blob.
const pickCode = 'PQ7R-S2TV';
const pickKeys = deriveNode(pickCode);
async function serveCode(ctx, urls) {
  const blob = await sealBlob(pickKeys.encKey, urls);
  await ctx.route(base + '/v1/codes/' + pickKeys.lookup, (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ blob }) }));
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
// Clicks a copy button and returns what landed on the clipboard.
async function copied(page, sel) {
  await page.evaluate(() => navigator.clipboard.writeText('-'));
  await page.click(sel);
  for (const end = Date.now() + 5000; Date.now() < end; await page.waitForTimeout(50)) {
    const v = await page.evaluate(() => navigator.clipboard.readText());
    if (v !== '-') return v;
  }
  return '';
}
const unb64 = (s) => JSON.parse(Buffer.from(s, 'base64url').toString());
// Waits until the "Your devices" storage line reaches a state ("saved"
// also needs no change left to send).
async function storeState(page, want) {
  for (const end = Date.now() + 15000; Date.now() < end; await page.waitForTimeout(100)) {
    const st = await page.getAttribute('#dev-store', 'data-state');
    if (st === want && (want !== 'saved' || (await page.evaluate(() => !localStorage.getItem('zd.pending'))))) return true;
  }
  return false;
}
async function signInWithKey(page, key) {
  await page.goto(base + '/account');
  await page.fill('#acc-key', key);
  await page.click('#acc-key-form button[type=submit]');
  return waitStatus(page, 'acc-status');
}
async function createAccount(page, devices) {
  await page.goto(base + '/');
  await page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), devices);
  await page.goto(base + '/account');
  await page.click('#acc-create');
  await page.waitForSelector('#dialog[open]', { timeout: 10000 });
  const key = (await page.textContent('#dialog-key-text')).trim();
  await page.click('#dialog-ok');
  return key;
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
  // Tunnel tokens and auth keys: the page takes exactly what a device takes.
  const tokenCases = [...tokenVectors.cloudflare.map((v) => ['cf', v]), ...tokenVectors.tailscale.map((v) => ['ts', v])];
  const wrong = [];
  for (const [kind, v] of tokenCases) if ((await page.evaluate(([k, x]) => window.zerodeskTokenCheck(k, x), [kind, v.value])) !== v.valid) wrong.push(kind + ': ' + v.name);
  check(tokenCases.length > 30 && tokenCases.some(([, v]) => v.valid) && tokenCases.some(([, v]) => !v.valid) && wrong.length === 0,
    `token formats as the device parses them (${tokenCases.length} samples)` + (wrong.length ? ': ' + wrong.join('; ') : ''));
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
    await page.waitForURL((u) => u.href.startsWith(codeVectors.blob.target + '&s='), { timeout: 20000 });
    check(STATE.test(signInParts(page.url()).state), 'typed code: navigated to the device with #p=<proof>&s=<state> (a blob with url only)');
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
//    Every request the page makes is recorded from the first navigation
//    on, and the copy actions really run, so a leak while typing or
//    copying would show up.
{
  const { ctx, page, errors } = await newPage();
  await ctx.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base });
  const seen = [];
  ctx.on('request', (r) => seen.push(r.method() + ' ' + r.url() + ' ' + JSON.stringify(r.headers()) + ' ' + (r.postData() || '')));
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
  check((await copied(page, '#copy-cmd')) === cmd2, 'copy puts the whole command on the clipboard');
  check(await page.isDisabled('#copy-prompt'), 'AI prompt needs the SSH address first');
  await page.fill('#agent-host', 'root@203.0.113.7');
  const prompt = await copied(page, '#copy-prompt');
  check(prompt.includes(m[1]) && prompt.includes('root@203.0.113.7') && prompt.includes('/install/agent.md'), 'AI prompt copied with the claim and the SSH address');
  check(prompt.includes('--tailscale-authkey') && !prompt.includes('tskey-auth-exampleONLY'), 'AI prompt names the chosen Tailscale key without carrying it');
  const id = 'abcdefghijkm';
  const url = `https://192-168-1-9.${id}.zerodesk.cc:8686/`;
  await ctx.route(new URL(url).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  const d = deriveNode(m[1]);
  await new Promise((r) => setTimeout(r, 4000));
  await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
  let state = '';
  try {
    await page.waitForURL((u) => u.href.startsWith(url + 'q/code#p=' + d.proof + '&s='), { timeout: 30000 });
    state = signInParts(page.url()).state;
    check(STATE.test(state), 'claim: the waiting tab signed in by itself, with a one-time state');
  } catch { fail('claim: no navigation; at ' + page.url()); }
  // The visit did not get through (say the device was unreachable): back
  // on the page, the claim is still there and the tab waits again; the
  // device posts the claim again and the tab goes once more.
  await page.goto(base + '/add');
  check((await page.textContent('#install-cmd')).includes(m[1]) && (await page.isVisible('#add-wait')), 'claim kept after leaving for the device; the tab waits again');
  await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
  try {
    await page.waitForURL((u) => u.href.startsWith(url + 'q/code#p=' + d.proof + '&s='), { timeout: 30000 });
    const again = signInParts(page.url()).state;
    check(STATE.test(again) && again !== state, 'claim: a second visit gets a new state');
    state = again;
  } catch { fail('claim: no second navigation; at ' + page.url()); }
  const toService = seen.filter((s) => s.includes(base));
  const leaked = seen.filter((s) => s.includes(m[1]) || s.includes(m[1].replace(/-/g, '')) || s.includes('tskey-auth'));
  check(toService.some((s) => s.includes('/v1/codes/' + d.lookup)) && leaked.length === 0, `claim and Tailscale key never sent anywhere (${seen.length} requests)`);
  // A return without the state, or with another one, asks first and
  // leaves the claim and the remembered visit alone.
  for (const bad of [undefined, 'A'.repeat(22)]) {
    await page.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'office-pi', url, token: 'secret-token', public: false, state: bad })));
    await page.waitForSelector('#dialog[open]', { timeout: 5000 }).then(() => pass(`#add= ${bad ? 'with a wrong' : 'without a'} state asks first`), () => fail(`#add= ${bad ? 'with a wrong' : 'without a'} state was taken without asking`));
    if (await page.isVisible('#dialog[open]')) await page.click('#dialog-cancel');
  }
  check(await page.evaluate(() => !!localStorage.getItem('zd.claim')), 'claim still stored until the device comes back');
  // The device sends the browser back with #add= and the state; that visit was expected, so no question.
  const add = b64url(JSON.stringify({ v: 1, id, name: 'office-pi', url, urls: [url], token: 'secret-token', public: false, state }));
  await page.goto(base + '/#add=' + add);
  await page.waitForSelector('#dev-list li', { timeout: 10000 });
  check((await page.textContent('#dev-list')).includes('office-pi'), '#add= from the expected device is added without asking');
  check(await page.evaluate(() => !localStorage.getItem('zd.claim')), 'claim dropped once the device came back');
  check(!page.url().includes('#'), 'fragment cleared after reading');
  // The state was used up: the same return again, now with another token, asks.
  await page.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'office-pi', url, token: 'other-token', public: false, state })));
  await page.waitForSelector('#dialog[open]', { timeout: 5000 }).then(() => pass('a second #add= from the same device asks first'), () => fail('a second #add= from the same device was taken without asking'));
  if (await page.isVisible('#dialog[open]')) await page.click('#dialog-cancel');
  check(await page.evaluate(() => JSON.parse(localStorage.getItem('zd.vault')).devices[0].token === 'secret-token'), 'declined update keeps the token');
  check(errors.length === 0, 'claim flow without CSP violations' + (errors.length ? ': ' + errors.join(' | ') : ''));
  await ctx.close();
}

// 3b. The user turned "Add to Your devices" off on the device: it sends a
//     receipt instead ("#done=", no token). The claim is used up all the
//     same, and the browser goes back to the device. A receipt that does
//     not answer a visit this tab made changes nothing.
{
  const { ctx, page } = await newPage();
  await page.goto(base + '/add');
  await page.click('[data-type="linux"]');
  const claim = (await page.textContent('#install-cmd')).match(/--claim ([0-9A-Z-]{19})$/)[1];
  const id = 'hjkmnpqrstvw';
  const url = `https://192-168-1-7.${id}.zerodesk.cc:8686/`;
  const opened = [];
  await ctx.route(new URL(url).origin + '/**', (r) => { opened.push(r.request().url()); return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); });
  const d = deriveNode(claim);
  await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
  let state = '';
  try {
    await page.waitForURL((u) => u.href.startsWith(url + 'q/code#p='), { timeout: 30000 });
    state = signInParts(page.url()).state;
  } catch { /* checked below */ }
  check(STATE.test(state), 'receipt: the tab went to the device with a state');
  const done = (st) => base + '/#done=' + b64url(JSON.stringify({ v: 1, id, url, state: st }));
  await page.goto(done('B'.repeat(22)));
  await page.waitForTimeout(1000);
  check(new URL(page.url()).origin === new URL(base).origin && await page.evaluate(() => !!localStorage.getItem('zd.claim')), 'receipt with another state: ignored, the claim stays');
  opened.length = 0;
  await page.goto(done(state));
  try {
    await page.waitForURL((u) => u.href === url, { timeout: 10000 });
    pass('receipt: the browser goes back to the device');
  } catch { fail('receipt: did not go back to the device; at ' + page.url()); }
  await page.goto(base + '/add');
  check(await page.evaluate(() => !localStorage.getItem('zd.claim')) && !(await page.isVisible('#add-wait')), 'receipt: the claim is used up, the page no longer waits for it');
  await ctx.close();
}

// 3c. A receipt that comes back after the 10 minutes of the visit this tab
//     remembered (the user stayed on the device's page): with the device's
//     receipt for this browser's claim and a state it sent, it ends the
//     wait and goes back to the device ("#done=") or adds it without asking
//     ("#add="). Without one, or with one for another proof or state,
//     nothing changes: "#done=" is ignored, "#add=" asks and leaves the claim.
{
  const late = async (id) => {
    const { ctx, page } = await newPage();
    await page.goto(base + '/add');
    await page.click('[data-type="linux"]');
    const claim = (await page.textContent('#install-cmd')).match(/--claim ([0-9A-Z-]{19})$/)[1];
    const url = `https://192-168-1-7.${id}.zerodesk.cc:8686/`;
    await ctx.route(new URL(url).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
    const d = deriveNode(claim);
    await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
    let state = '';
    try {
      await page.waitForURL((u) => u.href.startsWith(url + 'q/code#p='), { timeout: 30000 });
      state = signInParts(page.url()).state;
    } catch { /* checked below */ }
    // Eleven minutes on the device's page.
    await page.goto(base + '/');
    await page.evaluate(() => {
      const l = JSON.parse(sessionStorage.getItem('zd.expect') || '[]');
      l.forEach((e) => { e.at -= 11 * 60 * 1000; });
      sessionStorage.setItem('zd.expect', JSON.stringify(l));
    });
    return { ctx, page, url, state, d };
  };
  const claimLeft = (page) => page.evaluate(() => !!localStorage.getItem('zd.claim'));
  const ignored = async (page) => {
    await page.waitForTimeout(1500);
    return new URL(page.url()).origin === new URL(base).origin && !(await page.isVisible('#dialog[open]')) && await claimLeft(page);
  };
  {
    const id = 'latedevicesz';
    const { ctx, page, url, state, d } = await late(id);
    check(STATE.test(state), 'late receipt: the tab went to the device with a state');
    const receipt = (extra) => base + '/#done=' + b64url(JSON.stringify({ v: 1, id, url, state, ...extra }));
    await page.goto(receipt({}));
    check(await ignored(page), 'late receipt without the device\'s receipt: ignored, as before');
    await page.goto(receipt({ receipt: receiptFor(deriveNode('ZZZZ-ZZZZ-ZZZZ-ZZZZ').proof, id, state) }));
    check(await ignored(page), 'late receipt made with another proof: ignored');
    const other = 'C'.repeat(22);
    await page.goto(base + '/#done=' + b64url(JSON.stringify({ v: 1, id, url, state: other, receipt: receiptFor(d.proof, id, other) })));
    check(await ignored(page), 'late receipt for a state this browser did not send: ignored');
    await page.goto(receipt({ receipt: receiptFor(d.proof, 'latedevicesy', state) }));
    check(await ignored(page), 'late receipt made for another device: ignored');
    await page.goto(receipt({ receipt: receiptFor(d.proof, id, state) }));
    let back = false;
    try { await page.waitForURL((u) => u.href === url, { timeout: 15000 }); back = true; } catch { /* checked below */ }
    check(back, 'late receipt with the device\'s receipt for the claim: back to the device');
    await page.goto(base + '/add');
    check(!(await claimLeft(page)) && !(await page.isVisible('#add-wait')), 'late receipt with the device\'s receipt: the claim is used up, the page no longer waits for it');
    await ctx.close();
  }
  {
    const id = 'latedevicesx';
    const { ctx, page, url, state, d } = await late(id);
    const add = (extra) => base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'late-pi', url, urls: [url], token: 'late-token', public: false, state, ...extra }));
    await page.goto(add({}));
    await page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
    const asked = await page.isVisible('#dialog[open]');
    if (asked) await page.click('#dialog-cancel');
    check(asked && await claimLeft(page), 'late #add= without the device\'s receipt: asks, as before; the claim stays');
    await page.goto(add({ receipt: receiptFor(d.proof, id, state) }));
    await page.waitForSelector('#dev-list li', { timeout: 15000 }).catch(() => {});
    check(!(await page.isVisible('#dialog[open]')) && (await page.textContent('#dev-list')).includes('late-pi') && !(await claimLeft(page)), 'late #add= with the device\'s receipt: added without asking, the claim is used up');
    await ctx.close();
  }
}

// 3d. Sign-ins and connections on their way are erased from the tab's
//     sessionStorage when they expire, on load and while the page is open
//     (without anything reading them), and so is an expired claim key.
{
  const { ctx, page } = await newPage();
  await page.goto(base + '/');
  const at = await page.evaluate(() => Date.now());
  await page.evaluate((now) => {
    const e = (id, st, claim, at) => ({ origins: [`https://192-168-1-2.${id}.zerodesk.cc:8686`], id, state: st.repeat(22), claim, used: '', at });
    sessionStorage.setItem('zd.expect', JSON.stringify([e('aaaaaaaaaaaa', 'S', 'OLDCLAIMOLDCLAIM', now - 11 * 60 * 1000), e('bbbbbbbbbbbb', 'T', 'SOONGONESOONGONE', now - 10 * 60 * 1000 + 3000), e('cccccccccccc', 'U', 'LIVECLAIMLIVECLA', now)]));
    sessionStorage.setItem('zd.link', JSON.stringify({ id: 'aaaaaaaaaaaa', peer: 'bbbbbbbbbbbb', at: now - 31 * 60 * 1000 }));
    sessionStorage.setItem('zd.connect', JSON.stringify({ jobs: [{ target: 'aaaaaaaaaaaa', peers: ['bbbbbbbbbbbb'] }], current: null, added: 0, skipped: 0, results: [] }));
    localStorage.setItem('zd.claim', JSON.stringify({ code: '0123456789ABCDEF', type: 'linux', created: now - 25 * 3600 * 1000 }));
  }, at);
  await page.reload();
  const kept = () => page.evaluate(() => ({ expect: sessionStorage.getItem('zd.expect') || '', link: sessionStorage.getItem('zd.link'), connect: sessionStorage.getItem('zd.connect'), claim: localStorage.getItem('zd.claim') }));
  const k1 = await kept();
  check(!k1.expect.includes('OLDCLAIM') && k1.expect.includes('SOONGONE') && k1.expect.includes('LIVECLAIM') && k1.link === null && k1.connect === null && k1.claim === null,
    'on load: expired sign-ins, a stale pending link and connection, and an expired claim key are erased' + (k1.link || k1.connect || k1.claim ? ' (' + JSON.stringify(k1) + ')' : ''));
  await page.waitForTimeout(4000);
  const k2 = await kept();
  check(!k2.expect.includes('SOONGONE') && k2.expect.includes('LIVECLAIM'), 'while the page is open: a sign-in is erased when it expires');
  await ctx.close();
}

// 3e. A sign-in started while signed in to one account, and the browser
//     ends up in another account before the device comes back to this tab:
//     the device is never saved into that account; the page only offers to
//     go back to the device. Covered: the switch after the device came
//     online (late receipt, or state within 10 minutes), before it came
//     online, by a page of an older version that changes zd.account
//     without knowing zd.account.tag, and while "Update …?" is open.
{
  const Q = await newPage();
  const key2 = await createAccount(Q.page, [device('dddddddddddd', 'delta')]);
  await Q.ctx.close();
  const run = async ({ id, late = false, before = false, old = false, update = false, label }) => {
    const A = await newPage();
    await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha'), ...(update ? [{ ...device(id, 'old-pi'), token: 'tok-old' }] : [])]);
    await A.page.goto(base + '/add');
    await A.page.click('[data-type="linux"]');
    const claim = (await A.page.textContent('#install-cmd')).match(/--claim ([0-9A-Z-]{19})$/)[1];
    const url = `https://192-168-1-7.${id}.zerodesk.cc:8686/`;
    await A.ctx.route(new URL(url).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
    // Another tab of the same browser ends up in the other account: through
    // its Account page, or as an older version does (zd.account only).
    let signedB = false;
    const B = await A.ctx.newPage();
    const switchAccount = async () => {
      if (old) {
        await B.goto(base + '/account');
        await B.evaluate((k) => {
          localStorage.setItem('zd.account', JSON.stringify(k));
          ['zd.version', 'zd.pending'].forEach((x) => localStorage.removeItem(x));
          localStorage.setItem('zd.format', '2');
        }, key2.replace(/-/g, ''));
        await B.reload();
        signedB = await B.isVisible('#acc-in');
        return;
      }
      await B.goto(base + '/account');
      await B.click('#acc-signout');
      await B.click('#dialog-ok');
      await B.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 });
      signedB = /Signed in/.test(await signInWithKey(B, key2));
    };
    if (before) await switchAccount();
    const d = deriveNode(claim);
    await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
    let state = '';
    try {
      await A.page.waitForURL((u) => u.href.startsWith(url + 'q/code#p='), { timeout: 30000 });
      state = signInParts(A.page.url()).state;
    } catch { /* checked below */ }
    if (late) {
      await A.page.goto(base + '/');
      await A.page.evaluate(() => {
        const l = JSON.parse(sessionStorage.getItem('zd.expect') || '[]');
        l.forEach((e) => { e.at -= 11 * 60 * 1000; });
        sessionStorage.setItem('zd.expect', JSON.stringify(l));
      });
    }
    if (!before && !update) await switchAccount();
    const puts = [];
    A.ctx.on('request', (r) => { if (r.method() === 'PUT' && r.url().includes('/v1/vaults/')) puts.push(r.postData() || ''); });
    await A.page.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'claimed-pi', url, urls: [url], token: 'tok-' + id, public: false, state, receipt: receiptFor(d.proof, id, state) })));
    let askedUpdate = true;
    if (update) {
      await A.page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
      askedUpdate = (await A.page.isVisible('#dialog[open]')) && (await A.page.textContent('#dialog-title')).includes('Update');
      await switchAccount();
      if (askedUpdate) await A.page.click('#dialog-ok');
    }
    await A.page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
    const offered = (await A.page.isVisible('#dialog[open]')) && (await A.page.textContent('#dialog-title')).includes('Back to the device');
    const listed = (await A.page.textContent('#dev-list')).includes('claimed-pi');
    const pend = await A.page.evaluate(() => localStorage.getItem('zd.pending') || '');
    if (offered) await A.page.click('#dialog-ok');
    let back = false;
    try { await A.page.waitForURL((u) => u.href === url, { timeout: 10000 }); back = true; } catch { /* checked below */ }
    await A.page.waitForTimeout(1500);
    // The other account's list, read in a separate browser: first that it
    // was read at all (its own device is there), then that ours is not.
    const E = await newPage();
    const signedE = /Signed in/.test(await signInWithKey(E.page, key2));
    await E.page.goto(base + '/');
    await E.page.waitForSelector('#dev-list li', { timeout: 10000 }).catch(() => {});
    const listB = await E.page.textContent('#dev-list');
    check(STATE.test(state) && signedB && askedUpdate, `account switched (${label}): set up, the browser is in the other account`);
    check(signedE && listB.includes('delta'), `account switched (${label}): the other account's list was read`);
    check(!listed && !pend.includes(id) && puts.length === 0 && !listB.includes('claimed-pi'), `account switched (${label}): the device is not saved into the other account (${puts.length} PUT)`);
    check(offered && back, `account switched (${label}): the page offers to go back to the device, and goes`);
    for (const x of [A, E]) await x.ctx.close();
  };
  await run({ id: 'swapdevicesz', late: true, label: 'late receipt' });
  await run({ id: 'swapdevicesy', label: 'state within 10 minutes' });
  await run({ id: 'swapdevicesx', before: true, label: 'before the device came online' });
  await run({ id: 'swapdevicesw', late: true, old: true, label: 'older page, late receipt' });
  await run({ id: 'swapdevicesv', old: true, label: 'older page, state within 10 minutes' });
  await run({ id: 'swapdevicesu', update: true, label: 'while Update is open' });
}

// 3f. The claim a receipt is checked against is the one used afterwards.
//     A late receipt for claim C1 is being verified while another tab,
//     signed in to another account, starts claim C2: nothing is saved into
//     that account, C2 stays. Without a receipt, a confirmation that
//     another claim was started under deletes only its own claim. A
//     sign-in recorded before owners existed is not saved automatically,
//     and the page says why and offers a new sign-in code.
{
  const Q = await newPage();
  const key2 = await createAccount(Q.page, [device('dddddddddddd', 'delta')]);
  await Q.ctx.close();
  // Starts a claim in A (signed in to key1), takes it to the device and
  // back to this site after 11 minutes; returns what the receipt needs.
  const claimed = async (A, id) => {
    await A.page.goto(base + '/add');
    await A.page.click('[data-type="linux"]');
    const claim = (await A.page.textContent('#install-cmd')).match(/--claim ([0-9A-Z-]{19})$/)[1];
    const url = `https://192-168-1-7.${id}.zerodesk.cc:8686/`;
    await A.ctx.route(new URL(url).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
    const d = deriveNode(claim);
    await fetch(base + '/v1/codes', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lookup: d.lookup, blob: await sealBlob(d.encKey, url), ttl: 86400 }) });
    let state = '';
    try {
      await A.page.waitForURL((u) => u.href.startsWith(url + 'q/code#p='), { timeout: 30000 });
      state = signInParts(A.page.url()).state;
    } catch { /* checked by the caller */ }
    await A.page.goto(base + '/');
    await A.page.evaluate(() => {
      const l = JSON.parse(sessionStorage.getItem('zd.expect') || '[]');
      l.forEach((e) => { e.at -= 11 * 60 * 1000; });
      sessionStorage.setItem('zd.expect', JSON.stringify(l));
    });
    return { url, state, d, add: (extra) => base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'claimed-pi', url, urls: [url], token: 'tok-' + id, public: false, state, ...extra })) };
  };
  const newClaimIn = async (B) => {
    await B.goto(base + '/add');
    if (await B.isVisible('#start-over')) await B.click('#start-over');
    await B.click('[data-type="linux"]');
    for (const end = Date.now() + 5000; Date.now() < end; await B.waitForTimeout(100)) {
      const c = await B.evaluate(() => JSON.parse(localStorage.getItem('zd.claim') || 'null'));
      if (c && c.owner) return c.code;
    }
    return '';
  };
  const accountList = async (key) => {
    const E = await newPage();
    const signed = /Signed in/.test(await signInWithKey(E.page, key));
    await E.page.goto(base + '/');
    await E.page.waitForSelector('#dev-list li', { timeout: 10000 }).catch(() => {});
    const list = await E.page.textContent('#dev-list');
    await E.ctx.close();
    return { signed, list };
  };
  {
    // Verification held until the other tab has its new claim.
    const A = await newPage();
    await A.ctx.addInitScript(() => {
      const verify = SubtleCrypto.prototype.verify;
      SubtleCrypto.prototype.verify = async function (...a) {
        if (sessionStorage.getItem('test.hold')) { window.__inVerify = true; await new Promise((r) => { window.__releaseVerify = r; }); }
        return verify.apply(this, a);
      };
    });
    await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha')]);
    const c1 = await claimed(A, 'racedevicesz');
    const B = await A.ctx.newPage();
    await B.goto(base + '/account');
    await B.click('#acc-signout');
    await B.click('#dialog-ok');
    await B.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 });
    const signedB = /Signed in/.test(await signInWithKey(B, key2));
    const puts = [];
    A.ctx.on('request', (r) => { if (r.method() === 'PUT' && r.url().includes('/v1/vaults/')) puts.push(r.postData() || ''); });
    await A.page.evaluate(() => sessionStorage.setItem('test.hold', '1'));
    await A.page.goto(c1.add({ receipt: receiptFor(c1.d.proof, 'racedevicesz', c1.state) }));
    let held = false;
    for (const end = Date.now() + 15000; Date.now() < end && !held; await A.page.waitForTimeout(100)) held = await A.page.evaluate(() => !!window.__inVerify);
    const code2 = await newClaimIn(B);
    await A.page.evaluate(() => window.__releaseVerify && window.__releaseVerify());
    await A.page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
    const offered = (await A.page.isVisible('#dialog[open]')) && (await A.page.textContent('#dialog-title')).includes('Back to the device');
    await A.page.waitForTimeout(1500);
    const kept = await A.page.evaluate(() => (JSON.parse(localStorage.getItem('zd.claim') || 'null') || {}).code);
    const pend = await A.page.evaluate(() => localStorage.getItem('zd.pending') || '');
    const b = await accountList(key2);
    check(STATE.test(c1.state) && signedB && held && !!code2, 'claim race: set up, the receipt is being verified while the other tab starts a new claim');
    check(b.signed && b.list.includes('delta') && !b.list.includes('claimed-pi') && puts.length === 0 && !pend.includes('racedevicesz'), `claim race: the device is not saved into the other account (${puts.length} PUT)`);
    check(offered && kept === code2, `claim race: only the way back is offered, and the new claim stays (${kept === code2})`);
    await A.ctx.close();
  }
  {
    // No receipt: the confirmation was open while another claim started.
    const A = await newPage();
    const key1 = await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha')]);
    const c1 = await claimed(A, 'racedevicesy');
    await A.page.goto(c1.add({}));
    await A.page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
    const asked = (await A.page.isVisible('#dialog[open]')) && (await A.page.textContent('#dialog-title')).includes('Add this device');
    const B = await A.ctx.newPage();
    const code2 = await newClaimIn(B);
    if (asked) await A.page.click('#dialog-ok');
    await A.page.waitForTimeout(2000);
    const kept = await A.page.evaluate(() => (JSON.parse(localStorage.getItem('zd.claim') || 'null') || {}).code);
    const a = await accountList(key1);
    check(asked && !!code2 && kept === code2, `no receipt, confirmed after another claim started: that claim stays (${kept === code2})`);
    check(a.signed && a.list.includes('claimed-pi'), 'no receipt, confirmed: saved into the account the claim was made in');
    await A.ctx.close();
  }
  for (const [label, strip] of [['late receipt', 'claim'], ['state within 10 minutes', 'expect']]) {
    // A sign-in recorded by the version before owners existed.
    const A = await newPage();
    await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha')]);
    const id = strip === 'claim' ? 'olddevicesaz' : 'olddevicesay';
    const c1 = await claimed(A, id);
    await A.page.evaluate((w) => {
      if (w === 'claim') { const c = JSON.parse(localStorage.getItem('zd.claim')); delete c.owner; localStorage.setItem('zd.claim', JSON.stringify(c)); return; }
      const l = JSON.parse(sessionStorage.getItem('zd.expect') || '[]');
      l.forEach((e) => { e.at += 11 * 60 * 1000; delete e.owner; });
      sessionStorage.setItem('zd.expect', JSON.stringify(l));
    }, strip);
    await A.page.goto(c1.add(strip === 'claim' ? { receipt: receiptFor(c1.d.proof, id, c1.state) } : {}));
    await A.page.waitForSelector('#dialog[open]', { timeout: 15000 }).catch(() => {});
    const title = (await A.page.isVisible('#dialog[open]')) ? await A.page.textContent('#dialog-title') : '';
    const text = title ? await A.page.textContent('#dialog-text') : '';
    const choices = await A.page.$$eval('#dialog-choices:not([hidden]) button', (bs) => bs.map((x) => x.textContent));
    const listed = (await A.page.textContent('#dev-list')).includes('claimed-pi');
    if (choices.length === 2) await A.page.click('#dialog-choices button >> nth=1');
    let toCode = false;
    try { await A.page.waitForURL((u) => u.pathname === '/code', { timeout: 5000 }); toCode = true; } catch { /* checked below */ }
    check(title.includes('Add it again') && text.includes('updated') && !text.includes('account changed') && !listed && choices.length === 2 && toCode,
      `sign-in recorded before owners (${label}): not saved, the reason given, a new sign-in code offered ("${title}")`);
    await A.ctx.close();
  }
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

// 4e. A device with several addresses: the first that answers is opened
//     (the preferred one does not answer here, the Tailscale one does), and
//     its return with the preferred address and the state needs no question.
{
  const id = 'mnpqrstuvwxy';
  const lan = `https://192-168-1-9.${id}.zerodesk.cc:8686/`, ts = `https://100-101-102-103.${id}.zerodesk.cc:8686/`;
  const { ctx, page, errors } = await newPage();
  const probes = [];
  // A cookie that a credentialed request to the device would carry, so
  // that "no cookie" below means something; a control request shows it.
  await ctx.addCookies([{ name: 'zdcheck', value: '1', domain: '.' + id + '.zerodesk.cc', path: '/', secure: true, sameSite: 'None' }]);
  await ctx.route(new URL(lan).origin + '/**', async (r) => { probes.push({ url: r.request().url(), headers: await r.request().allHeaders() }); return r.abort('connectionrefused'); });
  await ctx.route(new URL(ts).origin + '/**', async (r) => { probes.push({ url: r.request().url(), headers: await r.request().allHeaders() }); return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); });
  await page.goto(base + '/code');
  await page.evaluate((u) => fetch(u + 'control', { mode: 'no-cors', credentials: 'include' }).catch(() => {}), ts);
  const control = probes.find((r) => r.url === ts + 'control');
  check(!!control && /zdcheck=1/.test(control.headers.cookie || ''), 'precondition: a credentialed request to the device would carry its cookie');
  probes.length = 0;
  await serveCode(ctx, [lan, ts]);
  await page.goto(base + '/code');
  await page.fill('#code', pickCode);
  await page.click('#code-go');
  let p = null;
  try {
    await page.waitForURL((u) => u.href.startsWith(ts + 'q/code#p='), { timeout: 20000 });
    p = signInParts(page.url());
  } catch { /* checked below */ }
  check(!!p && p.proof === pickKeys.proof && STATE.test(p.state), 'several addresses: the first that answers is opened');
  const checks = probes.filter((r) => r.url.endsWith('/api/hello'));
  check(checks.length === 2 && checks[0].url === lan + 'api/hello' && checks.every((r) => !('cookie' in r.headers) && !('referer' in r.headers)),
    'addresses checked in order, without cookies or referrer' + (checks.length ? ' (' + Object.keys(checks[0].headers).join(' ') + ')' : ''));
  check(!probes.some((r) => r.url.includes(pickKeys.proof) || r.url.includes(p ? p.state : '-')), 'the check carries neither the proof nor the state');
  await page.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'laptop', url: lan, urls: [lan, ts], token: 'tok', public: false, state: p && p.state })));
  await page.waitForSelector('#dev-list li', { timeout: 10000 }).catch(() => {});
  check(!(await page.isVisible('#dialog[open]')) && (await page.textContent('#dev-list')).includes('laptop'), 'its return with the preferred address and the state is added without asking');
  // Saved with the address that answered first, and the other one.
  const saved = await page.evaluate(() => JSON.parse(localStorage.getItem('zd.vault')).devices[0]);
  check(saved.url === ts && JSON.stringify(saved.urls) === JSON.stringify([ts, lan]), `saved with the address that worked first, then the others (${saved.url} ${JSON.stringify(saved.urls)})`);
  // Open: the address that worked no longer answers; the other one does.
  await ctx.unroute(new URL(lan).origin + '/**');
  await ctx.unroute(new URL(ts).origin + '/**');
  await ctx.route(new URL(ts).origin + '/**', (r) => r.abort('connectionrefused'));
  await ctx.route(new URL(lan).origin + '/**', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  await page.click('#dev-list li a');
  try {
    await page.waitForURL((u) => u.href === lan + 'q/code#t=tok', { timeout: 15000 });
    pass('Open falls back to the next saved address that answers');
  } catch { fail('Open did not fall back; at ' + page.url()); }
  check(errors.length === 0, 'several addresses without CSP violations' + (errors.length ? ': ' + errors.join(' | ') : ''));
  await ctx.close();
}

// 4f. None of the addresses answers: the user picks one; cancelled, the
//     page offers the choice again (the code's blob is gone by then).
{
  const id = 'mnpqrstuvwxz';
  const lan = `https://192-168-1-9.${id}.zerodesk.cc:8686/`, ts = `https://100-101-102-103.${id}.zerodesk.cc:8686/`;
  for (const [locale, want] of [['en-US', 'Tailscale'], ['zh-CN', '局域网'], ['ja-JP', 'ローカルネットワーク']]) {
    const { ctx, page, errors } = await newPage({ locale });
    let opened = false;
    await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => {
      if (r.request().resourceType() === 'document') { opened = true; return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); }
      return r.abort('connectionrefused');
    });
    await serveCode(ctx, [lan, ts]);
    await page.goto(base + '/code');
    await page.fill('#code', pickCode);
    await page.click('#code-go');
    await page.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 20000 }).catch(() => {});
    const labels = await page.$$eval('#dialog-choices button', (bs) => bs.map((b) => b.textContent));
    check(labels.length === 2 && labels[0].includes('192.168.1.9') && labels[1].includes('100.101.102.103') && labels.join(' ').includes(want), `${locale}: no address answered, both offered (${labels.join(' / ')})`);
    await page.click('#dialog-cancel');
    check(!opened && /\S/.test(await waitStatus(page, 'code-status')) && (await page.isVisible('#code-pick')), `${locale}: cancelled, nothing opened, the choice is offered again`);
    await page.click('#code-pick');
    await page.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 20000 });
    await page.click('#dialog-choices button >> nth=1');
    try {
      await page.waitForURL((u) => u.href.startsWith(ts + 'q/code#p=' + pickKeys.proof + '&s='), { timeout: 10000 });
      pass(`${locale}: the picked address is opened`);
    } catch { fail(`${locale}: the picked address was not opened; at ${page.url()}`); }
    check(errors.length === 0, `${locale}: chooser without CSP violations` + (errors.length ? ': ' + errors.join(' | ') : ''));
    await ctx.close();
  }
}

// 4a. A self-hosted deployment (another domain than zerodesk.cc): its
//     install command and Raspberry Pi file name this issuing server.
//     A wrong option blocks the Pi file instead of being dropped.
{
  const { ctx, page } = await newPage({ acceptDownloads: true });
  await ctx.route(base + '/add', async (r) => {
    const res = await r.fetch();
    const body = (await res.text()).replace('<meta name="zd-domain" content="zerodesk.cc">', '<meta name="zd-domain" content="certs.example.org">');
    await r.fulfill({ response: res, body });
  });
  await page.goto(base + '/add');
  await page.click('[data-type="linux"]');
  const cmd = await page.textContent('#install-cmd');
  check(cmd.includes(` --https=server --cert-server '${base}'`), 'self-hosted: install command names this issuing server');
  await page.click('[data-type="pi"]');
  const download = async () => {
    const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 5000 }), page.click('#pi-download')]);
    return readFileSync(await dl.path(), 'utf8');
  };
  const txt = await download();
  check(/^claim=[0-9A-Z-]{19}$/m.test(txt) && txt.includes('\nhttps=server\n') && txt.includes('\ncert_server=' + base + '\n'), 'self-hosted: zerodesk.txt names this issuing server');
  await page.click('.opts summary');
  await page.fill('#opt-cf', 'short');
  check(await page.isDisabled('#pi-download'), 'Pi: a wrong Cloudflare token blocks the download');
  check(await page.isVisible('#opt-status') && (await page.textContent('#opt-status')).includes("doesn't look right"), 'Pi: says which option is wrong');
  // Looks like a token, but a device cannot read it: refused here too.
  await page.fill('#opt-cf', 'eyJ' + 'a'.repeat(40));
  check(await page.isDisabled('#pi-download'), 'Pi: a token a device cannot decode blocks the download');
  await page.fill('#opt-cf', cfToken);
  await page.fill('#opt-ts', tsOptions);
  const txt2 = await download();
  check(txt2.includes('\ncloudflare_tunnel_token=' + cfToken + '\n') && txt2.includes('\ntailscale_authkey=' + tsOptions + '\n'), 'Pi: a real tunnel token and a key with options are in the file');
  // A CardputerZero from its Store uses zerodesk.cc: this page says how to switch it here first.
  await page.click('[data-type="cp0"]');
  check(await page.isVisible('#cp0-own') && (await page.textContent('#cp0-cmd')) === `sudo zerodesk-cp0 -https server -cert-server '${base}'`, 'self-hosted: CardputerZero is switched to this site before its code');
  await ctx.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base });
  check((await copied(page, '#copy-cp0')) === `sudo zerodesk-cp0 -https server -cert-server '${base}'`, 'self-hosted: the CardputerZero command copies');
  await ctx.close();
  const { ctx: c2, page: p2 } = await newPage();
  await p2.goto(base + '/add');
  await p2.click('[data-type="cp0"]');
  check(!(await p2.isVisible('#cp0-own')), 'zerodesk.cc: no switch step for CardputerZero');
  await c2.close();
}

// 4b. "#connect=" from a device's Found on this network › Connect.
{
  const alpha = device('aaaaaaaaaaaa', 'alpha'), bravo = device('bbbbbbbbbbbb', 'bravo'), charlie = device('cccccccccccc', 'charlie');
  const { ctx, page } = await newPage();
  await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  await page.goto(base + '/');
  await page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), [alpha, bravo]);
  const connect = (id, peer) => base + '/#connect=' + b64url(JSON.stringify({ v: 1, id, peer }));
  await page.goto(connect(alpha.id, bravo.id));
  await page.waitForSelector('#dialog[open]', { timeout: 5000 });
  const q = await page.textContent('#dialog-title');
  check(q.includes('alpha') && q.includes('bravo'), `#connect= asks before linking ("${q}")`);
  await page.click('#dialog-ok');
  let c = null;
  try {
    await page.waitForURL((u) => u.href.startsWith(alpha.url + 'q/connect#c='), { timeout: 5000 });
    c = unb64(new URL(page.url()).hash.slice(3));
  } catch { /* checked below */ }
  check(!!c && c.token === alpha.token && c.return === base + '/' && c.peers.length === 1 && c.peers[0].id === bravo.id && c.peers[0].token === bravo.token, '#connect= opens q/connect on that device with the found one');
  await page.goto(base + '/#linked=' + b64url(JSON.stringify({ v: 1, id: alpha.id, results: [{ id: bravo.id, added: true, reason: '' }] })));
  check((await waitStatus(page, 'dev-status')).includes('Connected'), '#linked= after #connect= reports the result');
  // The found device is not in this browser: add it with its code first, then link.
  await page.goto(connect(alpha.id, charlie.id));
  await page.waitForSelector('#dialog[open]', { timeout: 5000 });
  check((await page.textContent('#dialog-title')).includes('device it found first'), '#connect= without the found device\'s token names it and offers its sign-in code');
  await page.click('#dialog-ok');
  await page.waitForURL((u) => u.pathname === '/code', { timeout: 5000 }).then(() => pass('fallback opens the sign-in code page'), () => fail('fallback did not open the sign-in code page'));
  await page.goto(base + '/#add=' + b64url(JSON.stringify(charlie)));
  await page.waitForSelector('#dialog[open]', { timeout: 5000 });
  await page.click('#dialog-ok'); // add charlie
  let linkAsked = false;
  for (const end = Date.now() + 5000; Date.now() < end && !linkAsked; await page.waitForTimeout(100)) {
    linkAsked = (await page.isVisible('#dialog[open]')) && (await page.textContent('#dialog-title')).includes('charlie to alpha');
  }
  check(linkAsked, 'once added, the pending link is offered');
  if (linkAsked) await page.click('#dialog-ok');
  c = null;
  try {
    await page.waitForURL((u) => u.href.startsWith(alpha.url + 'q/connect#c='), { timeout: 5000 });
    c = unb64(new URL(page.url()).hash.slice(3));
  } catch { /* checked below */ }
  check(!!c && c.peers.length === 1 && c.peers[0].id === charlie.id, 'pending link opens q/connect with the newly added device');
  await ctx.close();
}

// 4b2. "#connect=" when the device the user came from is the one missing,
//      and when both are: each missing device is named by its part, and
//      they are added one at a time until the link can be made.
{
  const bravo = device('bbbbbbbbbbbb', 'bravo');
  const delta = device('dddddddddddd', 'delta'), echo = device('eeeeeeeeeeee', 'echo');
  const { ctx, page } = await newPage();
  await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  const connect = (id, peer) => base + '/#connect=' + b64url(JSON.stringify({ v: 1, id, peer }));
  const title = async () => { await page.waitForSelector('#dialog[open]', { timeout: 5000 }); return page.textContent('#dialog-title'); };
  await page.goto(base + '/');
  await page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), [bravo]);
  await page.goto(connect('aaaaaaaaaaaa', bravo.id));
  check((await title()).includes('device you came from first'), '#connect= with only the found device saved names the device it came from');
  await page.click('#dialog-cancel');

  await page.evaluate(() => { localStorage.removeItem('zd.vault'); sessionStorage.clear(); });
  await page.goto(connect(delta.id, echo.id));
  check((await title()).includes('both devices first'), '#connect= with neither saved asks for both');
  await page.click('#dialog-ok');
  await page.goto(base + '/#add=' + b64url(JSON.stringify(delta)));
  check((await title()).includes('Add this device'), 'first one: confirm adding it');
  await page.click('#dialog-ok');
  let next = '';
  for (const end = Date.now() + 5000; Date.now() < end && !next; await page.waitForTimeout(100)) {
    if (await page.isVisible('#dialog[open]')) next = await page.textContent('#dialog-title');
  }
  check(next.includes('device it found first'), `after the first, the other one is asked for ("${next}")`);
  await page.click('#dialog-ok');
  await page.goto(base + '/#add=' + b64url(JSON.stringify(echo)));
  check((await title()).includes('Add this device'), 'second one: confirm adding it');
  await page.click('#dialog-ok');
  let linkAsked = false;
  for (const end = Date.now() + 5000; Date.now() < end && !linkAsked; await page.waitForTimeout(100)) {
    linkAsked = (await page.isVisible('#dialog[open]')) && (await page.textContent('#dialog-title')).includes('echo to delta');
  }
  check(linkAsked, 'with both added, the link is offered');
  if (linkAsked) await page.click('#dialog-ok');
  let c = null;
  try {
    await page.waitForURL((u) => u.href.startsWith(delta.url + 'q/connect#c='), { timeout: 5000 });
    c = unb64(new URL(page.url()).hash.slice(3));
  } catch { /* checked below */ }
  check(!!c && c.token === delta.token && c.peers.length === 1 && c.peers[0].id === echo.id, 'and it opens q/connect on the device the user came from');
  await ctx.close();
}

// 4b3. Token limits count UTF-8 bytes, as the device does: a token of 100
//      Chinese characters (300 bytes) is never sent in a link.
{
  const plain = device('ffffffffffff', 'plain'), wide = { ...device('gggggggggggg', 'wide'), token: '汉'.repeat(100) };
  const { ctx, page } = await newPage();
  let visited = '';
  await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => { visited = r.request().url(); return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); });
  await page.goto(base + '/');
  await page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), [plain, wide]);
  await page.reload();
  await page.click('#dev-connect');
  const msg = await waitStatus(page, 'dev-status').catch(() => '');
  check(!visited && /can't reach each other/.test(msg), `a 300-byte token is not put in a link for either device ("${msg}"${visited ? ', went to ' + visited.slice(0, 60) : ''})`);
  await ctx.close();
}

// 4c. "Connect them" with 18 devices: batches of at most 16 peers, each
//     link within the device's size limit, every pair once.
{
  const ids = 'abcdefghijkmnpqrstu'.slice(0, 18).split('').map((ch) => ch.repeat(12));
  const list = ids.map((id, i) => device(id, 'device-' + i));
  const { ctx, page } = await newPage();
  await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  await page.goto(base + '/');
  await page.evaluate((l) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: l })), list);
  await page.reload();
  await page.click('#dev-connect');
  const pairs = new Set();
  let visits = 0, ok = true;
  for (;;) {
    try { await page.waitForURL((u) => u.pathname === '/q/connect', { timeout: 5000 }); } catch { break; }
    visits++;
    const raw = Buffer.from(new URL(page.url()).hash.slice(3), 'base64url');
    const c = JSON.parse(raw.toString());
    const target = list.find((d) => d.token === c.token);
    if (!target || c.peers.length > 16 || raw.length > 16384) ok = false;
    for (const p of c.peers) pairs.add(target.id + '>' + p.id);
    await page.goto(base + '/#linked=' + b64url(JSON.stringify({ v: 1, id: target.id, results: c.peers.map((p) => ({ id: p.id, added: true, reason: '' })) })));
    if (visits > 60) break;
  }
  check(ok && pairs.size === 18 * 17 && visits === 36, `18 devices: ${visits} visits, ${pairs.size} links, each at most 16 peers`);
  check((await waitStatus(page, 'dev-status')).includes('Connected'), 'all batches reported');
  await ctx.close();
}

// 4d. Sync: signing out while a vault read is under way writes nothing back;
//     an old browser neither brings back a removed device nor rebuilds a
//     deleted vault; a failed save is shown; storage that can't be written
//     still keeps the claim for this tab.
// syncEnded resolves with the result of the next sync the page finishes.
const syncEnded = (page) => page.evaluate(() => new Promise((r) => window.addEventListener('zd-sync', (e) => r(e.detail), { once: true })));
{
  const A = await newPage();
  const keyA = await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha'), device('bbbbbbbbbbbb', 'bravo')]);
  // The GET of the sync that runs on load is held until the user has
  // signed out; it is released only once it has really arrived.
  let release, arrived;
  const gate = new Promise((r) => { release = r; });
  const entered = new Promise((r) => { arrived = r; });
  const puts = [];
  await A.ctx.route('**/v1/vaults/**', async (r) => {
    if (r.request().method() === 'GET') { arrived(); await gate; }
    if (r.request().method() === 'PUT') puts.push(r.request().url());
    await r.continue();
  });
  await A.page.goto(base + '/account');
  const ended = syncEnded(A.page);
  const held = await Promise.race([entered.then(() => true), new Promise((r) => setTimeout(() => r(false), 10000))]);
  check(held, 'sign out during a sync: the vault read is under way');
  await A.page.click('#acc-signout');
  await A.page.click('#dialog-ok');
  await A.page.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 }).catch(() => {});
  check(await A.page.evaluate(() => !localStorage.getItem('zd.account')), 'sign out during a sync: signed out while the read is held');
  release();
  const result = await ended;
  check(result === 'stale' && puts.length === 0 && await A.page.evaluate(() => !localStorage.getItem('zd.vault') && !localStorage.getItem('zd.account')),
    `sign out during a sync: the sync ends without writing anything back (${result}, ${puts.length} PUT)`);
  await A.ctx.unroute('**/v1/vaults/**');

  // Signed out while the sync encrypts its write: nothing is sent.
  {
    const H = await newPage();
    await H.ctx.addInitScript(() => {
      const enc = SubtleCrypto.prototype.encrypt;
      SubtleCrypto.prototype.encrypt = async function (...a) {
        if (window.__hold) { window.__inEncrypt = true; await window.__hold; }
        return enc.apply(this, a);
      };
    });
    await createAccount(H.page, [device('aaaaaaaaaaaa', 'alpha')]);
    await H.page.goto(base + '/');
    await storeState(H.page, 'saved');
    const hp = [];
    H.page.on('request', (r) => { if (r.method() === 'PUT' && r.url().includes('/v1/vaults/')) hp.push(r.url()); });
    await H.page.evaluate(() => { window.__hold = new Promise((r) => { window.__release = r; }); });
    const done = syncEnded(H.page);
    await H.page.evaluate((h) => { location.hash = h; }, '#add=' + b64url(JSON.stringify(device('cccccccccccc', 'charlie'))));
    await H.page.waitForSelector('#dialog[open]', { timeout: 5000 });
    await H.page.click('#dialog-ok');
    let inEncrypt = false;
    for (const end = Date.now() + 10000; Date.now() < end && !inEncrypt; await H.page.waitForTimeout(50)) inEncrypt = await H.page.evaluate(() => !!window.__inEncrypt);
    check(inEncrypt, 'sign out while encrypting: the sync is encrypting its write');
    await H.page.click('.nav a[data-route="account"]');
    await H.page.click('#acc-signout');
    await H.page.click('#dialog-ok');
    await H.page.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 }).catch(() => {});
    check(await H.page.evaluate(() => !localStorage.getItem('zd.account')), 'sign out while encrypting: signed out before the encryption ends');
    await H.page.evaluate(() => window.__release());
    const r = await done;
    check(r === 'stale' && hp.length === 0, `sign out while encrypting: nothing is sent to the old vault (${r}, ${hp.length} PUT)`);
    await H.ctx.close();
  }

  // B signs in and removes bravo; A still holds bravo and syncs later.
  const msgA = await signInWithKey(A.page, keyA);
  const B = await newPage();
  const msgB = await signInWithKey(B.page, keyA);
  check(/Signed in/.test(msgA) && /Signed in/.test(msgB), 'two browsers on one account key');
  await B.page.goto(base + '/');
  await B.page.locator('#dev-list li', { hasText: 'bravo' }).locator('button').click();
  await B.page.click('#dialog-ok');
  await B.page.locator('#dev-list li', { hasText: 'bravo' }).waitFor({ state: 'detached', timeout: 5000 });
  check(await storeState(B.page, 'saved'), 'removal saved');
  await A.page.goto(base + '/');
  check(await storeState(A.page, 'saved'), 'old browser synced');
  check(!(await A.page.textContent('#dev-list')).includes('bravo'), 'old browser does not bring back a removed device');
  await B.page.reload();
  check(await storeState(B.page, 'saved') && !(await B.page.textContent('#dev-list')).includes('bravo'), 'removed device stays removed in the vault');

  // A deletes the vault; B, still signed in, must not rebuild it.
  await A.page.goto(base + '/account');
  await A.page.click('#acc-delete');
  await A.page.click('#dialog-ok');
  check(/Deleted/.test(await waitStatus(A.page, 'acc-status')), 'vault deleted');
  await B.page.goto(base + '/');
  await B.page.waitForTimeout(2000);
  check(await B.page.evaluate(() => !localStorage.getItem('zd.account')), 'other browser signs out of a deleted vault');
  const E = await newPage();
  check(/Nothing is saved/.test(await signInWithKey(E.page, keyA)), 'deleted vault not rebuilt by the other browser');

  // A failed save is shown, not "Saved with your account key".
  const C = await newPage();
  const keyC = await createAccount(C.page, [device('aaaaaaaaaaaa', 'alpha')]);
  void keyC;
  await C.ctx.route('**/v1/vaults/**', (r) => (r.request().method() === 'PUT' ? r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }) : r.continue()));
  await C.page.goto(base + '/#add=' + b64url(JSON.stringify(device('cccccccccccc', 'charlie'))));
  await C.page.waitForSelector('#dialog[open]', { timeout: 5000 });
  await C.page.click('#dialog-ok');
  check(await storeState(C.page, 'failed') && (await C.page.textContent('#dev-store')).includes('Not saved to your account yet') && (await C.page.isVisible('#dev-store-retry')), 'failed save shown with a retry');
  // Account shows the same state, not "saved".
  await C.page.click('.nav a[data-route="account"]');
  await C.page.waitForSelector('#acc-in:not([hidden])');
  check((await C.page.textContent('#acc-sync')).includes('Not saved to your account yet') && (await C.page.isVisible('#acc-retry')) && !(await C.page.textContent('#acc-sync')).includes('are saved'), 'Account: a failed save is shown there too, with a retry');
  await C.ctx.unroute('**/v1/vaults/**');
  await C.page.click('#acc-retry');
  let accSaved = false;
  for (const end = Date.now() + 10000; Date.now() < end && !accSaved; await C.page.waitForTimeout(100)) accSaved = (await C.page.getAttribute('#acc-sync', 'data-state')) === 'saved';
  check(accSaved && (await C.page.textContent('#acc-sync')).includes('saved with your account key') && !(await C.page.isVisible('#acc-retry')), 'Account: retry saves it, and then it says so');
  await C.page.click('.nav a[data-route="devices"]');
  check(await storeState(C.page, 'saved'), 'retry saves it');

  // localStorage that throws on write: the claim still works in this tab.
  const S = await newPage();
  await S.ctx.addInitScript(() => { Storage.prototype.setItem = function () { throw new DOMException('full', 'QuotaExceededError'); }; });
  await S.page.goto(base + '/add');
  await S.page.click('[data-type="linux"]');
  check(/--claim [0-9A-Z]{4}(-[0-9A-Z]{4}){3}$/.test(await S.page.textContent('#install-cmd')), 'storage that cannot be written: the claim is still shown');
  await S.page.click('.nav a[data-route="devices"]');
  await S.page.waitForTimeout(400);
  check((await S.page.textContent('#dev-store')).includes('only until this tab is reloaded or closed'), 'storage that cannot be written: the page says the list lasts until a reload');
  // An account made here is held in memory only: Account says a reload ends it.
  await S.page.click('.nav a[data-route="account"]');
  await S.page.click('#acc-create');
  await S.page.waitForSelector('#dialog[open]', { timeout: 10000 });
  await S.page.click('#dialog-ok');
  await S.page.waitForSelector('#acc-in:not([hidden])', { timeout: 10000 }).catch(() => {});
  check((await S.page.textContent('#acc-sync')).includes('You stay signed in only until this tab is reloaded or closed'), 'storage that cannot be written: Account says the sign-in lasts until a reload');
  for (const x of [A, B, C, E, S]) await x.ctx.close();
}

// 4g. Signing out after storage filled up: the account key and the device
//     tokens leave localStorage itself, not only this tab's memory; when
//     they cannot be removed, the page says so.
{
  const F = await newPage();
  await F.ctx.addInitScript(() => {
    const set = Storage.prototype.setItem, del = Storage.prototype.removeItem;
    Storage.prototype.setItem = function (k, v) { if (this === window.localStorage && window.__full) throw new DOMException('full', 'QuotaExceededError'); return set.call(this, k, v); };
    Storage.prototype.removeItem = function (k) { if (this === window.localStorage && window.__stuck) throw new DOMException('no', 'SecurityError'); return del.call(this, k); };
  });
  await createAccount(F.page, [device('aaaaaaaaaaaa', 'alpha')]);
  await F.page.goto(base + '/');
  await storeState(F.page, 'saved');
  await F.page.evaluate(() => { window.__full = true; });
  await F.page.evaluate((h) => { location.hash = h; }, '#add=' + b64url(JSON.stringify(device('cccccccccccc', 'charlie'))));
  await F.page.waitForSelector('#dialog[open]', { timeout: 5000 });
  await F.page.click('#dialog-ok');
  await F.page.waitForSelector('#dev-store[data-disk="list"][data-state="saved"]', { timeout: 10000 }).catch(() => {});
  const before = await F.page.evaluate(() => [localStorage.getItem('zd.account'), localStorage.getItem('zd.vault')]);
  check(!!before[0] && !!before[1] && !before[1].includes('charlie') && (await F.page.getAttribute('#dev-store', 'data-disk')) === 'list', 'storage full: the key and the old list are still on disk, the page runs in memory');
  // Two results, each said: saved to the account, not to this browser's storage.
  const devText = await F.page.textContent('#dev-store');
  check(devText.includes('Saved with your account key') && devText.includes('gets it back from your account') && !devText.includes('only until'),
    `storage full, saved to the account: Your devices says both, and not that the change lasts until a reload ("${devText.trim()}")`);
  await F.page.click('.nav a[data-route="account"]');
  await F.page.waitForSelector('#acc-in:not([hidden])');
  const accText = await F.page.textContent('#acc-sync');
  check(accText.includes('saved with your account key') && accText.includes("couldn't write the list") && !accText.includes('only until') && (await F.page.getAttribute('#acc-sync', 'data-disk')) === 'list',
    `storage full, saved to the account: Account says the local write failed too ("${accText.trim()}")`);
  // Neither write works: both pages say the change is lost on a reload.
  await F.ctx.route('**/v1/vaults/**', (r) => (r.request().method() === 'PUT' ? r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }) : r.continue()));
  await F.page.click('.nav a[data-route="devices"]');
  await F.page.evaluate((h) => { location.hash = h; }, '#add=' + b64url(JSON.stringify(device('dddddddddddd', 'delta'))));
  await F.page.waitForSelector('#dialog[open]', { timeout: 5000 });
  await F.page.click('#dialog-ok');
  await F.page.waitForSelector('#dev-store[data-disk="list"][data-state="failed"]', { timeout: 10000 }).catch(() => {});
  const devFail = await F.page.textContent('#dev-store');
  await F.page.click('.nav a[data-route="account"]');
  const accFail = await F.page.textContent('#acc-sync');
  check(devFail.includes('Not saved to your account yet') && devFail.includes('loses it') && accFail.includes('Not saved to your account yet') && accFail.includes('loses it'),
    `storage full, account save failed: both pages say a reload loses the change ("${devFail.trim()}" / "${accFail.trim()}")`);
  await F.ctx.unroute('**/v1/vaults/**');
  await F.page.click('#acc-signout');
  await F.page.click('#dialog-ok');
  await F.page.waitForSelector('#acc-out:not([hidden])');
  const left = await F.page.evaluate(() => ['zd.account', 'zd.vault', 'zd.pending', 'zd.version', 'zd.format'].filter((k) => localStorage.getItem(k) !== null));
  check(left.length === 0, 'storage full, then sign out: nothing of the account left in localStorage' + (left.length ? ' (' + left.join(', ') + ')' : ''));
  await F.page.reload();
  await F.page.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 }).then(() => pass('after a reload the browser is still signed out'), () => fail('after a reload the browser is signed in again'));

  // Removal itself fails: the page says so, and acts signed out.
  const keyG = await createAccount(F.page, [device('aaaaaaaaaaaa', 'alpha')]);
  void keyG;
  await F.page.evaluate(() => { window.__stuck = true; });
  await F.page.click('#acc-signout');
  await F.page.click('#dialog-ok');
  const msg = await waitStatus(F.page, 'acc-status').catch(() => '');
  check(/could not be cleared/.test(msg) && (await F.page.isVisible('#acc-out')), `a removal that fails is reported ("${msg}")`);
  await F.ctx.close();
}

// 4g2. Another tab signed in after this one loaded: its key and list are
//      on disk although this tab saw none at start. A sign-out here whose
//      removals the browser refuses must say so.
{
  const A = await newPage();
  await A.ctx.addInitScript(() => {
    const del = Storage.prototype.removeItem;
    Storage.prototype.removeItem = function (k) { if (this === window.localStorage && window.__stuck) throw new DOMException('no', 'SecurityError'); return del.call(this, k); };
  });
  await A.page.goto(base + '/');
  check(await A.page.evaluate(() => !['zd.account', 'zd.vault', 'zd.pending', 'zd.version', 'zd.format'].some((k) => localStorage.getItem(k) !== null)), 'cross-tab: this tab loaded with no account stored');
  const B = await A.ctx.newPage();
  await createAccount(B, [device('aaaaaaaaaaaa', 'alpha')]);
  await A.page.click('.nav a[data-route="account"]');
  await A.page.waitForSelector('#acc-in:not([hidden])', { timeout: 5000 }).catch(() => {});
  check(await A.page.isVisible('#acc-in'), 'cross-tab: this tab shows the account the other tab saved');
  await A.page.evaluate(() => { window.__stuck = true; });
  await A.page.click('#acc-signout');
  await A.page.click('#dialog-ok');
  const msg = await waitStatus(A.page, 'acc-status').catch(() => '');
  check(/could not be cleared/.test(msg) && await B.evaluate(() => !!localStorage.getItem('zd.account')), `cross-tab: a refused removal is reported although this tab saw nothing at start ("${msg}")`);
  await A.ctx.close();
}

// 4h. A browser signed in with an older version keeps only zd.vault. A
//     device it holds that the vault does not is neither dropped nor
//     uploaded silently: a copy is kept and the user decides.
{
  const O = await newPage();
  const key = await createAccount(O.page, [device('aaaaaaaaaaaa', 'alpha')]);
  const norm = key.replace(/-/g, '');
  const old = async () => {
    await O.page.evaluate(([k, list]) => {
      localStorage.clear();
      localStorage.setItem('zd.account', JSON.stringify(k));
      localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list }));
    }, [norm, [device('aaaaaaaaaaaa', 'alpha'), device('cccccccccccc', 'charlie')]]);
    await O.page.goto(base + '/');
  };
  const asked = async () => {
    await O.page.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 10000 }).catch(() => {});
    return (await O.page.isVisible('#dialog[open]')) ? O.page.textContent('#dialog-text') : '';
  };
  await old();
  const q = await asked();
  check(q.includes('charlie') && !q.includes('alpha'), `old-format browser: asked about the device only it has ("${q}")`);
  check(await O.page.evaluate(() => !!localStorage.getItem('zd.recover')), 'old-format browser: a copy is kept while the question is open');
  await O.page.click('#dialog-cancel');
  await O.page.reload();
  check((await asked()).includes('charlie'), 'old-format browser: cancelled, the next visit asks again');
  await O.page.click('#dialog-choices button >> nth=0'); // keep
  const settled = async (want) => {
    for (const end = Date.now() + 10000; Date.now() < end; await O.page.waitForTimeout(100)) {
      if (await O.page.evaluate(() => !localStorage.getItem('zd.recover')) && (await O.page.textContent('#dev-list')).includes('charlie') === want) return storeState(O.page, 'saved');
    }
    return false;
  };
  check(await settled(true), 'old-format browser: kept, the device is in the list');
  const P = await newPage();
  await signInWithKey(P.page, key);
  await P.page.goto(base + '/');
  await P.page.waitForSelector('#dev-list li', { timeout: 10000 });
  check((await P.page.textContent('#dev-list')).includes('charlie'), 'old-format browser: kept, the device is in the account');
  // Removed in another browser: the old copy asks again; "Remove" keeps the account's list.
  await P.page.locator('#dev-list li', { hasText: 'charlie' }).locator('button').click();
  await P.page.click('#dialog-ok');
  await P.page.locator('#dev-list li', { hasText: 'charlie' }).waitFor({ state: 'detached', timeout: 5000 });
  check(await storeState(P.page, 'saved'), 'removed in the other browser');
  await old();
  check((await asked()).includes('charlie'), 'old-format browser after a removal elsewhere: asked');
  await O.page.click('#dialog-choices button >> nth=1'); // remove
  check(await settled(false),
    'old-format browser: removed, the account\'s list stays and the copy is gone');
  // A browser of this version is not asked.
  await O.page.reload();
  await O.page.waitForTimeout(1500);
  check(!(await O.page.isVisible('#dialog[open]')), 'this version\'s browser is not asked');
  for (const x of [O, P]) await x.ctx.close();
}

// 4i. The kept copy of an old-format browser, still undecided, and sign
//     out: the question names those devices; they are saved first, or
//     removed only when the user says so.
{
  const O = await newPage();
  const key = await createAccount(O.page, [device('aaaaaaaaaaaa', 'alpha')]);
  const norm = key.replace(/-/g, '');
  const old = async () => {
    await O.page.evaluate(([k, list]) => {
      localStorage.clear();
      localStorage.setItem('zd.account', JSON.stringify(k));
      localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list }));
    }, [norm, [device('aaaaaaaaaaaa', 'alpha'), device('cccccccccccc', 'charlie')]]);
    await O.page.goto(base + '/');
    await O.page.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 10000 });
    await O.page.click('#dialog-cancel'); // not now
    await O.page.click('.nav a[data-route="account"]');
    await O.page.click('#acc-signout');
    await O.page.waitForSelector('#dialog[open]', { timeout: 5000 });
    const choices = await O.page.$$eval('#dialog-choices:not([hidden]) button', (bs) => bs.length);
    return { text: await O.page.textContent('#dialog-text'), choices };
  };
  const q1 = await old();
  check(q1.text.includes('charlie') && q1.choices === 2, `sign out with an undecided kept copy: the question names it and offers to save it first ("${q1.text}")`);
  await O.page.click('#dialog-choices button >> nth=1'); // sign out and remove
  await O.page.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 }).catch(() => {});
  check(await O.page.isVisible('#acc-out') && await O.page.evaluate(() => !localStorage.getItem('zd.recover') && !localStorage.getItem('zd.account')), 'removed explicitly: signed out, the copy is gone');
  await old();
  await O.page.click('#dialog-choices button >> nth=0'); // save, then sign out
  await O.page.waitForSelector('#acc-out:not([hidden])', { timeout: 10000 }).catch(() => {});
  check(await O.page.isVisible('#acc-out') && await O.page.evaluate(() => !localStorage.getItem('zd.recover')), 'saved first: then signed out');
  const P = await newPage();
  await signInWithKey(P.page, key);
  await P.page.goto(base + '/');
  await P.page.waitForSelector('#dev-list li', { timeout: 10000 });
  check((await P.page.textContent('#dev-list')).includes('charlie'), 'saved first: the device is in the account');
  for (const x of [O, P]) await x.ctx.close();
}

// 4j. The question about a kept copy belongs to the account it was asked
//     for: another tab signs out and into another account meanwhile, and
//     "Keep them" writes nothing to that one.
{
  const Q = await newPage();
  const key2 = await createAccount(Q.page, [device('dddddddddddd', 'delta')]);
  await Q.ctx.close();
  const A = await newPage();
  const key1 = await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha')]);
  await A.page.evaluate(([k, list]) => {
    localStorage.clear();
    localStorage.setItem('zd.account', JSON.stringify(k));
    localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list }));
  }, [key1.replace(/-/g, ''), [device('aaaaaaaaaaaa', 'alpha'), device('cccccccccccc', 'charlie')]]);
  await A.page.goto(base + '/');
  await A.page.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 10000 });
  check((await A.page.textContent('#dialog-text')).includes('charlie'), 'other account: the question is open in this tab');
  const B = await A.ctx.newPage();
  await B.goto(base + '/account');
  await B.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 10000 });
  await B.click('#dialog-cancel');
  await B.click('#acc-signout');
  await B.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 5000 });
  await B.click('#dialog-choices button >> nth=1');
  await B.waitForSelector('#acc-out:not([hidden])', { timeout: 5000 });
  check(/Signed in/.test(await signInWithKey(B, key2)), 'other account: the other tab signed in to another account');
  const puts = [];
  A.page.on('request', (r) => { if (r.method() === 'PUT' && r.url().includes('/v1/vaults/')) puts.push(r.url()); });
  await A.page.click('#dialog-choices button >> nth=0'); // keep them
  await A.page.waitForTimeout(2500);
  check(puts.length === 0 && await A.page.evaluate(() => !(localStorage.getItem('zd.pending') || '').includes('charlie')), `other account: "Keep them" wrote nothing for it (${puts.length} PUT)`);
  const E = await newPage();
  await signInWithKey(E.page, key2);
  await E.page.goto(base + '/');
  await E.page.waitForSelector('#dev-list li', { timeout: 10000 });
  const l2 = await E.page.textContent('#dev-list');
  check(l2.includes('delta') && !l2.includes('charlie'), 'other account: its list has none of the old account\'s devices');
  for (const x of [A, E]) await x.ctx.close();
}

// 4k. Open, then the device is removed or the browser signs out while its
//     first address is checked, here or in another tab: the stale check is
//     cancelled and nothing is opened. A token changed meanwhile is the one
//     used.
{
  const id = 'openqrstuvwx';
  const lan = `https://192-168-1-9.${id}.zerodesk.cc:8686/`, ts = `https://100-101-102-103.${id}.zerodesk.cc:8686/`;
  const dev = { v: 1, id, name: 'laptop', url: lan, urls: [lan, ts], token: 'tok-old', public: false };
  const setup = async (signed) => {
    const X = await newPage();
    const seen = [];
    let arrived;
    const first = new Promise((r) => { arrived = r; });
    await X.ctx.route(new URL(lan).origin + '/**', (r) => { seen.push(r.request().url()); arrived(); /* never answers */ });
    await X.ctx.route(new URL(ts).origin + '/**', (r) => { seen.push(r.request().url()); return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); });
    if (signed) await createAccount(X.page, [dev]);
    else {
      await X.page.goto(base + '/');
      await X.page.evaluate((d) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: [d] })), dev);
    }
    await X.page.goto(base + '/');
    await X.page.waitForSelector('#dev-list li a', { timeout: 10000 });
    await X.page.click('#dev-list li a');
    // The first address must really be under check before anything is done.
    const probed = await Promise.race([first.then(() => true), new Promise((r) => setTimeout(() => r(false), 5000))]);
    return { X, seen: Object.assign(seen, { probed: probed && seen.includes(lan + 'api/hello') }) };
  };
  const notOpened = async (X, seen) => {
    if (!seen.probed) return false; // the first check never happened: nothing was tested
    await X.page.waitForTimeout(4500);
    return new URL(X.page.url()).origin === new URL(base).origin && !seen.some((u) => u.startsWith(ts));
  };
  {
    const { X, seen } = await setup(false);
    await X.page.locator('#dev-list li', { hasText: 'laptop' }).locator('button').click();
    await X.page.click('#dialog-ok');
    check(await notOpened(X, seen), 'removed while its address is checked: not opened, the next address not checked');
    await X.ctx.close();
  }
  {
    const { X, seen } = await setup(true);
    await X.page.click('.nav a[data-route="account"]');
    await X.page.click('#acc-signout');
    await X.page.click('#dialog-ok');
    check(await notOpened(X, seen), 'signed out while its address is checked: not opened');
    await X.ctx.close();
  }
  {
    const { X, seen } = await setup(false);
    const Y = await X.ctx.newPage();
    await Y.goto(base + '/');
    await Y.locator('#dev-list li', { hasText: 'laptop' }).locator('button').click();
    await Y.click('#dialog-ok');
    check(await notOpened(X, seen), 'removed in another tab while its address is checked: not opened');
    await X.ctx.close();
  }
  {
    const { X } = await setup(false);
    const Y = await X.ctx.newPage();
    await Y.goto(base + '/#add=' + b64url(JSON.stringify({ ...dev, token: 'tok-new' })));
    await Y.waitForSelector('#dialog[open]', { timeout: 5000 });
    await Y.click('#dialog-ok');
    let to = '';
    try { await X.page.waitForURL((u) => u.href.startsWith(ts + 'q/code#t='), { timeout: 10000 }); to = X.page.url(); } catch { /* checked below */ }
    check(to === ts + 'q/code#t=tok-new', `token changed in another tab while checking: the current one is used (${to || 'not opened'})`);
    await X.ctx.close();
  }
}

// 4l. "Connect them" sends each peer with all its addresses, url first,
//     and only names of that peer: the device picks one it reaches.
{
  const aId = 'pppppppppppp', bId = 'qqqqqqqqqqqq';
  const aLan = `https://192-168-1-2.${aId}.zerodesk.cc:8686/`;
  const bTs = `https://100-101-102-104.${bId}.zerodesk.cc:8686/`, bLan = `https://192-168-1-3.${bId}.zerodesk.cc:8686/`;
  const foreign = 'https://192-168-1-4.zzzzzzzzzzzz.zerodesk.cc:8686/';
  const { ctx, page } = await newPage();
  await ctx.route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }));
  await page.goto(base + '/');
  // A list as an older page may have stored it: one name of another device among the addresses.
  await page.evaluate((list) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: list })), [
    { v: 1, id: aId, name: 'alpha', url: aLan, token: 'tok-a', public: false },
    { v: 1, id: bId, name: 'bravo', url: bTs, urls: [bTs, foreign, bLan], token: 'tok-b', public: false }]);
  await page.reload();
  await page.click('#dev-connect');
  const links = [];
  for (let i = 0; i < 2; i++) {
    try { await page.waitForURL((u) => u.pathname === '/q/connect', { timeout: 5000 }); } catch { break; }
    const c = unb64(new URL(page.url()).hash.slice(3));
    links.push(c);
    await page.goto(base + '/#linked=' + b64url(JSON.stringify({ v: 1, id: c.token === 'tok-a' ? aId : bId, results: c.peers.map((p) => ({ id: p.id, added: true, reason: '' })) })));
  }
  const toA = links.find((c) => c.token === 'tok-a'), toB = links.find((c) => c.token === 'tok-b');
  const pb = toA && toA.peers[0], pa = toB && toB.peers[0];
  check(!!pb && pb.url === bTs && JSON.stringify(pb.urls) === JSON.stringify([bTs, bLan]), `a peer goes with its own addresses, url first (${JSON.stringify(pb && pb.urls)})`);
  check(!!pa && JSON.stringify(pa.urls) === JSON.stringify([aLan]), 'a peer with one address names it in urls too');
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
  // With a modal dialog open the page behind it is inert and covered: only
  // the dialog's own elements are checked against each other.
  const top = document.querySelector('dialog[open]') || document;
  const leaves = [...top.querySelectorAll('h1,h2,p,a,button,input,code,summary,svg.motif,.brand,.type-t,.type-s,.steps li,.row-title,.row-sub,label > span,small,.howto li,.wait-row')]
    .filter(visible).filter((el) => !el.closest('.status.hidden'))
    .filter((el) => !(el.tagName === 'A' && el.closest('p')) && !el.closest('.type') || el.classList.contains('type-t') || el.classList.contains('type-s'));
  const rgb = (s) => (s.match(/[\d.]+/g) || []).map(Number);
  const lum = ([r, g, b]) => { const f = (c) => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
  const bgOf = (el) => { for (let e = el; e; e = e.parentElement) { const c = rgb(getComputedStyle(e).backgroundColor); if (c.length >= 3 && (c.length < 4 || c[3] > 0.5)) return c; } return rgb(getComputedStyle(document.body).backgroundColor); };
  // Text wider than its own box is cut off or runs over its neighbours.
  for (const el of leaves) {
    if (['H1', 'H2', 'P'].includes(el.tagName) && el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 1) out.push(`${el.tagName} "${el.textContent.trim().slice(0, 24)}" wider than its box (${el.scrollWidth} > ${el.clientWidth})`);
  }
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
  ['add-pi-error', '/add', async (p) => { await p.click('[data-type="pi"]'); await p.click('.opts summary'); await p.fill('#opt-ts', 'nope'); await p.fill('#opt-cf', 'short'); await p.waitForTimeout(300); }],
  ['devices-unsynced', '/', async (p) => {
    await p.route('**/v1/vaults/**', (r) => r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }));
    await p.evaluate(() => { localStorage.setItem('zd.account', JSON.stringify('0000000000000000000000AB')); localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: [
      { id: 'aaaaaaaaaaaa', name: 'office-pi', url: 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/', token: 't', public: false }] })); });
    await p.reload();
    await storeState(p, 'failed');
  }],
  ['devices-disk', '/', async (p) => {
    // An account whose sync fails, in a browser that can't write the list.
    await p.route('**/v1/vaults/**', (r) => r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }));
    await p.evaluate(() => { localStorage.setItem('zd.account', JSON.stringify('0000000000000000000000AB')); localStorage.setItem('zd.format', '2'); });
    await p.reload();
    await p.evaluate(() => { const set = Storage.prototype.setItem; Storage.prototype.setItem = function (k, v) { if (k === 'zd.vault') throw new DOMException('full', 'QuotaExceededError'); return set.call(this, k, v); }; });
    await p.evaluate((h) => { location.hash = h; }, '#add=' + b64url(JSON.stringify({ v: 1, id: 'aaaaaaaaaaaa', name: 'office-pi', url: 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/', token: 't', public: false })));
    await p.waitForSelector('#dialog[open]', { timeout: 5000 });
    await p.click('#dialog-ok');
    await p.waitForSelector('#dev-store[data-disk="list"][data-state="failed"]', { timeout: 10000 });
  }],
  ['signout-recover', '/account', async (p) => {
    // An old-format browser whose kept copy is undecided, signing out.
    await p.route('**/v1/vaults/**', (r) => r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"x"}' }));
    await p.evaluate(() => {
      const pi = { id: 'aaaaaaaaaaaa', name: 'office-pi', url: 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/', token: 't', public: false };
      const vps = { id: 'bbbbbbbbbbbb', name: 'vps-singapore', url: 'https://bbbbbbbbbbbb.zerodesk.cc:8686/', token: 't', public: true };
      localStorage.setItem('zd.account', JSON.stringify('0000000000000000000000AB')); localStorage.setItem('zd.format', '2');
      localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: [pi] }));
      localStorage.setItem('zd.recover', JSON.stringify({ v: 1, devices: [pi, vps] }));
    });
    await p.reload();
    await p.waitForSelector('#acc-retry:not([hidden])', { timeout: 10000 });
    await p.click('#acc-signout');
    await p.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 5000 });
  }],
  ['update-long-name', '/', async (p) => {
    const d = { v: 1, id: 'aaaaaaaaaaaa', name: 'workstationinthebasementofficeracktwo', url: 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/', token: 't', public: false };
    await p.evaluate((x) => localStorage.setItem('zd.vault', JSON.stringify({ v: 1, devices: [x] })), d);
    await p.goto(base + '/#add=' + b64url(JSON.stringify({ ...d, token: 'other' })));
    await p.waitForSelector('#dialog[open]', { timeout: 5000 });
  }],
  ['old-signin', '/', async (p) => {
    // A return for a sign-in recorded before owners existed.
    const url = 'https://192-168-1-23.aaaaaaaaaaaa.zerodesk.cc:8686/';
    await p.evaluate((u) => sessionStorage.setItem('zd.expect', JSON.stringify([{ origins: [new URL(u).origin], id: 'aaaaaaaaaaaa', state: 'S'.repeat(22), claim: '', used: '', account: 'none', at: Date.now() }])), url);
    await p.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id: 'aaaaaaaaaaaa', name: 'office-pi', url, token: 't', public: false, state: 'S'.repeat(22) })));
    await p.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 10000 });
  }],
  ['code', '/code', null],
  ['code-pick', '/code', async (p) => {
    const id = 'mnpqrstuvwx2';
    await p.context().route((u) => u.hostname.endsWith('.zerodesk.cc'), (r) => r.abort('connectionrefused'));
    await serveCode(p.context(), [`https://192-168-100-200.${id}.zerodesk.cc:8686/`, `https://100-101-102-103.${id}.zerodesk.cc:8686/`, `https://2001-db8-1234-5678-9abc-def0-1234-5678.${id}.zerodesk.cc:8686/`]);
    await p.fill('#code', pickCode);
    await p.click('#code-go');
    await p.waitForSelector('#dialog[open] #dialog-choices button', { timeout: 20000 });
  }],
  ['account', '/account', null],
];
for (const scheme of ['light', 'dark']) {
  for (const width of [1440, 375]) {
    for (const locale of ['en-US', 'zh-CN', 'ja-JP']) {
      for (const [name, path, setup] of screens) {
        if (locale !== 'en-US' && !['devices-list', 'add-linux', 'add-pi-error', 'devices-unsynced', 'devices-disk', 'signout-recover', 'update-long-name', 'old-signin', 'account', 'code-pick'].includes(name)) continue;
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
