// Record one of the Linux animations for the README and the docs site.
//
//   node record.mjs <scene> [out.webp]
//
// Environment (see README.md in this folder):
//   ZD_URL       base URL of the device's ZeroDesk, e.g. http://127.0.0.1:18686
//   ZD_SIGNIN    a one-time sign-in link from `zerodesk -signin-link` on it
//   ZD_STATE     optional file for the browser's cookies, so later scenes
//                need no new link (mode 0600; delete it afterwards)
//   ZD2_NAME     (linux-devices) the second device's name as ZeroDesk shows it
//   ZD_HOME      the account's home folder (default /home/alex)
//   ZD_TZ        the browser's time zone (default Europe/London)
//   ZD_KEEP_FRAMES=1  keep the frames next to the output for re-encoding
//
// Scenes: linux-add linux-hero linux-finder linux-terminal linux-apps
//         linux-appstore linux-desktop linux-settings linux-devices
import { openBrowser, signIn, Pointer, Recorder, type, sleep } from './lib.mjs';
import { scenes } from './scenes.mjs';

const [name, outArg] = process.argv.slice(2);
const scene = scenes[name];
if (!scene) {
	console.error(`usage: node record.mjs <scene> [out.webp]\nscenes: ${Object.keys(scenes).join(' ')}`);
	process.exit(2);
}
const out = outArg || new URL(`../../docs/media/${name}.webp`, import.meta.url).pathname;

const { browser, page, context } = await openBrowser({ scheme: scene.scheme || 'light', view: scene.view });
try {
	if (scene.prepare) await scene.prepare({ page, context });
	else await signIn(page, process.env.ZD_URL, process.env.ZD_SIGNIN);
	const ptr = new Pointer(page, ...(scene.view ? [scene.view.width * 0.55, scene.view.height * 0.6] : []));
	await ptr.place(ptr.x, ptr.y);
	if (scene.setup) await scene.setup({ page, ptr });
	const rec = new Recorder(page);
	await rec.start(ptr);
	await scene.run({ page, ptr, type, sleep, rec });
	await rec.stop();
	rec.encode(out, { quality: scene.quality ?? 88, tail: scene.tail ?? 1500 });
} finally {
	await browser.close();
}
