import { api, ApiError } from '🍎/lib/api.ts';
import { BASE, EMBED } from '🍎/lib/base.ts';

/** Settings › General › Secure address (agent/https.go). */
export type HTTPSMode = 'zerodesk' | 'domain' | 'server' | 'off';

export type HTTPSStatus = {
	/** 'invalid': the stored setting cannot be used; nothing is contacted until a mode is chosen */
	mode: HTTPSMode | 'invalid';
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
	/** with a certificate in service: the last renewal's failure */
	error?: string;
	/** names this device left that could not be removed yet (agent/https_cleanup.go) */
	cleanup: { what: string; error?: string }[] | null;
	/** after a change: where this browser keeps working (the device's plain address) */
	move?: { url: string; public: boolean };
};

/** failed: the last read did not work; status keeps what was read before it. */
export const https = $state({ status: null as HTTPSStatus | null, loading: false, failed: false });

export async function load_https(): Promise<HTTPSStatus | null> {
	https.loading = true;
	try {
		https.status = await api<HTTPSStatus>('/api/https');
		https.failed = false;
	} catch {
		https.failed = true;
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
const RETRY_MS = 30_000;
const RETRIES = 40; // about 20 minutes: a new install gets its certificate in under two
let retry_timer: ReturnType<typeof setTimeout> | undefined;

/** The Vite development server keeps its own origin: it never moves. */
const DEV_SERVER = !!document.querySelector('script[src^="/@vite/client"]');

/** A browser signed in over HTTP moves to the HTTPS name once it is ready:
 *  with a one-time hand-off key, after checking that the name answers. On
 *  any failure it stays on HTTP and says nothing. While the certificate is
 *  on its way it asks again (also after a passing error); when the name does
 *  not answer from this browser or the move is refused, not again in this tab. */
export async function move_to_https(attempt = 0): Promise<void> {
	if (location.protocol !== 'http:' || EMBED || BASE || DEV_SERVER) return;
	try {
		if (sessionStorage.getItem(TRIED)) return;
	} catch {
		return;
	}
	const give_up = () => {
		try {
			sessionStorage.setItem(TRIED, '1');
		} catch {
			/* nothing to remember it in: the next load tries again */
		}
	};
	const later = () => {
		clearTimeout(retry_timer);
		if (attempt < RETRIES) retry_timer = setTimeout(() => void move_to_https(attempt + 1), RETRY_MS);
	};
	try {
		const st = await api<HTTPSStatus>('/api/https');
		if (st.mode === 'off' || st.mode === 'invalid') return;
		if (!st.ready || !st.url) return later();
		if (!(await answers(st.url + 'api/hello'))) return give_up();
		const res = await fetch('/api/https/handoff', { method: 'POST', credentials: 'same-origin' });
		if (!res.ok) return res.status >= 500 || res.status === 409 ? later() : give_up();
		const { url } = (await res.json()) as { url: string };
		if (url?.startsWith('https://')) location.replace(url);
	} catch (e) {
		if (e instanceof ApiError && e.status === 401) return; // signed out
		later();
	}
}
