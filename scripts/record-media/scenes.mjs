// What each animation shows. Every scene gets the page, the pointer (ptr),
// type() and sleep(); setup() runs before the recording starts.
import { sleep } from './lib.mjs';

/** Smooth wheel scrolling over the pointer's position. */
async function scroll(page, dy, ms = 700) {
	const steps = Math.max(8, Math.round(ms / 25));
	for (let i = 0; i < steps; i++) {
		await page.mouse.wheel(0, dy / steps);
		await sleep(ms / steps);
	}
}

const dock = (app) => `[data-dock-app="${app}"]`;
const home = process.env.ZD_HOME || '/home/alex';
const row = (path) => `.window .row[data-path="${home}/${path}"]`;

/** Wait for the Terminal and type commands, waiting after each. */
async function terminal(page, ptr, commands, type) {
	const term = page.locator('.window .xterm').last();
	await term.waitFor({ state: 'visible', timeout: 20000 });
	await sleep(900);
	for (const [cmd, wait] of commands) {
		await type(page, cmd, { delay: 70 });
		await sleep(250);
		await page.keyboard.press('Enter');
		await sleep(wait);
	}
}

/** Once the Linux desktop window shows, move onto its screen, whose own
 *  pointer then takes over from the drawn one. */
async function ontoRemote(page, ptr, wait = 2200) {
	const canvas = page.locator('.window .host canvas');
	await canvas.waitFor({ state: 'visible', timeout: 20000 });
	await sleep(wait);
	const b = await canvas.boundingBox();
	await ptr.moveTo(b.x + b.width * 0.45, b.y + b.height * 0.4, 700);
}

export const scenes = {
	// zerodesk.cc/add: Linux / VPS, the command with Copy, the Options.
	// Nothing is installed; the claim key in the command is one this headless
	// browser just made up and never uses.
	'linux-add': {
		view: { width: 1200, height: 750 },
		async prepare({ page, context }) {
			await context.addInitScript(`try { localStorage.setItem('zd.guide.add', 'true') } catch {}`);
			await page.goto('https://zerodesk.cc/add', { waitUntil: 'networkidle' });
			await page.waitForTimeout(1200);
		},
		async setup({ ptr }) {
			await ptr.place(760, 640);
		},
		async run({ page, ptr }) {
			await sleep(900);
			await ptr.click(page.getByRole('button', { name: /Linux \/ VPS/ }), { fx: 0.4, fy: 0.45, after: 1400 });
			await ptr.to(page.getByRole('button', { name: 'Copy', exact: true }).first(), { ms: 700 });
			await sleep(400);
			await ptr.click(page.getByRole('button', { name: 'Copy', exact: true }).first(), { after: 1500 });
			await ptr.moveTo(ptr.x - 320, ptr.y + 160, 500);
			await scroll(page, 330, 800);
			await sleep(500);
			await ptr.click(page.locator('summary', { hasText: 'Options' }), { fx: 0.2, after: 900 });
			await scroll(page, 260, 700);
			await sleep(800);
			const ts = page.locator('#opt-ts');
			await ptr.to(ts, { fx: 0.3, ms: 600 });
			await sleep(700);
		},
	},

	// The Linux home folder in Finder, a command in Terminal, then Apps.
	'linux-hero': {
		async run({ page, ptr, type }) {
			await sleep(700);
			await ptr.click(dock('finder'), { after: 1300 });
			await ptr.click(row('Documents'), { fx: 0.12, double: true, after: 1400 });
			await ptr.click(dock('terminal'), { after: 1200 });
			await terminal(page, ptr, [['uname -sm && grep PRETTY /etc/os-release', 1600]], type);
			await ptr.click(dock('launchpad'), { after: 2600 });
		},
	},

	// Finder on the home folder: open a folder, preview two files.
	'linux-finder': {
		async run({ page, ptr }) {
			await sleep(600);
			await ptr.click(dock('finder'), { after: 1200 });
			await ptr.click(row('Documents'), { fx: 0.12, double: true, after: 1200 });
			await ptr.click(row('Documents/notes.md'), { fx: 0.12, double: true, after: 2800 });
			await page.keyboard.press('Escape');
			await sleep(700);
			await ptr.click(row('Documents/temperatures.csv'), { fx: 0.12, double: true, after: 2800 });
			await page.keyboard.press('Escape');
			await sleep(500);
		},
	},

	// Terminal: a few ordinary commands.
	'linux-terminal': {
		async run({ page, ptr, type }) {
			await sleep(600);
			await ptr.click(dock('terminal'), { after: 1200 });
			await ptr.moveTo(ptr.x + 260, ptr.y - 330, 600);
			await terminal(page, ptr, [
				['grep PRETTY /etc/os-release', 1100],
				['ls', 900],
				['df -h /', 1200],
				['cd Projects/weather-station && git log --oneline', 1800],
			], type);
		},
	},

	// Apps: the computer's installed desktop apps; Text Editor opens in its
	// graphical session, which the Linux desktop window shows.
	'linux-apps': {
		async run({ page, ptr, type }) {
			await sleep(600);
			await ptr.click(dock('launchpad'), { after: 1600 });
			await ptr.to(page.locator('.tile', { hasText: 'Calculator' }), { ms: 700 });
			await sleep(300);
			await ptr.click(page.locator('.tile', { hasText: 'Text Editor' }), { after: 400 });
			await ontoRemote(page, ptr);
			await sleep(2600);
		},
	},

	// App Store with Flathub: Discover, search, an app page, Get, Open.
	'linux-appstore': {
		async run({ page, ptr, type, rec }) {
			await sleep(600);
			await ptr.click(dock('appstore'), { after: 2200 });
			await ptr.moveTo(ptr.x + 120, ptr.y - 300, 600);
			await scroll(page, 380, 900);
			await sleep(700);
			await scroll(page, -380, 600);
			await ptr.click(page.locator('.window input[placeholder="Search"]').first(), { after: 300 });
			await type(page, 'Clocks');
			await sleep(1600);
			await ptr.click(page.locator('.window').getByText('Clocks', { exact: true }).first(), { after: 1500 });
			const get = page.locator('.window button.get').first();
			await ptr.click(get, { after: 3500 });
			// the download itself is left out of the animation
			rec.pause();
			const open = page.locator('.window button.get', { hasText: 'Open' }).first();
			await open.waitFor({ state: 'visible', timeout: 600000 });
			await sleep(200);
			rec.resume();
			await sleep(1200);
			await ptr.click(open, { after: 400 });
			await ontoRemote(page, ptr, 1200);
			await sleep(3000);
		},
	},

	// The Linux desktop window: labwc over wayvnc with Text Editor running
	// (left open by linux-apps): its text made larger, then typing into it.
	'linux-desktop': {
		tail: 2000,
		async run({ page, ptr, type }) {
			await sleep(600);
			await ptr.click(dock('desktop'), { after: 300 });
			const canvas = page.locator('.window .host canvas');
			await canvas.waitFor({ state: 'visible', timeout: 20000 });
			await sleep(1500);
			const b = await canvas.boundingBox();
			// into the Text Editor's page, larger text (Ctrl +), then type
			await ptr.clickAt(b.x + b.width * 0.3, b.y + b.height * 0.35, { ms: 700, after: 500 });
			for (let i = 0; i < 3; i++) {
				await page.keyboard.press('Control+Equal');
				await sleep(350);
			}
			await sleep(400);
			await type(page, 'Weekend plan\n\n- Back up the photo library\n- Try the new Flathub apps\n- Renew the domain', { delay: 80 });
			await sleep(1200);
		},
	},

	// Settings: Network (the pane it opens on), General with the secure
	// address, then About This Device.
	'linux-settings': {
		tail: 2500,
		async run({ page, ptr }) {
			await sleep(600);
			await ptr.click(dock('settings'), { after: 1800 });
			await ptr.click(page.locator('.window').getByText('General', { exact: true }).first(), { after: 1300 });
			await ptr.moveTo(ptr.x + 420, ptr.y + 60, 600);
			await scroll(page, 330, 900);
			await sleep(1800);
			await ptr.click(dock('about'), { after: 1500 });
		},
	},

	// Two Linux devices on one desktop: a Finder of this one, a Terminal of
	// the other, and the Devices menu. Connect the second device beforehand
	// (Settings › Devices, its address and access token) so no token is shown.
	'linux-devices': {
		tail: 2000,
		async run({ page, ptr, type }) {
			const other = process.env.ZD2_NAME || 'cloud-vps';
			const devices = page.locator('.menu-button', { hasText: 'Devices' }).first();
			await sleep(600);
			await ptr.click(dock('finder'), { after: 1300 });
			await ptr.click(devices, { after: 700 });
			await ptr.to(page.getByRole('menuitem', { name: other }).first(), { ms: 500 });
			await sleep(700);
			const term = page.locator('.submenu').getByRole('menuitem', { name: /^Terminal/ }).first();
			await ptr.click(term, { after: 2200 });
			// into the other device's Terminal (its window is a frame of that device)
			const win = page.locator('.window').last();
			const b = await win.boundingBox();
			await ptr.clickAt(b.x + b.width * 0.5, b.y + b.height * 0.55, { ms: 500, after: 500 });
			await type(page, 'hostname; grep PRETTY /etc/os-release', { delay: 70 });
			await page.keyboard.press('Enter');
			await sleep(1500);
			await ptr.click(devices, { after: 600 });
			await ptr.to(page.getByRole('menuitem', { name: other }).first(), { ms: 500 });
			await sleep(1800);
			await page.keyboard.press('Escape');
			await ptr.moveTo(ptr.x + 300, ptr.y + 380, 600);
		},
	},
};
