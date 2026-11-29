// Shared helpers for the README / docs animations: a headless Chrome at
// 1440×900 (scaled down to 960×600 when encoded), a drawn macOS-style
// pointer that follows the mouse, eased mouse moves, a CDP screencast that
// keeps every repaint with its time, and the encoder that turns the frames
// into an animated WebP at 10 frames a second.
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync, rmSync, readFileSync, statSync, existsSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { join } from 'node:path';

export const VIEW = { width: 1440, height: 900 };
export const OUT = { width: 960, height: 600 };

// The pointer drawn into the page (headless Chrome draws none).
// A window of another device is an iframe: there the pointer's position is
// passed up to the top page, which draws the one pointer.
const CURSOR_SCRIPT = `(() => {
	const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="30" viewBox="0 0 22 30">' +
		'<path d="M2 2 L2 24 L7.6 18.8 L11.4 27.4 L15 25.8 L11.3 17.4 L18.6 17.2 Z" fill="#000" stroke="#fff" stroke-width="1.6" stroke-linejoin="round"/></svg>';
	const top = window.top === window;
	let c;
	const place = (x, y, hide) => {
		if (!c) return;
		c.style.transform = 'translate(' + (x - 2) + 'px,' + (y - 2) + 'px)';
		c.style.opacity = hide ? '0' : '1';
	};
	const report = top ? place : (x, y, hide) => {
		try { window.parent.postMessage({ __recCursor: [x, y, hide] }, '*'); } catch {}
	};
	const move = (e) => {
		// over a remote screen (the Linux desktop's canvas) that screen draws its own pointer
		report(e.clientX, e.clientY, !!(e.target && e.target.tagName === 'CANVAS'));
	};
	window.addEventListener('pointermove', move, true);
	window.addEventListener('mousemove', move, true);
	window.addEventListener('dragover', move, true);
	window.addEventListener('message', (e) => {
		const d = e.data && e.data.__recCursor;
		if (!d) return;
		const f = [...document.querySelectorAll('iframe')].find((f) => f.contentWindow === e.source);
		if (!f) return;
		const r = f.getBoundingClientRect();
		report(r.left + d[0], r.top + d[1], d[2]);
	});
	if (!top) return;
	const add = () => {
		if (document.getElementById('__rec_cursor')) return;
		c = document.createElement('div');
		c.id = '__rec_cursor';
		c.innerHTML = svg;
		c.style.cssText = 'position:fixed;left:0;top:0;width:22px;height:30px;z-index:2147483647;pointer-events:none;' +
			'transform:translate(-100px,-100px);filter:drop-shadow(0 1px 1.5px rgba(0,0,0,.35));';
		document.documentElement.appendChild(c);
	};
	if (document.documentElement) add();
	document.addEventListener('DOMContentLoaded', add);
})();`;

/** Open a headless Chrome page with the pointer, light (or given) appearance,
 *  English, the tour marked as seen. */
export async function openBrowser({ scheme = 'light', view = VIEW } = {}) {
	const browser = await chromium.launch({ channel: 'chrome', headless: true });
	const context = await browser.newContext({
		viewport: view,
		deviceScaleFactor: 1,
		colorScheme: scheme,
		locale: 'en-US',
		timezoneId: process.env.ZD_TZ || 'Europe/London',
	});
	await context.addInitScript(CURSOR_SCRIPT);
	await context.addInitScript(
		`try {
			localStorage.setItem('zerodesk:tour:v1', 'true');
			const k = 'zerodesk:preferences';
			const p = JSON.parse(localStorage.getItem(k) || '{}');
			if (!p.__rec) {
				Object.assign(p, { __rec: 1, appearance: '${scheme}', theme: { scheme: '${scheme}' }, lang: 'en', reduced_motion: false });
				localStorage.setItem(k, JSON.stringify(p));
			}
		} catch {}`,
	);
	const page = await context.newPage();
	return { browser, context, page };
}

/** Sign in: with the cookies saved in ZD_STATE when that file exists,
 *  otherwise with a one-time link (rewritten onto the tunnel's base URL),
 *  then keep the cookies in ZD_STATE (when set) for the next scene. */
export async function signIn(page, base, link, state = process.env.ZD_STATE) {
	const context = page.context();
	if (state && existsSync(state)) {
		await context.addCookies(JSON.parse(readFileSync(state, 'utf8')));
		await page.goto(base, { waitUntil: 'load' });
	} else {
		if (!link) throw new Error('set ZD_SIGNIN to a one-time sign-in link');
		const u = new URL(link);
		await page.goto(new URL(u.pathname + u.search + u.hash, base).toString(), { waitUntil: 'load' });
	}
	await page.waitForSelector('[data-dock-app="finder"]', { timeout: 30000 });
	// the wallpaper and icons are loaded before the recording starts
	await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => {});
	if (state) writeFileSync(state, JSON.stringify(await context.cookies()), { mode: 0o600 });
	await page.waitForTimeout(2000);
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
export { sleep };

/** The pointer, moved with an ease-in-out curve. */
export class Pointer {
	constructor(page, x = VIEW.width * 0.55, y = VIEW.height * 0.6) {
		this.page = page;
		this.x = x;
		this.y = y;
	}
	async place(x, y) {
		this.x = x;
		this.y = y;
		await this.page.mouse.move(x, y);
	}
	async moveTo(x, y, ms) {
		const dist = Math.hypot(x - this.x, y - this.y);
		ms ??= Math.min(900, Math.max(260, dist * 1.1));
		const steps = Math.max(6, Math.round(ms / 16));
		const x0 = this.x, y0 = this.y;
		for (let i = 1; i <= steps; i++) {
			const t = i / steps;
			const e = t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
			await this.page.mouse.move(x0 + (x - x0) * e, y0 + (y - y0) * e);
			await sleep(ms / steps);
		}
		this.x = x;
		this.y = y;
	}
	async box(target) {
		const loc = typeof target === 'string' ? this.page.locator(target).first() : target;
		await loc.waitFor({ state: 'visible', timeout: 20000 });
		const b = await loc.boundingBox();
		if (!b) throw new Error('no box for ' + target);
		return b;
	}
	/** Move onto an element (at fx, fy of its box) and optionally click it. */
	async to(target, { fx = 0.5, fy = 0.5, ms } = {}) {
		let b = await this.box(target);
		await this.moveTo(b.x + b.width * fx, b.y + b.height * fy, ms);
		// the Dock magnifies under the pointer and moves its icons: follow the target
		for (let i = 0; i < 4; i++) {
			await sleep(160);
			b = await this.box(target);
			const x = b.x + b.width * fx, y = b.y + b.height * fy;
			if (Math.hypot(x - this.x, y - this.y) < 3) break;
			await this.moveTo(x, y, 180);
		}
		return b;
	}
	async click(target, opts = {}) {
		await this.to(target, opts);
		await sleep(opts.before ?? 120);
		await this.page.mouse.down();
		await sleep(70);
		await this.page.mouse.up();
		if (opts.double) {
			await sleep(90);
			await this.page.mouse.down({ clickCount: 2 });
			await sleep(60);
			await this.page.mouse.up({ clickCount: 2 });
		}
		await sleep(opts.after ?? 350);
	}
	async clickAt(x, y, opts = {}) {
		await this.moveTo(x, y, opts.ms);
		await sleep(120);
		await this.page.mouse.down();
		await sleep(70);
		await this.page.mouse.up();
		await sleep(opts.after ?? 350);
	}
}

/** Type like a person: a steady pace with small variations. */
export async function type(page, text, { delay = 75 } = {}) {
	for (const ch of text) {
		if (ch === '\n') await page.keyboard.press('Enter');
		// a capital with Shift held, as a keyboard sends it (a VNC server needs the Shift)
		else if (/[A-Z]/.test(ch)) await page.keyboard.press(`Shift+Key${ch}`);
		else await page.keyboard.type(ch);
		await sleep(delay * (0.7 + Math.random() * 0.6));
	}
}

/** Keep every repaint (with its time) from the moment start() is called. */
export class Recorder {
	constructor(page) {
		this.page = page;
		this.frames = [];
		this.gaps = [];
	}
	/** Leave a stretch out of the animation (a long wait, such as a download). */
	pause() {
		this.pausedAt = Date.now();
	}
	resume() {
		if (this.pausedAt) this.gaps.push([this.pausedAt, Date.now()]);
		this.pausedAt = undefined;
	}
	async start(ptr) {
		this.cdp = await this.page.context().newCDPSession(this.page);
		this.cdp.on('Page.screencastFrame', async (f) => {
			this.frames.push({ t: f.metadata.timestamp * 1000, data: f.data });
			try {
				await this.cdp.send('Page.screencastFrameAck', { sessionId: f.sessionId });
			} catch {
				/* stopped */
			}
		});
		await this.cdp.send('Page.startScreencast', { format: 'png', everyNthFrame: 1 });
		// a repaint so the first frame exists right away
		if (ptr) await this.page.mouse.move(ptr.x + 0.5, ptr.y);
		this.t0 = Date.now();
	}
	async stop() {
		await this.cdp.send('Page.stopScreencast');
		this.t1 = Date.now();
	}
	/** Write the frames as an animated WebP at 10 frames a second. */
	encode(out, { quality = 88, tail = 1500, work } = {}) {
		if (!this.frames.length) throw new Error('no frames recorded');
		work ??= out + '.frames';
		rmSync(work, { recursive: true, force: true });
		mkdirSync(work, { recursive: true });
		const frames = this.frames.sort((a, b) => a.t - b.t);
		const first = frames[0].t;
		const last = Math.max(frames[frames.length - 1].t, first) + tail;
		// one pick per 100 ms tick: the last frame painted by then
		const picks = [];
		let j = 0;
		for (let t = first; t <= last; t += 100) {
			const gap = this.gaps.find(([a, b]) => t >= a && t < b);
			if (gap) {
				t = gap[1] - 100;
				continue;
			}
			while (j + 1 < frames.length && frames[j + 1].t <= t) j++;
			picks.push(j);
		}
		// write the frames used, scaled to 960×600, and merge repeats
		const files = new Map();
		const hashes = new Map();
		const seq = [];
		for (const idx of picks) {
			if (!files.has(idx)) {
				const raw = join(work, `raw-${idx}.png`);
				const png = join(work, `f-${idx}.png`);
				writeFileSync(raw, Buffer.from(frames[idx].data, 'base64'));
				execFileSync('ffmpeg', ['-v', 'error', '-y', '-i', raw, '-vf',
					`scale=${OUT.width}:${OUT.height}:flags=lanczos`, png]);
				rmSync(raw);
				files.set(idx, png);
				hashes.set(idx, createHash('sha1').update(readFileSync(png)).digest('hex'));
			}
			const h = hashes.get(idx);
			const prev = seq[seq.length - 1];
			if (prev && prev.h === h) prev.d += 100;
			else seq.push({ file: files.get(idx), h, d: 100 });
		}
		writeFileSync(join(work, 'frames.json'), JSON.stringify(seq.map(({ file, d }) => ({ file, d }))));
		encodeFrames(work, out, { quality });
		if (!process.env.ZD_KEEP_FRAMES) rmSync(work, { recursive: true, force: true });
		const ms = seq.reduce((a, s) => a + s.d, 0);
		console.log(`${out}: ${seq.length} frames, ${(ms / 1000).toFixed(1)} s, ${Math.round(statSync(out).size / 1024)} KB`);
	}
}

/** Encode the frames a recording kept (frames.json in work) as an animated WebP. */
export function encodeFrames(work, out, { quality = 88 } = {}) {
	const seq = JSON.parse(readFileSync(join(work, 'frames.json'), 'utf8'));
	const args = ['-loop', '0', '-mixed', '-q', String(quality), '-m', '6', '-o', out];
	for (const s of seq) args.push('-d', String(s.d), s.file);
	execFileSync('img2webp', args, { stdio: ['ignore', 'ignore', 'inherit'] });
}
