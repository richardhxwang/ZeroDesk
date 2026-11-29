// Desktop, App Store and Settings › Terminal checks (Astra round 5): the
// replies they depend on are mocked in the page, so they run against any
// agent started in CardputerZero mode, e.g.
//   (cd agent && go run . -addr 127.0.0.1:18791 -also '' -no-auth -platform cp0)
//   node tests/e2e/desk.mjs 18791 [test name prefix]
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer } from 'node:https';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const port = process.argv[2] || 18700;
const only = process.argv[3] || '';
const BASE = `http://127.0.0.1:${port}`;

let fails = 0;
const expect = (cond, msg) => {
	console.log((cond ? 'PASS ' : 'FAIL ') + msg);
	if (!cond) fails++;
};

// The device's HTTPS name (the tour and probe tests): a local HTTPS server under a name
// Chrome resolves to 127.0.0.1, with a throwaway self-signed certificate. It answers the
// probe (/api/hello) as a test says, signs in at /q/<key> by sending the browser on to /
// as the agent does (handleQRLogin: a real redirect, which keeps the URL fragment), and
// with app: true passes everything else on to this agent.
const name_state = { hello: () => true, app: false, seen: { hello: 0, q: 0 } };
const cert_dir = mkdtempSync(join(tmpdir(), 'zd-e2e-'));
execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-subj', '/CN=zd-name.test', '-keyout', join(cert_dir, 'k.pem'), '-out', join(cert_dir, 'c.pem')], { stdio: 'ignore' });
const name_server = createServer({ key: readFileSync(join(cert_dir, 'k.pem')), cert: readFileSync(join(cert_dir, 'c.pem')) }, async (req, res) => {
	const u = new URL(req.url, 'https://x');
	if (u.pathname === '/api/hello') {
		name_state.seen.hello++;
		if (!name_state.hello(name_state.seen.hello)) return req.socket.destroy();
		res.writeHead(200, { 'content-type': 'application/json', 'access-control-allow-origin': '*' });
		return res.end('{"ok":true}');
	}
	if (u.pathname.startsWith('/q/')) {
		name_state.seen.q++;
		res.writeHead(303, { location: '/' });
		return res.end();
	}
	if (!name_state.app) {
		res.writeHead(200, { 'content-type': 'text/html' });
		return res.end('<!doctype html><title>moved</title>');
	}
	const chunks = [];
	for await (const c of req) chunks.push(c);
	const headers = { ...req.headers };
	delete headers.host;
	delete headers['accept-encoding'];
	try {
		const up = await fetch(BASE + u.pathname + u.search, { method: req.method, headers, body: chunks.length ? Buffer.concat(chunks) : undefined, redirect: 'manual' });
		const out = {};
		up.headers.forEach((v, k) => {
			if (k !== 'content-encoding' && k !== 'content-length' && k !== 'transfer-encoding') out[k] = v;
		});
		res.writeHead(up.status, out);
		res.end(Buffer.from(await up.arrayBuffer()));
	} catch {
		res.writeHead(502);
		res.end();
	}
});
await new Promise((r) => name_server.listen(0, '127.0.0.1', r));
const HTTPS_NAME = `https://zd-name.test:${name_server.address().port}`;

// no proxy: a system proxy would be asked for the made-up name and close the connection
const b = await chromium.launch({ channel: 'chrome', headless: true, args: ['--host-resolver-rules=MAP zd-name.test 127.0.0.1', '--no-proxy-server'] });

// The first-sign-in tour would cover the desktop (and block clicks on the Dock) in a
// fresh browser: it is marked seen at the device's address unless a test is about it
// (tour: false). Other origins (the HTTPS name in the tour tests) get nothing preset.
async function page(prefs = {}, extra = {}, { tour = true } = {}) {
	const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true });
	await ctx.addInitScript(
		([p, x, base]) => {
			localStorage.setItem('zerodesk:preferences', JSON.stringify({ lang: 'en', seen_terminal_settings: true, open_cardputer: false, ...p }));
			if (location.origin === base) for (const [k, v] of Object.entries(x)) localStorage.setItem(k, JSON.stringify(v));
		},
		[prefs, tour ? { [TOUR]: true, ...extra } : extra, new URL(BASE).origin],
	);
	return { ctx, p: await ctx.newPage() };
}

const TOUR = 'zerodesk:tour:v1';
const tour_popover = (p) => p.locator('.driver-popover.zd-tour');
async function until(cond, ms) {
	const end = Date.now() + ms;
	while (Date.now() < end) {
		if (await cond().catch(() => false)) return true;
		await sleep(250);
	}
	return false;
}

// The secure address as /api/https reports it (agent/https.go).
const https_status = (over = {}) => ({
	mode: 'zerodesk', state: 'ready', ready: true, id: 'abc', domain: 'zerodesk.cc', host: 'zd-name.test', url: `${HTTPS_NAME}/`, port: name_server.address().port,
	public: '', reachable: true, names: null, not_after: '', entry: '', server: '', own_domain: '', has_token: false, cleanup: null, ...over,
});

// The device at its HTTPS name (name_server) for one test; this browser's hand-off key
// from the device at its plain address.
async function https_name(ctx, { app = false, hello = () => true } = {}) {
	Object.assign(name_state, { app, hello, seen: { hello: 0, q: 0 } });
	await ctx.route(`${BASE}/api/https/handoff`, (r) => r.fulfill({ json: { url: `${HTTPS_NAME}/q/onetimekey`, check: `${HTTPS_NAME}/api/hello` } }));
	return name_state.seen;
}

async function close_windows(p) {
	for (let i = 0; i < 6; i++) {
		const c = p.locator('section.window [aria-label="close"]').first();
		if (!(await c.count())) break;
		await c.click();
		await sleep(300);
	}
}

// An App Store window of a machine with Flathub (this agent runs the
// CardputerZero Store: the window is told otherwise), with a failing update
// check and a category of two pages.
async function flathub_window() {
	const { ctx, p } = await page();
	await ctx.route('**/api/session', async (r) => {
		const res = await r.fetch();
		const j = await res.json();
		if (j.capabilities) j.capabilities.store_kind = 'flathub';
		return r.fulfill({ response: res, json: j });
	});
	const status = { fails: true, refreshed: 0 };
	await ctx.route('**/api/flathub/status*', (r) => {
		if (r.request().url().includes('refresh=1')) status.refreshed++;
		const s = { flatpak: true, remote: true, arch: 'aarch64', graphical_session: true, package_manager: 'apt', apps: [] };
		return r.fulfill({ json: status.fails ? { ...s, updates_error: 'flatpak: error: Unable to load summary from remote flathub' } : s });
	});
	const fhapp = (n) => ({ id: `org.test.App${n}`, package: '', title: `Game ${n}`, summary: 'A game', description: '', categories: ['Game'], author: 't', version: '1', published_at: '', updated_at: '', license: '', source_repo: '', icon: '', size: 0 });
	const pages = [];
	await ctx.route('**/api/flathub/list*', (r) => {
		const u = new URL(r.request().url());
		const page = Number(u.searchParams.get('page') || 1);
		pages.push(`${u.searchParams.get('c')}:${page}`);
		if (u.searchParams.get('c') !== 'cat:game') return r.fulfill({ json: { apps: [], pages: 1, total: 0 } });
		const apps = page === 1 ? [1, 2, 3].map(fhapp) : page === 2 ? [4, 5].map(fhapp) : [];
		return r.fulfill({ json: { apps, pages: 2, total: 5 } });
	});
	await p.goto(BASE, { waitUntil: 'networkidle' });
	await close_windows(p);
	await p.locator('[aria-label="App Store"]').first().click();
	await sleep(2000);
	return { ctx, p, win: p.locator('section.window.active'), status, pages };
}

const tests = {
	// The first sign-in in a browser shows the tour once; closed, it does not come back.
	async tour_first_signin() {
		const { ctx, p } = await page({}, {}, { tour: false });
		await ctx.route(`${BASE}/api/https`, (r) => r.fulfill({ json: https_status({ mode: 'off', state: 'off', ready: false, url: '' }) }));
		await p.goto(BASE, { waitUntil: 'networkidle' });
		expect(await until(() => tour_popover(p).isVisible(), 15000), 'a fresh browser sees the tour');
		await p.getByRole('button', { name: 'Close Tour' }).click();
		await sleep(500);
		expect((await p.evaluate((k) => localStorage.getItem(k), TOUR)) === 'true', 'closing the tour marks it seen');
		await p.reload({ waitUntil: 'networkidle' });
		expect(!(await until(() => tour_popover(p).isVisible(), 9000)), 'a seen tour does not show again');
		await ctx.close();
	},

	// While the certificate is on its way the page may still move to HTTPS: the tour waits,
	// and starts once the page is known to stay (here: HTTPS turned off).
	async tour_waits_for_https_move() {
		const { ctx, p } = await page({}, {}, { tour: false });
		let st = https_status({ state: 'working', ready: false, url: '' });
		await ctx.route(`${BASE}/api/https`, (r) => r.fulfill({ json: st }));
		await p.goto(BASE, { waitUntil: 'networkidle' });
		expect(!(await until(() => tour_popover(p).isVisible(), 10000)), 'no tour while the move to HTTPS is pending');
		st = https_status({ mode: 'off', state: 'off', ready: false, url: '' });
		expect(await until(() => tour_popover(p).isVisible(), 45000), 'the tour starts once the page stays on HTTP');
		await ctx.close();
	},

	// The tour played while the move is still pending (here from the menu): once the name is
	// ready, the page does not move in the middle of it, and moves on when it is closed,
	// carrying the tour's mark (no second tour at the HTTPS name).
	async tour_holds_https_move() {
		const { ctx, p } = await page();
		let st = https_status({ state: 'working', ready: false, url: '' });
		await ctx.route('**/api/https', (r) => r.fulfill({ json: st }));
		const seen = await https_name(ctx, { app: true });
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.evaluate(() => {
			localStorage.removeItem('zerodesk:tour:v1');
			window.dispatchEvent(new Event('zerodesk-tour'));
		});
		expect(await until(() => tour_popover(p).isVisible(), 5000), 'the tour is playing');
		st = https_status();
		expect(await until(async () => seen.hello >= 1, 45000), `the name was checked once ready (${seen.hello})`);
		await sleep(3000);
		expect(p.url().startsWith(BASE) && (await tour_popover(p).isVisible()), `no move in the middle of the tour (${p.url()})`);
		await p.getByRole('button', { name: 'Close Tour' }).click();
		expect(await until(async () => p.url().startsWith(HTTPS_NAME), 15000), `moved on once the tour ended (${p.url()})`);
		await p.waitForLoadState('networkidle').catch(() => {});
		expect(!(await until(() => tour_popover(p).isVisible(), 9000)), 'the tour does not show again at the HTTPS name');
		expect((await p.evaluate(() => localStorage.getItem('zerodesk:tour:v1'))) === 'true', 'the HTTPS name keeps it as seen');
		await ctx.close();
	},

	// The tour starts (here from the menu) while the hand-off key is on its way: when the key
	// comes, the page does not move in the middle of the tour; once it is closed a new key
	// is asked for (the first may have expired meanwhile) and the page moves with that one.
	async tour_starts_during_handoff() {
		const { ctx, p } = await page();
		await ctx.route('**/api/https', (r) => r.fulfill({ json: https_status() }));
		Object.assign(name_state, { app: false, hello: () => true, seen: { hello: 0, q: 0 } });
		let posts = 0;
		let release = null;
		await ctx.route(`${BASE}/api/https/handoff`, async (r) => {
			const n = ++posts;
			if (n === 1) await new Promise((res) => (release = res));
			return r.fulfill({ json: { url: `${HTTPS_NAME}/q/key${n}`, check: `${HTTPS_NAME}/api/hello` } });
		});
		const used = [];
		ctx.on('request', (r) => {
			if (r.url().startsWith(`${HTTPS_NAME}/q/`)) used.push(r.url().slice(HTTPS_NAME.length));
		});
		await p.goto(BASE);
		expect(await until(async () => release !== null, 15000), `the hand-off key was asked for (${posts})`);
		await p.evaluate(() => {
			localStorage.removeItem('zerodesk:tour:v1');
			window.dispatchEvent(new Event('zerodesk-tour'));
		});
		expect(await until(() => tour_popover(p).isVisible(), 8000), 'the tour is playing');
		release();
		await sleep(3000);
		expect(p.url().startsWith(BASE) && (await tour_popover(p).isVisible()), `the key came during the tour: no move in the middle of it (${p.url()})`);
		expect(used.length === 0, `no key used during the tour (${used})`);
		await p.getByRole('button', { name: 'Close Tour' }).click();
		expect(await until(async () => p.url().startsWith(HTTPS_NAME), 15000), `moved on once the tour ended (${p.url()})`);
		expect(posts === 2 && used.length === 1 && used[0] === '/q/key2', `with a new key (${posts} asked, used ${used})`);
		await ctx.close();
	},

	// A tour finished at the plain address is not shown again at the HTTPS name the browser
	// moves to (and one not finished yet is shown there, not before the move).
	async tour_carried_to_https() {
		for (const seen of [true, false]) {
			const { ctx, p } = await page({}, {}, { tour: seen });
			await ctx.route('**/api/https', (r) => r.fulfill({ json: https_status() }));
			await https_name(ctx, { app: true });
			await p.goto(BASE);
			expect(await until(async () => p.url().startsWith(HTTPS_NAME), 15000), `moved to the HTTPS name (${p.url()})`);
			await p.waitForLoadState('networkidle').catch(() => {});
			if (seen) {
				expect(!(await until(() => tour_popover(p).isVisible(), 9000)), 'a tour seen over HTTP does not show again over HTTPS');
				expect((await p.evaluate((k) => localStorage.getItem(k), TOUR)) === 'true', 'the HTTPS name keeps it as seen');
				expect(!p.url().includes('#'), `the mark is taken out of the address (${p.url()})`);
			} else {
				expect(await until(() => tour_popover(p).isVisible(), 15000), 'a tour not seen yet shows at the HTTPS name');
			}
			await ctx.close();
		}
	},

	// The HTTPS name just got its certificate and does not answer at first (DNS on its way):
	// the check is repeated and the page moves once it answers. A name that keeps not
	// answering leaves the page on HTTP, and a reload checks again.
	async t14_probe_retried() {
		const a = await page();
		await a.ctx.route('**/api/https', (r) => r.fulfill({ json: https_status() }));
		const seen = await https_name(a.ctx, { hello: (n) => n > 2 });
		await a.p.goto(BASE);
		expect(await until(async () => a.p.url().startsWith(HTTPS_NAME), 40000), `moved after two failed checks (${seen.hello} checks, ${a.p.url()})`);
		await a.ctx.close();

		const b2 = await page();
		await b2.ctx.route('**/api/https', (r) => r.fulfill({ json: https_status() }));
		const never = await https_name(b2.ctx, { hello: () => false });
		await b2.p.goto(BASE);
		await until(async () => never.hello >= 5, 150000);
		await sleep(20000);
		const before = never.hello;
		expect(before === 5 && b2.p.url().startsWith(BASE), `a name that keeps not answering: checked ${before} times (5), stays (${b2.p.url()})`);
		await b2.p.reload({ waitUntil: 'networkidle' });
		await until(async () => never.hello > before, 10000);
		expect(never.hello > before, `a reload checks again (${before} → ${never.hello})`);
		await b2.ctx.close();
	},

	// Settings › General › Secure Address: unknown until a read works (not "ZeroDesk"); a
	// failed read with an older setting in memory does not count as read; a later good read
	// fills the form.
	async t50_secure_address_unknown() {
		const { ctx, p } = await page();
		let reply = 'fail';
		let domain = 'a.example';
		await ctx.route(`${BASE}/api/https`, (r) =>
			reply === 'fail' ? r.abort('connectionreset') : r.fulfill({ json: https_status({ mode: 'domain', own_domain: domain, domain, url: '', has_token: true }) }),
		);
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		const open = async () => {
			await p.locator('[aria-label="Settings"]').first().click();
			await sleep(1000);
			const win = p.locator('section.window.active');
			await win.getByText('General', { exact: true }).first().click();
			await sleep(1200);
			return win;
		};
		const form = async (win) => {
			const sel = win.locator('select[aria-label="Certificate"]');
			await sel.scrollIntoViewIfNeeded();
			const field = win.locator('input[placeholder="home.example.com"]');
			return {
				mode: await sel.inputValue(),
				shown: (await sel.locator('option:checked').innerText()).trim(),
				disabled: await sel.isDisabled(),
				domain: (await field.count()) ? await field.inputValue() : null,
			};
		};
		let win = await open();
		let f = await form(win);
		expect(f.mode === '' && f.shown === 'Unknown' && f.disabled, `first read failed: shown as unknown (${JSON.stringify(f)})`);
		expect((await win.getByText('The secure address setting could not be read.').count()) === 1, 'the failure is said');
		await shot(p, 'secure-address-unknown');
		reply = 'ok';
		expect(await until(async () => (await form(win)).domain === 'a.example', 12000), `a later good read fills the form (${JSON.stringify(await form(win))})`);
		f = await form(win);
		expect(f.mode === 'domain' && !f.disabled, `filled from the read (${JSON.stringify(f)})`);
		await close_windows(p);

		// opened again: the read fails, the setting kept from before is not taken as read
		reply = 'fail';
		domain = 'b.example';
		win = await open();
		f = await form(win);
		expect(f.mode === '' && f.shown === 'Unknown', `a failed read with an older setting in memory: unknown (${JSON.stringify(f)})`);
		reply = 'ok';
		expect(await until(async () => (await form(win)).domain === 'b.example', 12000), `the next good read corrects it (${JSON.stringify(await form(win))})`);
		await ctx.close();
	},

	// Secure Address: a change that takes this page's HTTPS address away while the device
	// knows no other address this browser reaches (move.stay) leaves the page where it is
	// and says so; a removal that is no longer retried is shown as such.
	async t50_move_stay_and_stopped_cleanup() {
		const { ctx, p } = await page();
		const cleanup = [
			{ what: 'zerodesk.cc', error: 'refused', stopped: true },
			{ what: 'example.com', error: 'timeout' },
		];
		let puts = 0;
		await ctx.route(`${BASE}/api/https`, (r) => {
			if (r.request().method() === 'PUT') {
				puts++;
				return r.fulfill({ json: { ...https_status({ mode: 'off', state: 'off', ready: false, url: '', cleanup }), move: { url: '', public: false, stay: true } } });
			}
			return r.fulfill({ json: https_status({ cleanup }) });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="Settings"]').first().click();
		await sleep(1000);
		const win = p.locator('section.window.active');
		await win.getByText('General', { exact: true }).first().click();
		await sleep(1500);
		const sel = win.locator('select[aria-label="Certificate"]');
		await sel.scrollIntoViewIfNeeded();
		expect((await win.getByText('ZeroDesk no longer retries this by itself', { exact: false }).count()) === 1, 'a removal no longer retried says so');
		expect((await win.getByText('ZeroDesk keeps trying.', { exact: false }).count()) === 1, 'a removal still retried says so');
		const before = p.url();
		await sel.selectOption('off');
		expect(await until(async () => puts === 1 && (await win.getByText('Open the device at its local address', { exact: false }).count()) === 1, 8000), `move.stay: told to open the local address (${puts} saves)`);
		await sleep(1500);
		expect(p.url() === before, `move.stay: the page stays (${p.url()})`);
		await shot(p, 'secure-address-stay');
		await ctx.close();
	},

	// Secure Address: a read sent before a change and answered after it shows the setting from
	// before: it is dropped. The form and the setting stay as saved, and a stale "ready" does
	// not stop following a change whose certificate is still on its way.
	async t_r7_stale_read_after_save() {
		const domain = { mode: 'domain', own_domain: 'a.example', domain: 'a.example', has_token: true };
		const working = { state: 'working', ready: false, url: '' };
		for (const [what, first, pick, saved, stale] of [
			['Off saved', https_status(working), 'off', https_status({ mode: 'off', state: 'off', ready: false, url: '' }), https_status()],
			['ZeroDesk saved over a domain', https_status({ ...domain, ...working }), 'zerodesk', https_status(working), https_status(domain)],
		]) {
			const { ctx, p } = await page();
			await ctx.addInitScript(() => sessionStorage.setItem('zd_https_tried', '1')); // this page does not move
			let phase = 'before';
			let release = null;
			let puts = 0;
			let after = 0;
			await ctx.route(`${BASE}/api/https`, async (r) => {
				if (r.request().method() === 'PUT') {
					puts++;
					return r.fulfill({ json: saved });
				}
				if (phase === 'hold' && !release) {
					await new Promise((res) => (release = res));
					return r.fulfill({ json: stale });
				}
				if (phase === 'after') after++;
				return r.fulfill({ json: phase === 'after' ? saved : first });
			});
			await p.goto(BASE, { waitUntil: 'networkidle' });
			await close_windows(p);
			await p.locator('[aria-label="Settings"]').first().click();
			await sleep(1000);
			const win = p.locator('section.window.active');
			await win.getByText('General', { exact: true }).first().click();
			const sel = win.locator('select[aria-label="Certificate"]');
			expect(await until(async () => (await sel.inputValue()) === first.mode, 8000), `${what}: the form shows the setting read (${await sel.inputValue()})`);
			phase = 'hold';
			expect(await until(async () => release !== null, 8000), `${what}: a read is on its way`);
			await sel.scrollIntoViewIfNeeded();
			await sel.selectOption(pick);
			expect(await until(async () => puts === 1 && (await sel.inputValue()) === pick, 8000), `${what}: saved (${puts} saves, ${await sel.inputValue()})`);
			phase = 'after';
			release(); // the read sent before the change answers now
			await sleep(1500);
			const shown = (await sel.locator('option:checked').innerText()).trim();
			expect((await sel.inputValue()) === pick, `${what}: the late read does not change the form back (${await sel.inputValue()}, "${shown}")`);
			expect((await win.getByText('zd-name.test', { exact: false }).count()) === 0, `${what}: the late read's address is not shown`);
			if (saved.state === 'working') {
				const n = after;
				expect(await until(async () => after > n, 8000), `${what}: the change is still followed (${n} → ${after} reads)`);
			}
			await ctx.close();
		}
	},

	// Secure Address: the device refuses a change that takes this page's address away when it
	// knows no other address this browser reaches (409 no_way_back). The page asks; Cancel
	// changes nothing, Change Anyway sends the same change again with leave: true.
	async t16_no_way_back_asks() {
		const { ctx, p } = await page();
		await ctx.addInitScript(() => sessionStorage.setItem('zd_https_tried', '1')); // this page does not move
		const puts = [];
		await ctx.route(`${BASE}/api/https`, (r) => {
			if (r.request().method() !== 'PUT') return r.fulfill({ json: https_status() });
			const body = JSON.parse(r.request().postData() || '{}');
			puts.push(body);
			if (!body.leave) return r.fulfill({ status: 409, json: { error: 'This change takes away the address this browser uses.', code: 'no_way_back' } });
			return r.fulfill({ json: { ...https_status({ mode: 'off', state: 'off', ready: false, url: '' }), move: { url: '', public: false, stay: true } } });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="Settings"]').first().click();
		await sleep(1000);
		const win = p.locator('section.window.active');
		await win.getByText('General', { exact: true }).first().click();
		const sel = win.locator('select[aria-label="Certificate"]');
		expect(await until(async () => (await sel.inputValue()) === 'zerodesk', 8000), 'the setting is read');
		const ask = win.getByText('This page may stop working', { exact: false });
		const go = win.getByRole('button', { name: 'Change Anyway' });

		await sel.scrollIntoViewIfNeeded();
		await sel.selectOption('off');
		expect(await until(async () => (await ask.count()) === 1 && (await go.count()) === 1, 8000), `refused with no_way_back: the page asks (${puts.length} saves)`);
		expect((await win.getByText('This change takes away the address', { exact: false }).count()) === 0, 'the refusal is not shown as an error');
		await shot(p, 'secure-address-leave-ask');
		await win.getByRole('button', { name: 'Cancel' }).click();
		await sleep(1000);
		expect(puts.length === 1 && !puts[0].leave, `Cancel: nothing more is sent (${JSON.stringify(puts)})`);
		expect((await ask.count()) === 0 && (await sel.inputValue()) === 'zerodesk', `Cancel: the question goes, the mode in force is shown (${await sel.inputValue()})`);
		expect((await win.getByText('Open the device at its local address', { exact: false }).count()) === 0, 'Cancel: nothing was changed');

		await sel.selectOption('off');
		expect(await until(async () => (await go.count()) === 1, 8000), 'asked again');
		await go.click();
		expect(await until(async () => puts.length === 3, 8000), `Change Anyway sends the change again (${puts.length} saves)`);
		const { leave, ...again } = puts[2] ?? {};
		expect(leave === true && JSON.stringify(again) === JSON.stringify(puts[1]), `the same change with leave: true (${JSON.stringify(puts.slice(1))})`);
		expect(await until(async () => (await win.getByText('Open the device at its local address', { exact: false }).count()) === 1, 8000), 'then told to open the local address (move.stay)');
		expect((await sel.inputValue()) === 'off' && (await ask.count()) === 0, `saved as Off, the question is gone (${await sel.inputValue()})`);
		await ctx.close();
	},

	// Finder: a device app opens its virtual screen only once the device is known to have no
	// web-app list; a failed request opens nothing and says so, and opening again retries.
	async t16_finder_fallback() {
		const { ctx, p } = await page({}, { 'zerodesk:dock-pins': { apps: [{ id: 'foo', name: 'Foo' }] } });
		await ctx.route('**/api/apps', (r) => r.fulfill({ json: [{ id: 'foo', name: 'Foo', terminal: false, hasIcon: false }] }));
		let mode = 'fail';
		let hits = 0;
		await ctx.route('**/api/webapps', (r) => {
			hits++;
			if (mode === 'fail') return r.abort('connectionreset');
			return r.fulfill({ json: [] });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		const windows = () => p.locator('section.window').count();
		const before = await windows();
		hits = 0;
		await p.locator('button[aria-label="Foo"]').first().click();
		await sleep(1500);
		expect((await windows()) === before, `failed web-app list: no window opens (${before} → ${await windows()})`);
		expect(hits >= 2, `the list was asked for again before giving up (${hits} requests)`);
		const banner = await p.getByText('Couldn’t open the app').count();
		expect(banner > 0, 'failed web-app list: a banner says the app could not open');
		mode = 'ok';
		await p.locator('button[aria-label="Foo"]').first().click();
		await sleep(1500);
		expect((await windows()) === before + 1, `opening again after the network is back opens the app (${await windows()})`);
		await ctx.close();

		// an agent from before web apps: its page fallback answers, the virtual screen opens
		const o = await page({}, { 'zerodesk:dock-pins': { apps: [{ id: 'foo', name: 'Foo' }] } });
		await o.ctx.route('**/api/apps', (r) => r.fulfill({ json: [{ id: 'foo', name: 'Foo', terminal: false, hasIcon: false }] }));
		const old_page = await (await fetch(`${BASE}/no-such-page`)).text(); // the page fallback
		expect(old_page.includes('<div id="root"></div>'), 'the agent serves its web UI page for a route it does not have');
		await o.ctx.route('**/api/webapps', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: old_page }));
		await o.p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(o.p);
		const n0 = await o.p.locator('section.window').count();
		await o.p.locator('button[aria-label="Foo"]').first().click();
		await sleep(1500);
		expect((await o.p.locator('section.window').count()) === n0 + 1, 'an agent without web apps: the virtual screen opens');
		await o.ctx.close();
	},

	// Update All on a CardputerZero: every update needs the password; one panel asks once and
	// every update is handed over with it.
	async t45_update_all_one_password() {
		const { ctx, p } = await page();
		const app = (id, title) => ({ id, package: id, title, summary: '', description: '', categories: ['Utilities'], author: 't', version: '2.0', installed: '1.0', update: true, published_at: '2026-11-01', updated_at: '2026-11-01', license: 'MIT', source_repo: '', icon: '', size: 1000 });
		await ctx.route('**/api/store/catalog*', (r) => r.fulfill({ json: { apps: [app('alpha', 'Alpha'), app('beta', 'Beta'), app('gamma', 'Gamma')] } }));
		const posts = [];
		await ctx.route('**/api/store/jobs', (r) => {
			if (r.request().method() !== 'POST') return r.fulfill({ json: { jobs: [] } });
			const body = r.request().postDataJSON();
			posts.push(body);
			if (body.password !== 'pw') return r.fulfill({ status: 403, json: { error: 'password needed', need_password: true } });
			return r.fulfill({ status: 202, json: { id: `job-${body.id}` } });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="App Store"]').first().click();
		await sleep(2000);
		const win = p.locator('section.window.active');
		await win.getByText('Updates', { exact: true }).first().click();
		await sleep(800);
		await win.getByRole('button', { name: 'Update All' }).click();
		await sleep(800);
		const panel = p.locator('input[type="password"]:visible');
		expect((await panel.count()) === 1, `one password panel (${await panel.count()})`);
		await panel.fill('pw');
		await panel.press('Enter');
		await sleep(1500);
		const with_pw = posts.filter((x) => x.password === 'pw').map((x) => x.id).sort();
		expect(with_pw.join(',') === 'alpha,beta,gamma', `every update handed over with the password (got ${with_pw})`);
		expect((await p.locator('input[type="password"]:visible').count()) === 0, 'no panel left open');
		await ctx.close();
	},

	// Two installs failed: each gets its alert, one after the other, and each read alert
	// lets the device forget that job.
	async t45_every_failure_shows() {
		const { ctx, p } = await page();
		await ctx.route('**/api/store/catalog*', (r) => r.fulfill({ json: { apps: [] } }));
		const job = (id, name) => ({ id, app: id, action: 'install', name, state: 'failed', pct: -1, error: `${name} failed to install`, created: '2026-11-29T00:00:00Z' });
		let list = [job('j1', 'Alpha'), job('j2', 'Beta')];
		const deleted = [];
		await ctx.route(/\/api\/store\/jobs(\/\w+)?$/, (r) => {
			const m = /\/api\/store\/jobs\/(\w+)$/.exec(r.request().url());
			if (r.request().method() === 'DELETE' && m) {
				deleted.push(m[1]);
				list = list.filter((j) => j.id !== m[1]);
				return r.fulfill({ json: { ok: true } });
			}
			return r.fulfill({ json: { jobs: list } });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="App Store"]').first().click();
		await sleep(2000);
		const alert = p.locator('[role="alertdialog"]');
		expect((await alert.count()) === 1 && (await alert.innerText()).includes('Alpha failed'), 'the first failure shows');
		await alert.getByRole('button').click();
		await sleep(400);
		expect((await alert.count()) === 1 && (await alert.innerText()).includes('Beta failed'), 'after OK the second failure shows');
		await alert.getByRole('button').click();
		await sleep(400);
		expect((await alert.count()) === 0, 'after the second OK no alert is left');
		expect(deleted.join(',') === 'j1,j2', `each read failure is cleared on the device (${deleted})`);
		await ctx.close();
	},

	// Flathub: a failed update check is not "up to date" and can be retried; a category
	// is read page by page.
	async t46_flathub_update_check() {
		const { ctx, p, win, status } = await flathub_window();
		await win.getByText('Updates', { exact: true }).first().click();
		await sleep(800);
		expect((await win.getByText('Couldn’t Check for Updates').count()) === 1, 'a failed update check says so');
		expect((await win.getByText('All apps are up to date.').count()) === 0, 'a failed update check is not "up to date"');
		expect((await win.getByText('Unable to load summary').count()) === 1, 'the reason shows');
		await shot(p, 'store-updates-failed');
		status.fails = false;
		await win.getByRole('button', { name: 'Retry' }).click();
		await sleep(800);
		expect(status.refreshed >= 2, `Retry checks again (${status.refreshed} refreshes)`);
		expect((await win.getByText('All apps are up to date.').count()) === 1, 'after a good check: up to date');
		await ctx.close();
	},

	async t46_flathub_pages() {
		const { ctx, p, win, pages } = await flathub_window();
		await win.getByText('Categories', { exact: true }).first().click();
		await sleep(500);
		await win.locator('button.cat', { hasText: 'Games' }).first().click();
		await sleep(1000);
		expect((await win.getByText(/^Game \d$/).count()) === 3, `first page: 3 apps (${await win.getByText(/^Game \d$/).count()})`);
		const more = win.getByRole('button', { name: 'Load More' });
		expect((await more.count()) === 1, 'Load More shows while Flathub has more');
		await shot(p, 'store-load-more');
		await more.click();
		await sleep(1000);
		expect((await win.getByText(/^Game \d$/).count()) === 5, `after Load More: 5 apps (${await win.getByText(/^Game \d$/).count()})`);
		expect(pages.includes('cat:game:2'), `page 2 was asked for (${pages})`);
		expect((await more.count()) === 0, 'no Load More after the last page');
		await ctx.close();
	},

	// A window of this device on another desktop: its icon goes to that desktop as a bitmap,
	// also when the app's icon is an SVG; the SVG itself is never handed over.
	async t48_svg_icon_to_host() {
		const { ctx, p } = await page();
		const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#c84"/><circle cx="5" cy="5" r="3" fill="#fff"/></svg>';
		// the embedded page runs sandboxed (opaque origin), as under /p/<capability>/
		await ctx.route('**/*', async (r) => {
			const u = new URL(r.request().url());
			const cors = { 'access-control-allow-origin': '*' };
			if (u.pathname === '/__host.html')
				return r.fulfill({ contentType: 'text/html', body: `<!doctype html><body style="margin:0"><iframe sandbox="allow-scripts" style="width:900px;height:600px;border:0" src="/?embed=finder&scheme=light&lang=en"></iframe><script>window.__msgs=[];addEventListener('message',(e)=>__msgs.push(e.data))</script>` });
			if (u.pathname === '/api/webapps')
				return r.fulfill({ headers: cors, json: [{ id: 'demo', name: 'Demo', width: 400, height: 300, min_width: 200, min_height: 150, resizable: true, titlebar: 'standard', permissions: [], backend: false }] });
			if (u.pathname === '/api/webapps/demo/icon') return r.fulfill({ headers: cors, contentType: 'image/svg+xml', body: svg });
			if (u.pathname === '/api/apps') return r.fulfill({ headers: cors, json: [] });
			const res = await r.fetch();
			return r.fulfill({ response: res, headers: { ...res.headers(), ...cors } });
		});
		await p.goto(`${BASE}/__host.html`);
		await sleep(3000);
		const f = p.frames().find((x) => x.url().includes('embed=finder'));
		await f.getByText('Applications', { exact: true }).first().click();
		await sleep(1500);
		await f.locator('.tile', { hasText: 'Demo' }).first().dblclick();
		await sleep(2000);
		const msgs = await p.evaluate(() => window.__msgs.filter((m) => m?.zerodesk === 'open' || m?.zerodesk === 'icon'));
		expect(msgs.some((m) => m.zerodesk === 'open' && m.window === 'web:demo'), 'the window is handed to the desktop around');
		const icon = msgs.find((m) => m.zerodesk === 'icon')?.icon ?? '';
		expect(/^data:image\/png;base64,[A-Za-z0-9+/=]+$/.test(icon), `its icon arrives as a PNG (${icon.slice(0, 30) || 'none'})`);
		expect(!msgs.some((m) => typeof m.icon === 'string' && m.icon.includes('svg')), 'no SVG is handed over');
		if (icon) {
			// drawn, not blank: the middle is the white circle, a corner the orange square
			const px = await p.evaluate(async (src) => {
				const img = new Image();
				img.src = src;
				await img.decode();
				const c = document.createElement('canvas');
				c.width = img.width;
				c.height = img.height;
				const x = c.getContext('2d');
				x.drawImage(img, 0, 0);
				return { size: img.width, mid: [...x.getImageData(img.width / 2, img.height / 2, 1, 1).data], corner: [...x.getImageData(4, 4, 1, 1).data] };
			}, icon);
			expect(px.size === 256 && px.mid[0] > 240 && px.corner[0] > 180 && px.corner[2] < 100, `the PNG shows the icon (${JSON.stringify(px)})`);
		}
		await ctx.close();
	},

	// Settings › Terminal: a download that ends after another scheme was chosen leaves that
	// choice; removing changes the scheme only once the device has removed it.
	async t49_presets() {
		const { ctx, p } = await page();
		const theme = (id, name, installed) => ({ id, name, installed, size: 4000, preview: { dark: ['#282a36', '#f8f8f2', '#f55', '#5f5', '#ff5', '#bd93f9', '#f5f', '#5ff'] } });
		await ctx.route('**/api/presets', (r) => r.fulfill({ json: { themes: [theme('dracula', 'Dracula', false), theme('nordic', 'Nordic', true)], fonts: [], shell: [] } }));
		await ctx.route('**/api/presets/dracula', async (r) => {
			await sleep(1500);
			return r.fulfill({ json: { ok: true } });
		});
		await ctx.route('**/api/presets/nordic', (r) => (r.request().method() === 'DELETE' ? r.fulfill({ status: 500, json: { error: 'remove: permission denied' } }) : r.fulfill({ json: {} })));
		await ctx.route('**/api/presets/*/*.json', (r) => r.fulfill({ json: { background: '#2e3440', foreground: '#d8dee9' } }));
		await ctx.route('**/api/shell', (r) => r.fulfill({ json: { state: { shell: 'bash', prompt: '', tools: [] }, zsh: false, zsh_installable: false, login_shell: 'ash' } }));
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="Settings"]').first().click();
		await sleep(1000);
		const win = p.locator('section.window.active');
		await win.getByText('Terminal', { exact: true }).first().click();
		await sleep(1500);
		const term_theme = () => p.evaluate(() => JSON.parse(localStorage.getItem('zerodesk:preferences') || '{}').term_theme);

		await win.locator('button.theme', { hasText: 'Dracula' }).click();
		await sleep(300);
		await win.getByRole('button', { name: 'Download and Use' }).click();
		await sleep(300);
		await win.locator('button.theme', { hasText: 'ZeroDesk' }).click(); // changed my mind
		await sleep(2200);
		expect((await term_theme()) !== 'dracula', `the download did not override the scheme chosen after it (${await term_theme()})`);

		await win.locator('button.theme', { hasText: 'Nordic' }).click();
		await sleep(300);
		expect((await term_theme()) === 'nordic', `a downloaded scheme is used when picked (${await term_theme()})`);
		await win.getByRole('button', { name: 'Remove' }).click();
		await sleep(800);
		expect((await term_theme()) === 'nordic', `a removal that failed leaves the scheme in use (${await term_theme()})`);

		const shell = win.locator('.row', { hasText: 'Shell' }).first();
		await shell.scrollIntoViewIfNeeded();
		const label = await shell.innerText();
		expect(label.includes('ash') && !label.includes('bash'), `the shell shown is the login shell (${label.replace(/\s+/g, ' ')})`);
		await shot(p, 'settings-shell-ash');
		await ctx.close();
	},
};

const SHOTS = process.env.ZD_E2E_SHOTS;
async function shot(p, name) {
	if (!SHOTS) return;
	await p.screenshot({ path: `${SHOTS}/${name}.png` });
}

let ran = 0;
for (const [name, fn] of Object.entries(tests)) {
	if (only && !name.startsWith(only)) continue;
	ran++;
	console.log(`== ${name}`);
	try {
		await fn();
	} catch (e) {
		expect(false, `${name}: ${e.message.split('\n')[0]}`);
	}
}
await b.close();
name_server.close();
rmSync(cert_dir, { recursive: true, force: true });
if (!ran) {
	console.log(`FAIL no test name starts with "${only}"`);
	process.exit(1);
}
console.log(fails ? `${fails} failed` : `all passed (${ran} tests)`);
process.exit(fails ? 1 : 0);
