import { api, ApiError } from '🍎/lib/api.ts';
import { BASE, EMBED } from '🍎/lib/base.ts';

/** Settings › General › Secure address (agent/https.go). */
export type HTTPSMode = 'zerodesk' | 'domain' | 'server' | 'off';

export type HTTPSStatus = {
	mode: HTTPSMode;
	state: 'off' | 'working' | 'ready' | 'error';
	ready: boolean;
	id: string;
	domain: string;
	host: string;
	url: string;
	port: number;
	public: string;
	reachable: boolean | null;
	names: Record<string, string> | null;
	not_after: string;
	entry: string;
	server: string;
	own_domain: string;
	has_token: boolean;
	error?: string;
};

export const https = $state({ status: null as HTTPSStatus | null, loading: false });

export async function load_https(): Promise<HTTPSStatus | null> {
	https.loading = true;
	try {
		https.status = await api<HTTPSStatus>('/api/https');
	} catch {
		https.status = null;
	} finally {
		https.loading = false;
	}
	return https.status;
}

export async function save_https(body: { mode: HTTPSMode; domain?: string; server?: string; token?: string }): Promise<HTTPSStatus> {
	const st = await api<HTTPSStatus>('/api/https', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body),
	});
	https.status = st;
	return st;
}

/** The HTTPS name answers from this browser (DNS-rebinding protection in
 *  some home routers refuses public names that point at private addresses). */
async function answers(url: string, ms = 3000): Promise<boolean> {
	const ctl = new AbortController();
	const timer = setTimeout(() => ctl.abort(), ms);
	try {
		// opaque: only whether the name resolves and TLS works matters
		await fetch(url, { mode: 'no-cors', cache: 'no-store', credentials: 'omit', signal: ctl.signal });
		return true;
	} catch {
		return false;
	} finally {
		clearTimeout(timer);
	}
}

const TRIED = 'zd_https_tried';

/** A browser signed in over HTTP moves to the HTTPS name once it is ready:
 *  with a one-time hand-off key, after checking that the name answers. On
 *  any failure it stays on HTTP and says nothing. Once per tab. */
export async function move_to_https(): Promise<void> {
	if (location.protocol !== 'http:' || EMBED || BASE) return;
	try {
		if (sessionStorage.getItem(TRIED)) return;
		sessionStorage.setItem(TRIED, '1');
	} catch {
		return;
	}
	try {
		const st = await api<HTTPSStatus>('/api/https');
		if (!st.ready || !st.url) return;
		if (!(await answers(st.url + 'api/hello'))) return;
		const res = await fetch('/api/https/handoff', { method: 'POST', credentials: 'same-origin' });
		if (!res.ok) return;
		const { url } = (await res.json()) as { url: string };
		if (url?.startsWith('https://')) location.replace(url);
	} catch (e) {
		if (!(e instanceof ApiError)) return;
	}
}
