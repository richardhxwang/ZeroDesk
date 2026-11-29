import type { ScreenStream } from '🍎/lib/screen.ts';

// How ScreenView turns the computer's wheel, taps and swipes into the keys
// the Zero's apps understand. The stream is read through a getter each time,
// as it is created only once the view has mounted.

type GetStream = () => ScreenStream | undefined;

// The launcher and the official apps only take keys (they ignore touch even
// with a pointer device), so taps and swipes are turned into keys. On the
// launcher, whose layout is fixed, a tap opens the icon under it, like a
// phone's home screen; elsewhere a tap confirms and a swipe moves.
export const KEY = { up: 103, down: 108, left: 105, right: 106, enter: 28, esc: 1, tab: 15 } as const;
// 'tap' is a plain Enter: any screen other than the launcher's home
export type Zone = 'prev' | 'next' | 'left' | 'center' | 'right' | 'wake' | 'tap' | 'none';
// the launcher's carousel, in its 320x170 screen pixels
export const ICONS: Record<'left' | 'center' | 'right', [number, number, number, number]> = {
	left: [20, 48, 102, 158],
	center: [108, 28, 212, 158],
	right: [218, 48, 300, 158],
};

/** What a tap at the event's position would do. */
export function zone_of(e: PointerEvent | MouseEvent, canvas: HTMLCanvasElement, layout: 'launcher' | null, stream: ScreenStream | undefined): Zone {
	const r = canvas.getBoundingClientRect();
	const x = ((e.clientX - r.left) / r.width) * 320;
	const y = ((e.clientY - r.top) / r.height) * 170;
	if (layout !== 'launcher') return 'tap';
	// off or locked ("Press TAB to unlock"): any tap wakes and unlocks it
	const f = stream?.frame_stats();
	if (!f || !f.lit || f.locked) return 'wake';
	// CLI, Python, Settings and the games are drawn by the launcher itself,
	// so only the frame tells its home screen apart from them
	if (!f.home) return 'tap';
	if (y < 26) return 'none'; // status bar
	for (const [z, [x0, y0, x1, y1]] of Object.entries(ICONS)) if (x >= x0 && x < x1 && y >= y0 && y < y1) return z as Zone;
	if (y >= 48 && y < 140) return x < 20 ? 'prev' : x >= 300 ? 'next' : 'none';
	return 'none';
}

/** The keys a tap in a zone presses ('wake' unlocks instead; 'none' does nothing). */
export function zone_keys(z: Zone): number[] {
	if (z === 'center' || z === 'tap') return [KEY.enter];
	if (z === 'left') return [KEY.left, KEY.enter];
	if (z === 'right') return [KEY.right, KEY.enter];
	if (z === 'prev') return [KEY.left];
	if (z === 'next') return [KEY.right];
	return [];
}

/** The arrow a swipe of (dx, dy) presses, or null for a tap. */
export function swipe_key(dx: number, dy: number, width: number): number | null {
	const swipe = Math.max(16, width * 0.08);
	if (Math.abs(dx) < swipe && Math.abs(dy) < swipe) return null;
	// content follows the finger: swiping left brings in the next item
	if (Math.abs(dx) > Math.abs(dy)) return dx < 0 ? KEY.right : KEY.left;
	return dy < 0 ? KEY.down : KEY.up;
}

// Apps are driven by the keyboard, so scrolling becomes arrow keys:
// a mouse wheel moves one item per notch; a trackpad accumulates pixels
// (one item per ~36 px) in both directions; a gesture that pauses starts
// fresh, like a native list that follows the fingers.
export function wheel_to_keys(stream: GetStream): (e: WheelEvent) => void {
	let acc = { x: 0, y: 0 };
	let last_wheel = 0;
	return (e) => {
		if (e.ctrlKey) return; // pinch: let the browser zoom
		e.preventDefault();
		const now = performance.now();
		if (now - last_wheel > 220) acc = { x: 0, y: 0 };
		last_wheel = now;
		// a notched wheel reports lines, or ±100-ish pixels without fine steps
		const notched = e.deltaMode === 1 || (Math.abs(e.deltaY) >= 50 && Number.isInteger(e.deltaY) && e.deltaX === 0);
		const k = e.deltaMode === 1 ? 36 : 1;
		acc.x += e.deltaX * k;
		acc.y += e.deltaY * k;
		const step = notched ? Math.max(1, Math.abs(e.deltaY * k)) : 36;
		while (Math.abs(acc.y) >= step) {
			stream()?.tap(acc.y > 0 ? 108 : 103); // down : up
			acc.y -= Math.sign(acc.y) * step;
		}
		while (Math.abs(acc.x) >= 36) {
			stream()?.tap(acc.x > 0 ? 106 : 105); // right : left
			acc.x -= Math.sign(acc.x) * 36;
		}
	};
}

// A tap on the dark or locked screen wakes it and answers the lock screen,
// which can ask for more than one key in a row ("Press TAB", then "Press
// ENTER"). The screen can take seconds to light, so Shift is pressed again
// while it stays dark. Each prompt is read until two readings agree, its key is pressed
// once, and the next prompt is read after the screen has redrawn. Once the
// prompt is gone nothing more is pressed, so no key lands on the home
// screen and opens the app in the middle.
export function unlocker(stream: GetStream, press: (code: number) => void): () => void {
	let unlocking = false;
	return function unlock() {
		if (unlocking) return;
		const f = stream()?.frame_stats();
		if (!f) return;
		if (f.lit && !f.locked) return;
		unlocking = true;
		if (!f.lit) stream()?.tap(42); // Shift only lights the screen
		let last = 0;
		let tries = 0;
		let pressed = 0;
		const check = () => {
			const g = stream()?.frame_stats();
			if (g?.lit && !g.locked && pressed > 0) return void (unlocking = false);
			if (g?.locked && g.unlock_key === last) {
				press(g.unlock_key);
				last = 0;
				if (++pressed < 3) return void setTimeout(check, 900);
				return void setTimeout(() => (unlocking = false), 900);
			}
			last = g?.locked ? g.unlock_key : 0;
			// from deep sleep the screen can take seconds to light: ask again
			if (g && !g.lit && tries % 8 === 7) stream()?.tap(42);
			if (++tries < 32) setTimeout(check, 250);
			else unlocking = false;
		};
		setTimeout(check, f.lit ? 0 : 400);
	};
}
