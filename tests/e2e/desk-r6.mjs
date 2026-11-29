// Desktop, App Store and Settings › Terminal checks (Astra round 6): the
// replies they depend on are mocked in the page, so they run against any
// agent started in CardputerZero mode, e.g.
//   (cd agent && go run . -addr 127.0.0.1:18791 -also '' -lan-name '' -no-auth -platform cp0)
//   node tests/e2e/desk-r6.mjs 18791 [test name prefix]
import { chromium } from 'playwright-core';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const port = process.argv[2] || 18700;
const only = process.argv[3] || '';
const BASE = `http://127.0.0.1:${port}`;

let fails = 0;
let checks = 0;
const expect = (cond, msg) => {
	checks++;
	console.log((cond ? 'PASS ' : 'FAIL ') + msg);
	if (!cond) fails++;
};

const b = await chromium.launch({ channel: 'chrome', headless: true });

// the first-sign-in tour is marked as seen: it would cover the desktop
async function page(prefs = {}, extra = {}) {
	const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
	await ctx.addInitScript(
		([p, x]) => {
			localStorage.setItem('zerodesk:preferences', JSON.stringify({ lang: 'en', seen_terminal_settings: true, open_cardputer: false, ...p }));
			localStorage.setItem('zerodesk:tour:v1', 'true');
			for (const [k, v] of Object.entries(x)) localStorage.setItem(k, JSON.stringify(v));
		},
		[prefs, extra],
	);
	return { ctx, p: await ctx.newPage() };
}

// ZeroDesk's own web UI page, as an agent serves it for a route it does not have (the
// page fallback an agent from before web apps answers GET /api/webapps with)
async function zerodesk_page() {
	const res = await fetch(`${BASE}/no-such-page`);
	const body = await res.text();
	if (!body.includes('<div id="root"></div>')) throw new Error('the agent did not serve its web UI page');
	return body;
}

async function close_windows(p) {
	for (let i = 0; i < 6; i++) {
		const c = p.locator('section.window [aria-label="close"]').first();
		if (!(await c.count())) break;
		await c.click();
		await sleep(300);
	}
}

const tests = {
	// Finder: a web-app list that is cut off, JSON that is not a list, or an HTML page that is
	// not ZeroDesk's own (a bare "<", a gateway's sign-in page) could not be read: it is asked
	// for again, nothing opens, a banner says so; only the old agent's page fallback (its web
	// UI page) opens the virtual screen.
	async t16_finder_unreadable_list() {
		const html = (body) => ({ status: 200, contentType: 'text/html; charset=utf-8', body });
		for (const [what, reply] of [
			['a cut-off JSON body', { status: 200, contentType: 'application/json', body: '[{"id":"foo","name":"Fo' }],
			['an object instead of a list', { status: 200, contentType: 'application/json', body: '{}' }],
			['a list of something else', { status: 200, contentType: 'application/json', body: '[1,2]' }],
			['a bare <', html('<')],
			[
				'a gateway sign-in page',
				html('<!DOCTYPE html><html><head><title>Network Login</title></head><body><form method="post" action="/login"><input name="user"><input type="password" name="pass"><button>Sign in</button></form></body></html>'),
			],
			['another page titled ZeroDesk', html('<!doctype html><title>ZeroDesk</title>')],
			['the web UI page cut off', html((await zerodesk_page()).slice(0, 400))],
		]) {
			const { ctx, p } = await page({}, { 'zerodesk:dock-pins': { apps: [{ id: 'foo', name: 'Foo' }] } });
			await ctx.route('**/api/apps', (r) => r.fulfill({ json: [{ id: 'foo', name: 'Foo', terminal: false, hasIcon: false }] }));
			let mode = 'bad';
			let hits = 0;
			await ctx.route('**/api/webapps', (r) => {
				hits++;
				return mode === 'bad' ? r.fulfill(reply) : r.fulfill({ json: [] });
			});
			await p.goto(BASE, { waitUntil: 'networkidle' });
			await close_windows(p);
			const windows = () => p.locator('section.window').count();
			const before = await windows();
			hits = 0;
			await p.locator('button[aria-label="Foo"]').first().click();
			await sleep(1500);
			expect((await windows()) === before, `${what}: no window opens (${before} → ${await windows()})`);
			expect((await p.locator('section.window', { hasText: 'Foo' }).count()) === 0, `${what}: no virtual screen of Foo`);
			expect(hits >= 2, `${what}: the list was asked for again before giving up (${hits} requests)`);
			expect((await p.getByText('Couldn’t open the app').count()) > 0, `${what}: a banner says the app could not open`);
			mode = 'ok';
			await p.locator('button[aria-label="Foo"]').first().click();
			await sleep(1500);
			expect((await windows()) === before + 1, `${what}: opening again once the list reads opens the app (${await windows()})`);
			await ctx.close();
		}

		// the old agent's answer: its web UI page, served for a route it does not have
		const old_page = await zerodesk_page();
		const o = await page({}, { 'zerodesk:dock-pins': { apps: [{ id: 'foo', name: 'Foo' }] } });
		await o.ctx.route('**/api/apps', (r) => r.fulfill({ json: [{ id: 'foo', name: 'Foo', terminal: false, hasIcon: false }] }));
		await o.ctx.route('**/api/webapps', (r) => r.fulfill(html(old_page)));
		await o.p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(o.p);
		const n0 = await o.p.locator('section.window').count();
		await o.p.locator('button[aria-label="Foo"]').first().click();
		await sleep(1500);
		expect((await o.p.locator('section.window').count()) === n0 + 1, 'an agent without web apps: the virtual screen opens');
		await o.ctx.close();
	},

	// Flathub: the window reads only the pages the device serves. A device that answered a
	// later page with an earlier one (as one that clamps the page number) ends the list:
	// nothing is added and Load More goes away.
	async t46_flathub_served_page() {
		const { ctx, p } = await page();
		await ctx.route('**/api/session', async (r) => {
			const res = await r.fetch();
			const j = await res.json();
			if (j.capabilities) j.capabilities.store_kind = 'flathub';
			return r.fulfill({ response: res, json: j });
		});
		await ctx.route('**/api/flathub/status*', (r) =>
			r.fulfill({ json: { flatpak: true, remote: true, arch: 'aarch64', graphical_session: true, package_manager: 'apt', apps: [] } }),
		);
		const fhapp = (n) => ({ id: `org.test.App${n}`, package: '', title: `Game ${n}`, summary: 'A game', description: '', categories: ['Game'], author: 't', version: '1', published_at: '', updated_at: '', license: '', source_repo: '', icon: '', size: 0 });
		const asked = [];
		await ctx.route('**/api/flathub/list*', (r) => {
			const u = new URL(r.request().url());
			const want = Number(u.searchParams.get('page') || 1);
			if (u.searchParams.get('c') !== 'cat:game') return r.fulfill({ json: { apps: [], page: 1, pages: 1, total: 0 } });
			asked.push(want);
			// three pages claimed; asked for the second, it serves the first again
			return r.fulfill({ json: { apps: [1, 2, 3].map(fhapp), page: 1, pages: 3, total: 9 } });
		});
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="App Store"]').first().click();
		await sleep(2000);
		const win = p.locator('section.window.active');
		await win.getByText('Categories', { exact: true }).first().click();
		await sleep(500);
		await win.locator('button.cat', { hasText: 'Games' }).first().click();
		await sleep(1000);
		const more = win.getByRole('button', { name: 'Load More' });
		expect((await more.count()) === 1, 'Load More shows while the device says there are more pages');
		await more.click();
		await sleep(1000);
		const games = await win.getByText(/^Game \d$/).count();
		expect(games === 3, `a page the device did not serve as asked adds nothing (${games} apps)`);
		expect((await more.count()) === 0, 'and Load More goes away');
		expect(asked.join(',') === '1,2', `no page past it is asked for (${asked})`);
		await ctx.close();
	},

	// Settings › Terminal: removing the scheme in use while another one is picked and
	// downloading does not cancel that one; it is used once its download ends.
	async t11_remove_keeps_later_download() {
		const { ctx, p } = await page({ term_theme: 'nordic' });
		const theme = (id, name, installed) => ({ id, name, installed, size: 4000, preview: { dark: ['#282a36', '#f8f8f2', '#f55', '#5f5', '#ff5', '#bd93f9', '#f5f', '#5ff'] } });
		await ctx.route('**/api/presets', (r) => r.fulfill({ json: { themes: [theme('dracula', 'Dracula', false), theme('nordic', 'Nordic', true)], fonts: [], shell: [] } }));
		const log = [];
		// the removal of Nordic answers first, the download of Dracula after it
		await ctx.route('**/api/presets/nordic', async (r) => {
			if (r.request().method() !== 'DELETE') return r.fulfill({ json: {} });
			log.push('delete nordic');
			await sleep(800);
			log.push('deleted nordic');
			return r.fulfill({ json: { ok: true } });
		});
		await ctx.route('**/api/presets/dracula', async (r) => {
			log.push('get dracula');
			await sleep(1800);
			log.push('got dracula');
			return r.fulfill({ json: { ok: true } });
		});
		await ctx.route('**/api/presets/*/*.json', (r) => r.fulfill({ json: { background: '#2e3440', foreground: '#d8dee9' } }));
		await ctx.route('**/api/shell', (r) => r.fulfill({ json: { state: { shell: 'bash', prompt: '', tools: [] }, zsh: false, zsh_installable: false, login_shell: 'bash' } }));
		await p.goto(BASE, { waitUntil: 'networkidle' });
		await close_windows(p);
		await p.locator('[aria-label="Settings"]').first().click();
		await sleep(1000);
		const win = p.locator('section.window.active');
		await win.getByText('Terminal', { exact: true }).first().click();
		await sleep(1500);
		const term_theme = () => p.evaluate(() => JSON.parse(localStorage.getItem('zerodesk:preferences') || '{}').term_theme);
		expect((await term_theme()) === 'nordic', `Nordic is in use (${await term_theme()})`);

		await win.getByRole('button', { name: 'Remove' }).click();
		await sleep(100);
		await win.locator('button.theme', { hasText: 'Dracula' }).click();
		await sleep(100);
		await win.getByRole('button', { name: 'Download and Use' }).click();
		await sleep(3000);
		expect(log.join(',') === 'delete nordic,get dracula,deleted nordic,got dracula', `the removal ended while Dracula downloaded (${log})`);
		expect((await term_theme()) === 'dracula', `the scheme picked after the removal is used once downloaded (${await term_theme()})`);
		expect((await win.getByRole('button', { name: 'Download and Use' }).count()) === 0, 'Dracula is no longer waiting to be downloaded');
		await ctx.close();
	},
};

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
if (ran === 0 || checks === 0) {
	console.log(`no test ran (prefix "${only}")`);
	process.exit(1);
}
console.log(fails ? `${fails} failed` : `all ${checks} checks passed`);
process.exit(fails ? 1 : 0);
