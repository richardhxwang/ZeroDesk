// Desktop, App Store and Settings › Terminal checks (Astra round 5): the
// replies they depend on are mocked in the page, so they run against any
// agent started in CardputerZero mode, e.g.
//   (cd agent && go run . -addr 127.0.0.1:18791 -also '' -no-auth -platform cp0)
//   node tests/e2e/desk.mjs 18791 [test name prefix]
import { chromium } from 'playwright-core';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const port = process.argv[2] || 18700;
const only = process.argv[3] || '';
const BASE = `http://127.0.0.1:${port}`;

let fails = 0;
const expect = (cond, msg) => {
	console.log((cond ? 'PASS ' : 'FAIL ') + msg);
	if (!cond) fails++;
};

const b = await chromium.launch({ channel: 'chrome', headless: true });

async function page(prefs = {}, extra = {}) {
	const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
	await ctx.addInitScript(
		([p, x]) => {
			localStorage.setItem('zerodesk:preferences', JSON.stringify({ lang: 'en', seen_terminal_settings: true, open_cardputer: false, ...p }));
			for (const [k, v] of Object.entries(x)) localStorage.setItem(k, JSON.stringify(v));
		},
		[prefs, extra],
	);
	return { ctx, p: await ctx.newPage() };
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
			if (mode === 'old') return r.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>ZeroDesk</title>' });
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
		await o.ctx.route('**/api/webapps', (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>ZeroDesk</title>' }));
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

for (const [name, fn] of Object.entries(tests)) {
	if (only && !name.startsWith(only)) continue;
	console.log(`== ${name}`);
	try {
		await fn();
	} catch (e) {
		expect(false, `${name}: ${e.message.split('\n')[0]}`);
	}
}
await b.close();
console.log(fails ? `${fails} failed` : 'all passed');
process.exit(fails ? 1 : 0);
