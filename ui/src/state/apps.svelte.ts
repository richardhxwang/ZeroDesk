import { apps_config } from '🍎/configs/apps/apps-config';
import { api, post } from '🍎/lib/api.ts';
import { available, caps } from '🍎/state/capabilities.svelte.ts';
import { notify } from '🍎/state/notifications.svelte.ts';
import { here, peer_of, several } from '🍎/state/devices.svelte.ts';
import { EMBED } from '🍎/lib/base.ts';
import { create_app_config, type AppConfig } from '🍎/helpers/create-app-config.ts';
import { t } from '🍎/state/i18n.svelte.ts';
import { launchpad, pinned } from '🍎/state/launchpad.svelte.ts';
import { preferences } from '🍎/state/preferences.svelte.ts';

/** Built-in windows (Cardputer, Finder, …). */
export type BuiltinID = keyof typeof apps_config;
/** A window id: a built-in, `dev:<device app id>` for a device app running on the computer,
 * or `web:<app id>` for an app's own web UI (docs/APP-SPEC.md). */
export type AppID = string;

export const builtin_ids = Object.keys(apps_config) as BuiltinID[];
const record = <T>(v: T) => Object.fromEntries(builtin_ids.map((id) => [id, v])) as Record<AppID, T>;

/** Device apps currently open as their own window on the computer. */
export type DeviceWindow = { app: string; name: string };
export const device_windows = $state<Record<string, DeviceWindow>>({});

export const is_device_window = (id: AppID) => id.startsWith('dev:');

/** Windows of another device on this desktop: peer:<device id>:<window id there>.
 * The window loads that device's own ZeroDesk under /d/<device id>/ (agent/peers.go). */
/** pane: the Settings pane to open at */
export type PeerWindow = { peer: string; app: AppID; name?: string; pane?: string };
export const peer_windows = $state<Record<string, PeerWindow>>({});
export const is_peer_window = (id: AppID) => id.startsWith('peer:');
export const peer_window_id = (peer: string, app: AppID) => `peer:${peer}:${app}`;
/** The window id on the other device for a peer window, else undefined. */
export function peer_app(id: AppID): AppID | undefined {
	if (!is_peer_window(id)) return undefined;
	return id.split(':').slice(2).join(':');
}

/** Apps that ship a ZeroDesk web UI (GET /api/webapps). */
export type WebAppInfo = {
	id: string;
	name: string;
	description?: string;
	width: number;
	height: number;
	min_width: number;
	min_height: number;
	resizable: boolean;
	titlebar: 'standard' | 'app';
	permissions: string[];
	backend: boolean;
	/** the device app (.desktop id) this window replaces */
	device_app?: string;
};
export const web_apps = $state<Record<string, WebAppInfo>>({});
/** open web-app windows; value = title set by the page (zd.window.setTitle) */
export const web_windows = $state<Record<string, { title?: string }>>({});
export const is_web_window = (id: AppID) => id.startsWith('web:');

let web_loading: Promise<void> | null = null;
export function load_web_apps(force = false): Promise<void> {
	if (web_loading && !force) return web_loading;
	web_loading = api<WebAppInfo[]>('/api/webapps')
		.then((list) => {
			for (const k of Object.keys(web_apps)) if (!list.some((a) => a.id === k)) delete web_apps[k];
			for (const a of list) web_apps[a.id] = a;
		})
		.catch(() => {
			web_loading = null;
		});
	return web_loading;
}

export const web_for_device = (device_id: string) => Object.values(web_apps).find((a) => a.device_app === device_id);

/** Window operations an embedded page may ask for (move by drag, resize, zoom). */
export const window_controls: Record<AppID, { move_by(dx: number, dy: number): void; resize(w: number, h: number): void; zoom(): void }> = {};

const device_config = create_app_config({
	title: 'app.device',
	width: 880,
	height: 560,
	min_width: 480,
	min_height: 340,
});

export function config_of(id: AppID): Required<Pick<AppConfig, 'resizable' | 'expandable' | 'width' | 'height' | 'min_width' | 'min_height'>> & AppConfig {
	const inner = peer_app(id);
	if (inner !== undefined) return config_of(inner);
	if (is_web_window(id)) {
		const a = web_apps[id.slice(4)];
		if (a) {
			return create_app_config({
				title: 'app.device',
				width: a.width,
				height: a.height,
				min_width: a.min_width,
				min_height: a.min_height,
				resizable: a.resizable,
				expandable: a.resizable,
			});
		}
	}
	return (apps_config as Record<string, ReturnType<typeof create_app_config>>)[id] ?? device_config;
}

export function title_of(id: AppID): string {
	const inner = peer_app(id);
	if (inner !== undefined) {
		const w = peer_windows[id];
		const peer = peer_of(w?.peer ?? id.split(':')[1]);
		const own = w?.name || (inner.startsWith('dev:') || inner.startsWith('web:') ? '' : t(config_of(inner).title));
		return peer ? `${own} — ${peer.name}` : own;
	}
	// with several devices on the desktop every window names its device, this one's too
	const own = local_title(id);
	return several() && own && id !== 'launchpad' ? `${own} — ${here().name}` : own;
}

function local_title(id: AppID): string {
	if (is_web_window(id)) return web_windows[id]?.title || web_apps[id.slice(4)]?.name || '';
	if (is_device_window(id)) {
		const app = id.slice(4);
		return device_windows[id]?.name ?? pinned.apps.find((a) => a.id === app)?.name ?? '';
	}
	return t(config_of(id).title);
}

/** Device apps that have a native window here: desktop-file id -> built-in window. */
export const native_of: Record<string, BuiltinID> = {
	files: 'finder',
	...Object.fromEntries(
		Object.entries(apps_config as Record<string, AppConfig>)
			.filter(([, c]) => c.native_for)
			.flatMap(([id, c]) => [c.native_for!].flat().map((d) => [d, id as BuiltinID])),
	),
};

/** Open a device app: its native window when there is one, otherwise a virtual screen.
 * On a generic Linux machine there is no LCD to copy: the app opens in that machine's own desktop. */
export function open_device_app(app: { id: string; name: string }) {
	if (is_web_window(app.id)) return open_web_app(app.id.slice(4));
	if (caps.loaded && !caps.has.virtual_screen) {
		post('/api/apps/open', { id: app.id })
			.then(() => available('linux_desktop') && open_app('desktop'))
			.catch((e: Error) => notify('finder', app.name, e.message));
		return;
	}
	const native = native_of[app.id];
	if (native) return open_app(native);
	const web = web_for_device(app.id);
	if (web) return open_web_app(web.id);
	const wid = `dev:${app.id}`;
	device_windows[wid] = { app: app.id, name: app.name };
	open_app(wid);
}

/** Open an app's web UI in its own window. */
export function open_web_app(id: string) {
	const wid = `web:${id}`;
	if (!web_windows[wid]) web_windows[wid] = {};
	open_app(wid);
}

export const apps = $state({
	// the Cardputer window opens by itself unless Settings › General says not to
	open: { ...record(false), device: preferences.open_cardputer } as Record<AppID, boolean>,
	/** minimized windows stay open but are hidden into the dock */
	minimized: record(false) as Record<AppID, boolean>,

	active: (preferences.open_cardputer ? 'device' : '') as AppID | '',

	/** Maximum zIndex for the active app. Starts at -2 so the first focus becomes 0. */
	active_z_index: -2,
	z_indices: record(0) as Record<AppID, number>,

	is_being_dragged: false as boolean,
	fullscreen: record(false) as Record<AppID, boolean>,
});

export function open_app(id: AppID) {
	// inside another device's window the desktop around it opens the window (Embed.svelte)
	if (EMBED && open_in_host(id)) return;
	// a window this machine cannot fill (the LCD on a generic Linux machine) never opens,
	// whichever menu asks for it
	const needs = (apps_config as Record<string, AppConfig>)[id]?.requires;
	if (needs && !available(needs)) return;
	// opening an app (from the Dock, Finder, …) takes focus away from Launchpad, like macOS
	launchpad.open = false;
	apps.open[id] = true;
	apps.minimized[id] = false;
	apps.active = id;
}

/** The Settings pane to show when Settings next looks (set by open_settings). */
export const settings_nav = $state({ pane: '' });

/** Open Settings at one pane, e.g. 'terminal' from the Terminal's toolbar. */
export function open_settings(pane: string) {
	settings_nav.pane = pane;
	open_app('settings');
}

// How many times each window has been closed; see closed_since.
const close_count: Record<string, number> = {};

/**
 * For a reply that acts on a window (opens or closes windows, starts an app):
 * call it when the request goes out; the returned check is true once the window
 * has been closed since then. Taken per request, not per component: a window
 * reopened during its close animation is the same component brought back.
 */
export function closed_since(id: AppID): () => boolean {
	const n = close_count[id] ?? 0;
	return () => (close_count[id] ?? 0) !== n;
}

export function close_app(id: AppID) {
	// the window shown inside another device's desktop: that desktop owns the frame
	if (EMBED && id === EMBED && window.parent !== window) window.parent.postMessage({ zerodesk: 'close' }, '*');
	close_count[id] = (close_count[id] ?? 0) + 1;
	apps.open[id] = false;
	apps.minimized[id] = false;
	apps.fullscreen[id] = false;
	if (is_device_window(id)) {
		// let the close animation finish before the window record goes away
		setTimeout(() => !apps.open[id] && delete device_windows[id], 400);
	}
	if (is_web_window(id)) {
		setTimeout(() => !apps.open[id] && delete web_windows[id], 400);
	}
	if (is_peer_window(id)) {
		setTimeout(() => !apps.open[id] && delete peer_windows[id], 400);
	}
	if (apps.active === id) {
		// focus the top-most remaining window, like macOS
		const next = open_ids()
			.filter((a) => apps.open[a] && !apps.minimized[a])
			.sort((a, b) => apps.z_indices[b] - apps.z_indices[a])[0];
		apps.active = next ?? '';
	}
}

export function minimize_app(id: AppID) {
	apps.minimized[id] = true;
	if (apps.active === id) {
		const next = open_ids()
			.filter((a) => a !== id && apps.open[a] && !apps.minimized[a])
			.sort((a, b) => apps.z_indices[b] - apps.z_indices[a])[0];
		apps.active = next ?? '';
	}
}

/** Every window id that can be open right now. */
export function open_ids(): AppID[] {
	return [...builtin_ids.filter((id) => id !== 'launchpad'), ...Object.keys(device_windows), ...Object.keys(web_windows), ...Object.keys(peer_windows)];
}

/** Close the windows this machine cannot fill (the LCD window opens by default on a CardputerZero). */
export function apply_capabilities() {
	for (const [id, c] of Object.entries(apps_config as Record<string, AppConfig>)) {
		if (c.requires && !available(c.requires) && apps.open[id]) {
			apps.open[id] = false;
			if (apps.active === id) apps.active = '';
		}
	}
}

/** Open a window of another device on this desktop. */
export function open_peer_app(peer: string, app: AppID, name?: string, pane?: string) {
	const wid = peer_window_id(peer, app);
	if (!peer_windows[wid]) peer_windows[wid] = { peer, app, name, pane };
	open_app(wid);
}

/** In an embedded window: hand the request to the desktop around it. */
function open_in_host(id: AppID): boolean {
	if (window.parent === window) return false;
	const name = is_device_window(id) ? device_windows[id]?.name : is_web_window(id) ? web_apps[id.slice(4)]?.name : undefined;
	// Settings opened at one pane (the Terminal's Appearance button) keeps it
	const pane = id === 'settings' ? settings_nav.pane || undefined : undefined;
	settings_nav.pane = '';
	// '*': this page has an opaque origin, and nothing in the message is secret
	window.parent.postMessage({ zerodesk: 'open', window: id, name, pane }, '*');
	return true;
}
