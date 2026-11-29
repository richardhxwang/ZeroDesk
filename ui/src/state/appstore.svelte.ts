import { api, post } from '🍎/lib/api.ts';
import { devpath } from '🍎/lib/base.ts';
import { install_progress } from '🍎/lib/install_progress.ts';
import { revalidate } from '🍎/lib/swr.svelte.ts';
import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
import { data } from '🍎/state/app_preload.ts';
import { caps } from '🍎/state/capabilities.svelte.ts';
import { t } from '🍎/state/i18n.svelte.ts';
import { notify } from '🍎/state/notifications.svelte.ts';

// The App Store's catalogue and installs. Installs are jobs of the device
// (agent/storejobs.go): the device runs them on its own, one at a time, and
// this page only hands them over and watches them. Closing the window, or a
// connected device's window going away, does not stop them; the window shows
// their progress again when it opens.

export type StoreApp = {
	id: string;
	package: string;
	title: string;
	summary: string;
	description: string;
	locales?: Record<string, { title?: string; summary?: string; description?: string }>;
	categories: string[];
	author: string;
	version: string;
	published_at: string;
	updated_at: string;
	license: string;
	source_repo: string;
	permissions?: Record<string, boolean>;
	icon: string;
	screenshots?: string[];
	size: number;
	installed?: string;
	update?: boolean;
	desktop_id?: string;
	/** Flathub only */
	homepage?: string;
	installed_size?: number;
	runtime?: string;
	verified?: boolean;
};

export type StoreAction = 'install' | 'update' | 'uninstall';

/** queued: waiting its turn; auth: asking for the password; waiting: started, no progress yet */
export type StoreTask = { pct: number; phase: 'queued' | 'auth' | 'waiting' | 'progress'; action: StoreAction; step?: string; job?: string; name?: string; icon?: string };

type Job = {
	id: string;
	app: string;
	action: StoreAction;
	name: string;
	icon?: string;
	state: 'queued' | 'running' | 'done' | 'failed';
	pct: number;
	step?: string;
	error?: string;
	log?: string;
};

/** Which store this device has (agent/capabilities.go store_kind). */
export const store_kind = (): 'cp0' | 'flathub' => (caps.store_kind === 'flathub' || (!caps.store_kind && caps.platform === 'generic') ? 'flathub' : 'cp0');

export const store_state = $state({
	loaded: false,
	apps: [] as StoreApp[],
	tasks: {} as Record<string, StoreTask>,
	/** an install that failed, shown as an alert by the App Store window */
	alert: null as StoreAlert | null,
});

export type StoreAlert = { title: string; message: string; job?: string };

/** failures after the one shown, each shown in turn once the one before is read */
const alerts: StoreAlert[] = [];

/** Show a failure, or keep it until the alert before it has been read. */
export function show_alert(a: StoreAlert) {
	if (a.job && (store_state.alert?.job === a.job || alerts.some((x) => x.job === a.job))) return;
	if (store_state.alert) alerts.push(a);
	else store_state.alert = a;
}

/** apps asking for the password, before the device has the job */
const asking = new Set<string>();
/** what this page last saw of each job */
const seen = new Map<string, Job['state']>();
let timer: ReturnType<typeof setTimeout> | undefined;
let polling = false;

const busy = () => Object.keys(store_state.tasks).length > 0;

function apply(jobs: Job[]) {
	const tasks: Record<string, StoreTask> = {};
	for (const id of asking) if (store_state.tasks[id]) tasks[id] = store_state.tasks[id];
	let changed = false;
	for (const j of jobs) {
		const before = seen.get(j.id);
		seen.set(j.id, j.state);
		const who = { name: j.name, icon: j.icon && devpath(j.icon) };
		if (j.state === 'queued') tasks[j.app] = { pct: 0, phase: 'queued', action: j.action, job: j.id, ...who };
		else if (j.state === 'running') {
			const p = store_kind() === 'cp0' ? install_progress(j.log ?? '', true) : j.pct >= 0 ? j.pct : null;
			tasks[j.app] = { pct: p ?? 0, phase: p === null ? 'waiting' : 'progress', action: j.action, step: j.step, job: j.id, ...who };
		} else if (before !== j.state) {
			changed = true;
			if (j.state === 'done' && before) {
				const key = j.action === 'uninstall' ? 'store.uninstalled_note' : j.action === 'update' ? 'store.updated_note' : 'store.installed_note';
				notify('appstore', j.name, t(key, { name: j.name }));
			}
			if (j.state === 'failed') {
				const key = j.action === 'uninstall' ? 'store.uninstall_failed_title' : 'store.failed_title';
				show_alert({ title: t(key, { name: j.name }), message: j.error || t('store.failed'), job: j.id });
			}
		}
	}
	store_state.tasks = tasks;
	if (changed) {
		revalidate('apps', data.apps).catch(() => {});
		window.dispatchEvent(new Event('zerodesk-apps-changed'));
		window.dispatchEvent(new Event('zerodesk-store-changed'));
	}
}

/** Read the device's jobs now, and keep reading while any is waiting or running. */
export async function watch_jobs() {
	clearTimeout(timer);
	if (polling) return;
	polling = true;
	try {
		const r = await api<{ jobs: Job[] }>('/api/store/jobs');
		apply(r.jobs ?? []);
	} catch {
		/* the device is unreachable for a moment: try again */
	} finally {
		polling = false;
	}
	if (busy()) timer = setTimeout(watch_jobs, 1000);
}

/** The alert of a failed job was read: the device can forget the job, and the next failure shows. */
export function dismiss_alert() {
	const job = store_state.alert?.job;
	store_state.alert = alerts.shift() ?? null;
	if (job) api(`/api/store/jobs/${job}`, { method: 'DELETE' }).catch(() => {});
}

/** Get, update or uninstall an app: the device does it now or after the ones before it. */
export async function enqueue(app: StoreApp, name: string, action: StoreAction = app.update ? 'update' : 'install') {
	if (store_state.tasks[app.id]) return;
	asking.add(app.id);
	store_state.tasks[app.id] = { pct: 0, phase: 'auth', action, name, icon: app.icon };
	try {
		await as_admin(
			async (password) => {
				await post('/api/store/jobs', { action, id: app.id, name, icon: app.icon, password });
			},
			{ title: t('admin.install_title'), action: t('admin.install_ok'), app: { name, icon: app.icon }, source: 'App Store', short: t(action === 'update' ? 'store.update' : 'phone.install') },
		);
	} catch (e) {
		if (!(e instanceof Cancelled)) show_alert({ title: t('store.failed_title', { name }), message: (e as Error).message });
		delete store_state.tasks[app.id];
		return;
	} finally {
		asking.delete(app.id);
	}
	store_state.tasks[app.id] = { pct: 0, phase: 'waiting', action, name, icon: app.icon };
	void watch_jobs();
}

/** Take a waiting app out of the device's queue (one that has started cannot be stopped). */
export function cancel_queued(id: string) {
	const task = store_state.tasks[id];
	if (task?.phase !== 'queued' || !task.job) return;
	delete store_state.tasks[id];
	api(`/api/store/jobs/${task.job}`, { method: 'DELETE' })
		.catch(() => {})
		.finally(() => void watch_jobs());
}
