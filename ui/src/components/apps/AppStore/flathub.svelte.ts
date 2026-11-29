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
	/** per list: the last page read and how many Flathub has */
	pages: {} as Record<string, { page: number; pages: number; per: number }>,
	/** lists reading their next page */
	more: {} as Record<string, boolean>,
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

/** page: the page the device read; pages: how many of the list's pages it can read (agent/flathub.go) */
type ListPage = { apps: StoreApp[]; page?: number; pages?: number };

async function list_page(c: string, page: number, per: number, refresh: boolean): Promise<ListPage> {
	const q = new URLSearchParams({ c, page: String(page), per: String(per), lang: lang() });
	if (refresh) q.set('refresh', '1');
	const r = await api<ListPage>(`/api/flathub/list?${q}`);
	return { apps: (r.apps ?? []).map(fix), page: r.page, pages: r.pages };
}

/** A list: popular, new, updated, or cat:<category>; its first page. */
export async function load_list(c: string, per = 60, refresh = false): Promise<StoreApp[]> {
	const r = await list_page(c, 1, per, refresh);
	fh.lists[c] = r.apps;
	fh.pages[c] = { page: 1, pages: r.pages ?? 1, per };
	return r.apps;
}

/** Whether Flathub has more of a list than was read. */
export const has_more = (c: string) => !!fh.pages[c] && fh.pages[c].page < fh.pages[c].pages;

/** Read a list's next page and add it to the end. */
export async function load_more(c: string): Promise<void> {
	const at = fh.pages[c];
	if (!at || fh.more[c] || at.page >= at.pages) return;
	fh.more[c] = true;
	try {
		const r = await list_page(c, at.page + 1, at.per, false);
		// the list was read again meanwhile (Refresh): this page belongs to the old one
		if (fh.pages[c] !== at) return;
		// the device served another page than asked for: there is nothing more to read
		if (r.page !== undefined && r.page !== at.page + 1) {
			fh.pages[c] = { ...at, pages: at.page };
			return;
		}
		const have = new Set((fh.lists[c] ?? []).map((a) => a.id));
		fh.lists[c] = [...(fh.lists[c] ?? []), ...r.apps.filter((a) => !have.has(a.id))];
		fh.pages[c] = { page: at.page + 1, pages: r.pages ?? at.pages, per: at.per };
	} finally {
		delete fh.more[c];
	}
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
