import { api } from '🍎/lib/api.ts';
import { devpath } from '🍎/lib/base.ts';
import { preferences } from '🍎/state/preferences.svelte.ts';
import type { StoreApp } from '🍎/state/appstore.svelte.ts';

// Flathub, the App Store of a generic Linux machine (agent/flathub.go): the
// device fetches the catalogue and installs with flatpak for its user. Lists
// are asked for page by page; this module keeps what was read.

export type FlathubStatus = {
	flatpak: boolean;
	remote: boolean;
	arch: string;
	graphical_session: boolean;
	package_manager: string;
	apps: StoreApp[];
	updates_error?: string;
};

export const fh = $state({
	status: null as FlathubStatus | null,
	lists: {} as Record<string, StoreApp[]>,
	error: '',
});

// the agent's image links are paths of this device: in a window of it on another desktop they need its prefix
const fix = (a: StoreApp): StoreApp => ({ ...a, categories: a.categories ?? [], icon: a.icon && devpath(a.icon), screenshots: a.screenshots?.map(devpath) });

const lang = () => preferences.lang;

export async function load_status(refresh = false) {
	const s = await api<FlathubStatus>(`/api/flathub/status${refresh ? '?refresh=1' : ''}`);
	s.apps = (s.apps ?? []).map(fix);
	fh.status = s;
}

/** A list: popular, new, updated, or cat:<category>. */
export async function load_list(c: string, per = 60, refresh = false): Promise<StoreApp[]> {
	const q = new URLSearchParams({ c, per: String(per), lang: lang() });
	if (refresh) q.set('refresh', '1');
	const r = await api<{ apps: StoreApp[] }>(`/api/flathub/list?${q}`);
	const apps = (r.apps ?? []).map(fix);
	fh.lists[c] = apps;
	return apps;
}

export async function search(query: string): Promise<StoreApp[]> {
	const r = await api<{ apps: StoreApp[] }>(`/api/flathub/search?${new URLSearchParams({ q: query, lang: lang() })}`);
	return (r.apps ?? []).map(fix);
}

export async function app_page(id: string): Promise<StoreApp> {
	return fix(await api<StoreApp>(`/api/flathub/app?${new URLSearchParams({ id, lang: lang() })}`));
}

/** The installed apps, and which of them have updates. */
export const installed = () => fh.status?.apps ?? [];
export const fh_updates = () => installed().filter((a) => a.update);

/** An app as the device last described it: its installed state is the newest. */
export function fresh(a: StoreApp): StoreApp {
	const i = installed().find((x) => x.id === a.id);
	if (!i) return a.installed ? { ...a, installed: undefined, update: false, desktop_id: undefined } : a;
	return { ...a, installed: i.installed, update: i.update, desktop_id: i.desktop_id };
}
