import { svelte } from '@sveltejs/vite-plugin-svelte';
import UnpluginIcons from 'unplugin-icons/vite';
import { createHash } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { defineConfig, type ProxyOptions } from 'vite';

// Hash of the built-in icons: their URLs carry it (?v=) so browsers cache them for good.
const iconsDir = decodeURIComponent(new URL('./public/icons/', import.meta.url).pathname);
const iconHash = createHash('sha1');
for (const f of readdirSync(iconsDir).sort()) iconHash.update(f).update(readFileSync(iconsDir + f));
const ICON_V = iconHash.digest('hex').slice(0, 10);

// During `pnpm dev`, API and WebSocket calls go to the real device.
const DEVICE = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env.ZERODESK_DEVICE ?? 'http://cardputerzero.local:8686';

// The device refuses a POST whose Origin is not its own (agent/hosts.go): the
// dev server's requests carry the device's origin, as a page served by it would.
const DEVICE_ORIGIN = new URL(DEVICE).origin;
const same_origin: ProxyOptions['configure'] = (proxy) => {
	proxy.on('proxyReq', (req) => {
		if (req.getHeader('origin')) req.setHeader('origin', DEVICE_ORIGIN);
	});
};

export default defineConfig({
	// relative asset paths: the same build also runs under /p/<capability>/ when
	// another ZeroDesk shows this device in one of its windows (agent/peers.go)
	base: './',
	plugins: [svelte(), UnpluginIcons({ compiler: 'svelte' })],
	define: { __ICON_V__: JSON.stringify(ICON_V) },
	resolve: {
		alias: {
			'🍎': decodeURIComponent(new URL('./src/', import.meta.url).pathname),
		},
	},
	build: {
		outDir: '../agent/web',
		emptyOutDir: true,
		assetsDir: '_app/immutable',
		target: 'es2022',
		reportCompressedSize: true,
	},
	server: {
		proxy: {
			'/api': { target: DEVICE, changeOrigin: true, configure: same_origin },
			'/ws': { target: DEVICE, ws: true, changeOrigin: true, rewriteWsOrigin: true },
			// web-app windows (docs/APP-SPEC.md) are served under /x/<capability>/
			'/x/': { target: DEVICE, ws: true, changeOrigin: true, rewriteWsOrigin: true, configure: same_origin },
			// windows of other devices connected to that device (agent/peers.go)
			'/p/': { target: DEVICE, ws: true, changeOrigin: true, rewriteWsOrigin: true, configure: same_origin },
		},
	},
});
