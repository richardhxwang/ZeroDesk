// The dev server (pnpm dev) gives requests from its own pages the device's
// Origin, and only those: a request from another site, with or without
// Sec-Fetch-Site, reaches the device with its own Origin, so the device's
// check (agent/hosts.go) still refuses it.
// The dev server's own origin is compared whole: the same host and port with
// the other scheme is another site. Checked with the dev server over HTTP and
// over HTTPS (a throwaway self-signed certificate; needs openssl).
// usage: node scripts/check-dev-proxy.mjs
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer as http_server, request } from 'node:http';
import { request as https_request } from 'node:https';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createServer } from 'vite';

const seen = [];
const device = http_server((req, res) => {
	seen.push({ path: req.url, origin: req.headers.origin });
	res.end('{}');
});
device.on('upgrade', (req, socket) => {
	seen.push({ path: req.url, origin: req.headers.origin });
	socket.end('HTTP/1.1 403 Forbidden\r\n\r\n');
});
await new Promise((r) => device.listen(0, '127.0.0.1', r));
const DEVICE = `http://127.0.0.1:${device.address().port}`;
process.env.ZERODESK_DEVICE = DEVICE;

// a self-signed certificate for the dev server over HTTPS (pnpm dev with server.https)
const tmp = mkdtempSync(join(tmpdir(), 'zd-dev-proxy-'));
execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-subj', '/CN=127.0.0.1', '-keyout', join(tmp, 'key.pem'), '-out', join(tmp, 'cert.pem')], { stdio: 'ignore' });
const tls = { key: readFileSync(join(tmp, 'key.pem')), cert: readFileSync(join(tmp, 'cert.pem')) };
rmSync(tmp, { recursive: true, force: true });

let fails = 0;
let cases = 0;
const expect = (got, want, what) => {
	const ok = got === want;
	cases++;
	console.log(`${ok ? 'PASS' : 'FAIL'} ${what}: ${got ?? '(none)'}`);
	if (!ok) fails++;
};

for (const scheme of ['http', 'https']) {
	const vite = await createServer({
		configFile: new URL('../vite.config.ts', import.meta.url).pathname,
		logLevel: 'silent',
		server: { port: 0, host: '127.0.0.1', ...(scheme === 'https' ? { https: tls } : {}) },
	});
	await vite.listen();
	const port = vite.httpServer.address().port;
	const DEV = `${scheme}://127.0.0.1:${port}`;
	// the same host and port with the other scheme is another origin
	const OTHER_SCHEME = `${scheme === 'http' ? 'https' : 'http'}://127.0.0.1:${port}`;
	const send = (path, headers, upgrade = false) =>
		new Promise((done) => {
			seen.length = 0;
			const req = (scheme === 'https' ? https_request : request)({
				host: '127.0.0.1',
				port,
				path,
				rejectUnauthorized: false,
				method: upgrade ? 'GET' : 'POST',
				headers: { host: `127.0.0.1:${port}`, ...headers, ...(upgrade ? { connection: 'Upgrade', upgrade: 'websocket', 'sec-websocket-version': '13', 'sec-websocket-key': 'dGhlIHNhbXBsZSBub25jZQ==' } : {}) },
			});
			const end = () => setTimeout(() => done(seen[0]?.origin), 50);
			req.on('response', (res) => (res.resume(), res.on('end', end)));
			req.on('upgrade', end);
			req.on('error', end);
			req.end(upgrade ? undefined : '{}');
		});
	console.log(`== dev server over ${scheme}`);
	for (const path of ['/api/settings', '/x/0123456789abcdef0123456789abcdef/a', '/p/0123456789abcdef0123456789abcdef/api/x']) {
		expect(await send(path, { origin: DEV }), DEVICE, `${path} from the dev page gets the device's Origin`);
		expect(await send(path, { origin: DEV, 'sec-fetch-site': 'same-origin' }), DEVICE, `${path} same-origin with Fetch Metadata gets the device's Origin`);
		expect(await send(path, { origin: 'http://evil.example' }), 'http://evil.example', `${path} from another site without Fetch Metadata keeps its Origin`);
		expect(await send(path, { origin: 'http://evil.example', 'sec-fetch-site': 'cross-site' }), 'http://evil.example', `${path} cross-site keeps its Origin`);
		expect(await send(path, { origin: 'null' }), 'null', `${path} from an opaque origin keeps "null"`);
		expect(await send(path, { origin: `${scheme}://127.0.0.1:${port + 1}` }), `${scheme}://127.0.0.1:${port + 1}`, `${path} from another port keeps its Origin`);
		expect(await send(path, { origin: OTHER_SCHEME }), OTHER_SCHEME, `${path} from the same host and port over ${OTHER_SCHEME.split(':')[0]}, without Fetch Metadata, keeps its Origin`);
	}
	expect(await send('/ws/term', { origin: DEV }, true), DEVICE, 'WebSocket from the dev page gets the device Origin');
	expect(await send('/ws/term', { origin: 'http://evil.example' }, true), 'http://evil.example', 'WebSocket from another site keeps its Origin');
	expect(await send('/ws/term', { origin: OTHER_SCHEME }, true), OTHER_SCHEME, 'WebSocket from the same host and port with the other scheme keeps its Origin');
	await vite.close();
}

device.close();
if (cases === 0) fails++;
console.log(fails ? `${fails} failed` : `all ${cases} passed`);
process.exit(fails ? 1 : 0);
