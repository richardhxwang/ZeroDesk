import { api, post } from '🍎/lib/api.ts';
import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
import { data } from '🍎/state/app_preload.ts';

// Zagent's settings as the device tool zagent-settings describes them, via
// the agent (/api/zagent/*): groups (sections) of rows, and editing a row.
// One per Zagent window.

export type Row = {
	key: string;
	type: 'toggle' | 'choice' | 'text' | 'secret' | 'action' | 'info';
	label: string;
	value: string;
	options: string[];
	dynamic_options: boolean;
};
export type Section = { id: string; title: string; rows: Row[] };

type Settings = { lang: string; sections: Section[] };
// Same key as the idle / hover prefetch (state/app_preload.ts), so the
// window opens with the last sections and refreshes them behind.
const SWR_KEY = 'zagent';

export class ZagentSettings {
	sections = $state<Section[] | null>(null);
	/** the language Zagent answered in (an older Zagent ignores the request) */
	device_lang = $state('');
	error = $state('');
	busy = $state<string | null>(null);
	row_error = $state<Record<string, string>>({});
	drafts = $state<Record<string, string>>({});
	dynamic = $state<Record<string, string[]>>({});

	/** the language to ask Zagent for */
	#wanted: () => string;

	constructor(wanted: () => string) {
		this.#wanted = wanted;
		const last = cached<Settings>(SWR_KEY);
		if (last) this.#show(last);
	}

	#show(data: Settings) {
		this.device_lang = data.lang;
		// a copy: rows are edited in place, the cache keeps what the device said
		this.sections = structuredClone(data.sections).filter((s) => s.id !== 'web');
	}

	load = async () => {
		try {
			this.#show((await revalidate(SWR_KEY, data.zagent)) as Settings);
			this.error = '';
		} catch (e) {
			this.error = (e as Error).message;
		}
	};

	load_options = async (row: Row) => {
		if (!row.dynamic_options || this.dynamic[row.key]) return;
		try {
			this.dynamic[row.key] = [...new Set(await api<string[]>(`/api/zagent/options?key=${encodeURIComponent(row.key)}&lang=${this.#wanted()}`))];
		} catch (e) {
			this.row_error[row.key] = (e as Error).message;
		}
	};

	set = async (row: Row, value: string) => {
		this.busy = row.key;
		this.row_error[row.key] = '';
		try {
			const r = await post<{ value: string }>(`/api/zagent/set?lang=${this.#wanted()}`, { key: row.key, value });
			row.value = r.value;
			delete this.drafts[row.key];
		} catch (e) {
			this.row_error[row.key] = (e as Error).message;
		}
		this.busy = null;
	};
}
