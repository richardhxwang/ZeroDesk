import { api, ApiError } from '🍎/lib/api.ts';
import { BASE, EMBED } from '🍎/lib/base.ts';
import { tour_active, tour_ended, with_tour_state } from './session.svelte.ts';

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
	cleanup: { what: string; error?: string; stopped?: boolean }[] | null;
	/** after a change: where this browser keeps working (the device's plain address) */
	move?: { url: string; public: boolean; stay?: boolean };
};

/** failed: the last read did not work; status keeps what was read before it. */
export const https = $state({ status: null as HTTPSStatus | null, loading: false, failed: false });

const MODES = ['zerodesk', 'domain', 'server', 'off', 'invalid'];
const STATES = ['off', 'working', 'ready', 'error'];

/** A reply that is a status at all (a cut-off or foreign body is a failed read). */
function is_status(v: unknown): v is HTTPSStatus {
	const s = v as HTTPSStatus | null;
	return !!s && typeof s === 'object' && MODES.includes(s.mode) && STATES.includes(s.state) && typeof s.ready === 'boolean';
}

// Replies can arrive in another order than they were asked for. Every read and change gets
// the next number: a read sent before a change, or while one was on its way, may show the
// setting from before it and is dropped, as is a reply older than the one shown.
let seq = 0;
/** the number of the reply https.status shows */
let shown = 0;
/** the number of the last change sent */
let changed_at = 0;
/** changes on their way */
let changing = 0;

/** Reads the setting. Returns it when the read worked, else null (and
 *  https.status keeps what an earlier read found). A reply overtaken by a
 *  change or by a newer reply is dropped: null, and nothing is updated. */
export async function load_https(): Promise<HTTPSStatus | null> {
	const n = ++seq;
	const during_change = changing > 0;
	const current = () => !during_change && n > changed_at && n > shown;
	https.loading = true;
	try {
		const st = await api<unknown>('/api/https');
		if (!current()) return null;
		if (!is_status(st)) throw new Error('not a secure address status');
		shown = n;
		https.status = st;
		https.failed = false;
		return st;
	} catch {
		if (current()) https.failed = true;
		return null;
	} finally {
		https.loading = false;
	}
}

/** A change of the setting. leave: go ahead although the change takes this page's
 *  address away and the device knows no other address this browser reaches (it refused
 *  first with code no_way_back, agent/https_api.go). */
export type HTTPSChange = { mode: HTTPSMode; domain?: string; server?: string; token?: string; leave?: boolean };

/** The device refused a change that would leave this page without a way back, until the
 *  user agrees (the same change again with leave). */
export const is_no_way_back = (e: unknown) => e instanceof ApiError && e.status === 409 && e.code === 'no_way_back';

export async function save_https(body: HTTPSChange): Promise<HTTPSStatus> {
	const n = ++seq;
	changed_at = n;
	changing++;
	try {
		const st = await api<HTTPSStatus>('/api/https', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body),
		});
		if (n > shown) {
			shown = n;
			https.status = st;
			https.failed = false;
		}
		return st;
	} finally {
		changing--;
	}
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
/** A name that just got its certificate may not resolve yet (DNS on its way,
 *  a network change): it is checked again after each of these waits before
 *  this page stays on HTTP (about two minutes in all). */
const PROBE_GAPS_MS = [5_000, 15_000, 30_000, 60_000];

/** The Vite development server keeps its own origin: it never moves. */
const DEV_SERVER = !!document.querySelector('script[src^="/@vite/client"]');

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** How the move ended: this page stays on its address, or it is being
 *  replaced by the HTTPS name. */
export type HTTPSMove = 'stay' | 'moving';

let moving: Promise<HTTPSMove> | null = null;

/** A browser signed in over HTTP moves to the HTTPS name once it is ready:
 *  with a one-time hand-off key, after checking that the name answers, and
 *  not while the tour is running (it carries the tour's mark along). The
 *  promise settles only once that is decided (the tour waits for it): while
 *  the certificate is on its way it asks again (also after a passing error),
 *  and a name that does not answer is checked again a few times. It stays on
 *  HTTP, and says nothing, when HTTPS is off, the certificate does not come,
 *  the name keeps not answering (a reload checks again) or the device refuses
 *  the move (not again in this tab). */
export function move_to_https(): Promise<HTTPSMove> {
	moving ??= run_move().finally(() => (moving = null));
	return moving;
}

async function run_move(): Promise<HTTPSMove> {
	if (location.protocol !== 'http:' || EMBED || BASE || DEV_SERVER) return 'stay';
	try {
		if (sessionStorage.getItem(TRIED)) return 'stay';
	} catch {
		return 'stay';
	}
	let waits = 0;
	let probes = 0;
	for (;;) {
		const step = await move_step();
		if (step === 'stay' || step === 'moving') return step;
		if (step === 'no_answer') {
			// a check that fails is retried; the certificate is there
			if (probes >= PROBE_GAPS_MS.length) return 'stay';
			await sleep(PROBE_GAPS_MS[probes++]);
		} else {
			if (waits++ >= RETRIES) return 'stay';
			await sleep(RETRY_MS);
		}
	}
}

async function move_step(): Promise<HTTPSMove | 'later' | 'no_answer'> {
	const refused = (): HTTPSMove => {
		try {
			sessionStorage.setItem(TRIED, '1');
		} catch {
			/* nothing to remember it in: the next load tries again */
		}
		return 'stay';
	};
	try {
		const st = await api<HTTPSStatus>('/api/https');
		if (st.mode === 'off' || st.mode === 'invalid') return 'stay';
		if (!st.ready || !st.url) return 'later';
		if (!(await answers(st.url + 'api/hello'))) return 'no_answer';
		for (;;) {
			// a tour in progress is finished first; the key is asked for after it (it lasts a minute)
			await tour_ended();
			const res = await fetch('/api/https/handoff', { method: 'POST', credentials: 'same-origin' });
			if (!res.ok) return res.status >= 500 || res.status === 409 ? 'later' : refused();
			const { url } = (await res.json()) as { url: string };
			if (!url?.startsWith('https://')) return refused();
			// a tour that started while the key was on its way (its timer, or the menu) is not
			// cut off either: after it a new key is asked for, this one may have expired by then
			if (tour_active()) continue;
			location.replace(with_tour_state(url));
			return 'moving';
		}
	} catch (e) {
		if (e instanceof ApiError && e.status === 401) return 'stay'; // signed out
		return 'later';
	}
}
