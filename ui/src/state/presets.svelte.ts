import { devpath } from '🍎/lib/base.ts';
import type { ITheme } from '@xterm/xterm';
import { api, post } from '🍎/lib/api.ts';
import { as_admin } from './admin.svelte.ts';
import { preferences } from './preferences.svelte.ts';
import { t } from './i18n.svelte.ts';

// Downloadable Terminal presets (agent/presets.go). The list, with a few
// colours per scheme for the tiles, comes from the device; a preset's files
// are downloaded to the device once someone confirms it, and from then on
// every browser that signs in to it can use them.

export type Mode = 'light' | 'dark';

export type PresetTheme = {
	id: string;
	name: string;
	/**
	 * Per variant: background, foreground, red, green, yellow, blue, magenta,
	 * cyan. A family with both variants follows Appearance.
	 */
	preview: Partial<Record<Mode, string[]>>;
	size: number;
	installed: boolean;
};

/** The variant of a scheme to show for the current appearance. */
export function variant_of(th: Pick<PresetTheme, 'preview'>, scheme: Mode): Mode {
	return th.preview[scheme] ? scheme : scheme === 'dark' ? 'light' : 'dark';
}

export type PresetFont = {
	id: string;
	name: string;
	family: string;
	/** has the Powerline and icon glyphs that prompt themes use */
	nerd: boolean;
	license: string;
	size: number;
	installed: boolean;
};

/** An add-on for the device's own shell (agent/shell.go). */
export type PresetShell = {
	id: string;
	name: string;
	/** works only in zsh */
	zsh: boolean;
	license: string;
	size: number;
	installed: boolean;
};

export const presets = $state({
	themes: [] as PresetTheme[],
	fonts: [] as PresetFont[],
	shell: [] as PresetShell[],
	loaded: false,
	/** ids being downloaded */
	busy: {} as Record<string, boolean>,
	/** id → message of the last failed download */
	failed: {} as Record<string, string>,
});

let loading: Promise<void> | null = null;

export function load_presets(force = false): Promise<void> {
	if (loading && !force) return loading;
	loading = api<{ themes: PresetTheme[]; fonts: PresetFont[]; shell: PresetShell[] }>('/api/presets')
		.then((d) => {
			presets.themes = d.themes;
			presets.fonts = d.fonts;
			presets.shell = d.shell ?? [];
			presets.loaded = true;
		})
		.catch((e) => {
			loading = null;
			throw e;
		});
	return loading;
}

function find(id: string): PresetTheme | PresetFont | PresetShell | undefined {
	return presets.themes.find((p) => p.id === id) ?? presets.fonts.find((p) => p.id === id) ?? presets.shell.find((p) => p.id === id);
}

/** Download a preset to the device. Resolves true once it can be used. */
export async function get_preset(id: string): Promise<boolean> {
	const p = find(id);
	if (!p) return false;
	if (p.installed) return true;
	presets.busy[id] = true;
	delete presets.failed[id];
	try {
		await post(`/api/presets/${encodeURIComponent(id)}`, {});
		p.installed = true;
		return true;
	} catch (e) {
		presets.failed[id] = (e as Error).message;
		return false;
	} finally {
		delete presets.busy[id];
	}
}

export async function remove_preset(id: string): Promise<void> {
	const p = find(id);
	await api(`/api/presets/${encodeURIComponent(id)}`, { method: 'DELETE' });
	if (p) p.installed = false;
	themes.delete(`${id}/light`);
	themes.delete(`${id}/dark`);
	fonts.delete(id);
}

/* ---- colour schemes ---- */

const themes = new Map<string, Promise<ITheme>>();

/** The xterm.js theme of a downloaded scheme's variant (Windows Terminal format on disk). */
export function theme_of(id: string, mode: Mode): Promise<ITheme> {
	const key = `${id}/${mode}`;
	let t = themes.get(key);
	if (!t) {
		t = api<Record<string, string>>(`/api/presets/${encodeURIComponent(id)}/${mode}.json`).then((c) => ({
			background: c.background,
			foreground: c.foreground,
			cursor: c.cursorColor ?? c.foreground,
			cursorAccent: c.background,
			selectionBackground: c.selectionBackground,
			black: c.black,
			red: c.red,
			green: c.green,
			yellow: c.yellow,
			blue: c.blue,
			magenta: c.purple,
			cyan: c.cyan,
			white: c.white,
			brightBlack: c.brightBlack,
			brightRed: c.brightRed,
			brightGreen: c.brightGreen,
			brightYellow: c.brightYellow,
			brightBlue: c.brightBlue,
			brightMagenta: c.brightPurple,
			brightCyan: c.brightCyan,
			brightWhite: c.brightWhite,
		}));
		t.catch(() => themes.delete(key));
		themes.set(key, t);
	}
	return t;
}

/* ---- fonts ---- */

const fonts = new Map<string, Promise<string>>();

/** Register a downloaded font with the page; resolves to its CSS family name. */
export function font_family_of(font: PresetFont): Promise<string> {
	let f = fonts.get(font.id);
	if (!f) {
		// a family name of our own, so a copy installed on the computer is not shadowed
		const family = `ZeroDesk ${font.name}`;
		const ext = font.nerd ? 'ttf' : 'woff2';
		const faces = [400, 700].map(
			(weight) =>
				new FontFace(family, `url(${devpath(`/api/presets/${encodeURIComponent(font.id)}/${weight}.${ext}`)})`, {
					weight: String(weight),
					display: 'block',
				}),
		);
		f = Promise.all(faces.map((face) => face.load())).then((loaded) => {
			for (const face of loaded) document.fonts.add(face);
			return family;
		});
		f.catch(() => fonts.delete(font.id));
		fonts.set(font.id, f);
	}
	return f;
}

/**
 * Whether a font installed on this computer answers to `family`. Browsers
 * cannot list local fonts, so compare text widths against the generic
 * monospace face: an unknown name falls back to it and measures the same.
 */
export function local_font_available(family: string): boolean {
	const name = family.trim();
	if (!name) return false;
	const ctx = document.createElement('canvas').getContext('2d');
	if (!ctx) return true;
	const sample = 'mmmmmmmmmmlli10WQ@{}';
	return ['monospace', 'serif'].some((base) => {
		ctx.font = `20px ${base}`;
		const plain = ctx.measureText(sample).width;
		ctx.font = `20px "${name.replaceAll('"', '')}", ${base}`;
		return ctx.measureText(sample).width !== plain;
	});
}

/* ---- the device's shell ---- */

export type Prompt = '' | 'starship' | 'robbyrussell' | 'agnoster' | 'powerlevel10k';
export type ShellState = { shell: 'bash' | 'zsh'; prompt: Prompt; tools: string[] };

/** the add-on each prompt style comes from */
export const PROMPT_ADDON: Record<Prompt, string> = {
	'': '',
	starship: 'starship',
	robbyrussell: 'ohmyzsh',
	agnoster: 'ohmyzsh',
	powerlevel10k: 'powerlevel10k',
};

export const shell = $state({
	state: { shell: 'bash', prompt: '', tools: [] } as ShellState,
	/** what the Terminal starts when zsh is not chosen ("bash" in the state): ash on Alpine */
	login: 'bash',
	/** zsh is installed on the device */
	zsh: false,
	/** zsh is installed or this machine's package manager can install it */
	zsh_installable: true,
	loaded: false,
	/** what is being changed (a prompt or tool id, or "shell") */
	busy: '',
	error: '',
});

export async function load_shell(): Promise<void> {
	const d = await api<{ state: ShellState; zsh: boolean; zsh_installable?: boolean; login_shell?: string }>('/api/shell');
	shell.state = { ...d.state, tools: d.state.tools ?? [] };
	shell.login = d.login_shell || 'bash'; // older agents: bash
	shell.zsh = d.zsh;
	shell.zsh_installable = d.zsh_installable ?? true; // older agents: apt
	shell.loaded = true;
}

const needs_zsh = (id: string) => !!presets.shell.find((p) => p.id === id)?.zsh;

/**
 * Turn the shell to `next`: download the add-ons it uses, install zsh when
 * it is needed (asking for the device password), then save it. `what` is
 * the row being changed, for its spinner.
 */
export async function set_shell(next: ShellState, what: string): Promise<boolean> {
	shell.busy = what;
	shell.error = '';
	try {
		const ids = [PROMPT_ADDON[next.prompt], ...next.tools].filter(Boolean);
		if (ids.some(needs_zsh)) next = { ...next, shell: 'zsh' };
		for (const id of ids) if (!(await get_preset(id))) throw new Error(presets.failed[id] ?? id);
		if (next.shell === 'zsh' && !shell.zsh) {
			await as_admin((password) => post('/api/shell/zsh', { password }), {
				title: t('settings.install_zsh_title'),
				action: t('settings.install_zsh_action'),
			});
			shell.zsh = true;
		}
		const d = await post<{ state: ShellState; zsh: boolean; login_shell?: string }>('/api/shell', next);
		shell.state = { ...d.state, tools: d.state.tools ?? [] };
		if (d.login_shell) shell.login = d.login_shell;
		shell.zsh = d.zsh;
		return true;
	} catch (e) {
		if ((e as Error).name !== 'Cancelled' && (e as Error).message !== 'cancelled') shell.error = (e as Error).message;
		return false;
	} finally {
		shell.busy = '';
	}
}

/* ---- Settings › Terminal: try before downloading ---- */

/**
 * Settings › Terminal's picking state, shared by the preview, the scheme
 * grid and the font list. A scheme or font that is not on the device is
 * only `pending` when picked: the preview shows the scheme, and nothing is
 * downloaded until Download and Use. The preview has its own Light/Dark,
 * apart from Appearance.
 */
/**
 * How many times a scheme or a font has been chosen. A download that ends
 * after a newer choice (another scheme, the built-in one) is kept on the
 * device but not put to use.
 */
const choice = { theme: 0, font: 0 };

/**
 * Downloads waiting to be put to use. `expect`: the scheme or font in use
 * when the download started; any other change of it is a newer choice.
 * Removing an item touches only what concerns that item: its own download
 * is dropped, and a download that expected it in use now expects the
 * built-in one it fell back to.
 */
const downloads = new Set<{ kind: 'theme' | 'font'; id: string; expect: string; dropped: boolean }>();

export const trial = $state({
	/** a scheme or font picked but not downloaded yet */
	pending: null as { kind: 'theme' | 'font'; id: string } | null,
	/** the preview's own Light/Dark */
	preview_mode: 'light' as Mode,
});

/** Start the pane afresh: nothing pending, the preview in Appearance's mode. */
export function reset_trial(scheme: Mode) {
	choice.theme++;
	choice.font++;
	trial.pending = null;
	trial.preview_mode = scheme;
}

/** The scheme the preview shows: the one waiting to be downloaded, or the one in use. */
export function shown_theme(): string {
	return trial.pending?.kind === 'theme' ? trial.pending.id : preferences.term_theme;
}

export function pick_theme(id: string) {
	if (presets.busy[id]) return;
	choice.theme++;
	const th = presets.themes.find((p) => p.id === id);
	if (th && !th.installed) {
		trial.pending = { kind: 'theme', id };
		if (!th.preview[trial.preview_mode]) trial.preview_mode = trial.preview_mode === 'dark' ? 'light' : 'dark';
		return;
	}
	trial.pending = null;
	preferences.term_theme = id;
}

export function pick_font(id: string) {
	if (presets.busy[id]) return;
	choice.font++;
	const f = presets.fonts.find((p) => p.id === id);
	if (f && !f.installed) {
		trial.pending = { kind: 'font', id };
		return;
	}
	trial.pending = null;
	preferences.term_font = id;
}

/** Download and Use: download what is pending and apply it. A failure shows on the item. */
export async function download_pending() {
	const p = trial.pending;
	if (!p || presets.busy[p.id]) return;
	const n = ++choice[p.kind];
	const in_use = () => (p.kind === 'theme' ? preferences.term_theme : preferences.term_font);
	const d = { kind: p.kind, id: p.id, expect: in_use(), dropped: false };
	downloads.add(d);
	let ok: boolean;
	try {
		ok = await get_preset(p.id);
	} finally {
		downloads.delete(d);
	}
	// chosen since (another scheme or font, the built-in one), or removed: that stays
	if (!ok || d.dropped || choice[p.kind] !== n || in_use() !== d.expect) return;
	if (trial.pending?.id === p.id) trial.pending = null;
	if (p.kind === 'theme') preferences.term_theme = p.id;
	else preferences.term_font = p.id;
}

/** Remove a downloaded scheme or font; one in use falls back to the built-in scheme or the system font. */
export async function remove_downloaded(kind: 'theme' | 'font', id: string) {
	try {
		await remove_preset(id);
	} catch (e) {
		// still on the device: it stays in use
		presets.failed[id] = (e as Error).message;
		return;
	}
	// only what concerns this item changes: a download of it is not used any more, and
	// another one chosen meanwhile still is
	const builtin = kind === 'theme' ? 'zerodesk' : 'system';
	for (const d of downloads) {
		if (d.kind !== kind) continue;
		if (d.id === id) d.dropped = true;
		else if (d.expect === id) d.expect = builtin;
	}
	if (trial.pending?.id === id) trial.pending = null;
	if (kind === 'theme' && preferences.term_theme === id) preferences.term_theme = builtin;
	if (kind === 'font' && preferences.term_font === id) preferences.term_font = builtin;
}
