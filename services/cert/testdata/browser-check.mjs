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
  await ctx.route(new URL(lan).origin + '/**', (r) => { probes.push(r.request()); return r.abort('connectionrefused'); });
  await ctx.route(new URL(ts).origin + '/**', (r) => { probes.push(r.request()); return r.fulfill({ status: 200, contentType: 'text/html', body: '<p>device</p>' }); });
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
  const checks = probes.filter((r) => r.url().endsWith('/api/hello'));
  check(checks.length === 2 && checks[0].url() === lan + 'api/hello' && checks.every((r) => !r.headers().cookie && !r.headers().referer), 'addresses checked in order, without cookies or referrer');
  check(!probes.some((r) => r.url().includes(pickKeys.proof) || r.url().includes(p ? p.state : '-')), 'the check carries neither the proof nor the state');
  await page.goto(base + '/#add=' + b64url(JSON.stringify({ v: 1, id, name: 'laptop', url: lan, urls: [lan, ts], token: 'tok', public: false, state: p && p.state })));
  await page.waitForSelector('#dev-list li', { timeout: 10000 }).catch(() => {});
  check(!(await page.isVisible('#dialog[open]')) && (await page.textContent('#dev-list')).includes('laptop'), 'its return with the preferred address and the state is added without asking');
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
  check((await page.textContent('#dialog-title')).includes('other device first'), '#connect= without the found device\'s token offers its sign-in code');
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
{
  const A = await newPage();
  const keyA = await createAccount(A.page, [device('aaaaaaaaaaaa', 'alpha'), device('bbbbbbbbbbbb', 'bravo')]);
  let release;
  const gate = new Promise((r) => { release = r; });
  await A.ctx.route('**/v1/vaults/**', async (r) => { if (r.request().method() === 'GET') await gate; await r.continue(); });
  await A.page.goto(base + '/account');
  await A.page.click('#acc-signout');
  await A.page.click('#dialog-ok');
  release();
  await A.page.waitForTimeout(1500);
  check(await A.page.evaluate(() => !localStorage.getItem('zd.vault') && !localStorage.getItem('zd.account')), 'sign out during a sync: nothing written back');
  await A.ctx.unroute('**/v1/vaults/**');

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
  await C.ctx.unroute('**/v1/vaults/**');
  await C.page.click('#dev-store-retry');
  check(await storeState(C.page, 'saved'), 'retry saves it');

  // localStorage that throws on write: the claim still works in this tab.
  const S = await newPage();
  await S.ctx.addInitScript(() => { Storage.prototype.setItem = function () { throw new DOMException('full', 'QuotaExceededError'); }; });
  await S.page.goto(base + '/add');
  await S.page.click('[data-type="linux"]');
  check(/--claim [0-9A-Z]{4}(-[0-9A-Z]{4}){3}$/.test(await S.page.textContent('#install-cmd')), 'storage that cannot be written: the claim is still shown');
  await S.page.click('.nav a[data-route="devices"]');
  await S.page.waitForTimeout(400);
  check((await S.page.textContent('#dev-store')).includes("can't save anything"), 'storage that cannot be written: the page says so');
  for (const x of [A, B, C, E, S]) await x.ctx.close();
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
        if (locale !== 'en-US' && !['devices-list', 'add-linux', 'add-pi-error', 'devices-unsynced', 'account', 'code-pick'].includes(name)) continue;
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
