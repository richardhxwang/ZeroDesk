import { devpath } from '🍎/lib/base.ts';
import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
import { data } from '🍎/state/app_preload.ts';
import { tick } from 'svelte';
import { ApiError, post } from '🍎/lib/api.ts';
import { t } from '🍎/state/i18n.svelte.ts';
import { show_context_menu } from '🍎/state/contextmenu.svelte.ts';
import { APPS_LOCATION, FILE_MIME, TRASH_LOCATION } from '🍎/state/finder_nav.svelte.ts';
import { fetch_device_file, IMAGE_EXT, use_as_wallpaper } from '🍎/lib/wallpapers.ts';
import { install_path, installer, is_package } from '🍎/state/installer.svelte.ts';
import { available } from '🍎/state/capabilities.svelte.ts';

// One Finder window's folder, history, selection and file operations. The
// window's parts (sidebar, toolbar, list) all read and act on the same object.

export type Entry = { name: string; path: string; dir: boolean; size: number; modified: string; hidden?: boolean };

export const is_virtual = (p: string) => p === APPS_LOCATION || p === TRASH_LOCATION;

function join(dir: string, name: string) {
	return dir === '/' ? `/${name}` : `${dir}/${name}`;
}

export class FinderState {
	path = $state('');
	entries = $state<Entry[]>([]);
	loading = $state(false);
	error = $state('');
	selected = $state<string | null>(null);
	renaming = $state<string | null>(null);
	rename_value = $state('');
	show_hidden = $state(false);
	back = $state<string[]>([]);
	fwd = $state<string[]>([]);
	upload_pct = $state<number | null>(null);
	confirm_delete = $state<Entry | null>(null);
	preview = $state<Entry | null>(null);
	direction = $state<1 | -1>(1);

	visible = $derived(this.show_hidden ? this.entries : this.entries.filter((e) => !e.hidden));
	sel = $derived(this.entries.find((e) => e.path === this.selected) ?? null);
	crumbs = $derived(
		this.path === '/'
			? ['/']
			: ['/', ...this.path.split('/').filter(Boolean)].map((_, i, a) => (i === 0 ? '/' : '/' + a.slice(1, i + 1).join('/'))),
	);
	folder_name = $derived(
		this.path === APPS_LOCATION
			? t('finder.applications')
			: this.path === TRASH_LOCATION
				? t('trash.title')
				: this.path === '/'
					? '/'
					: this.path.split('/').pop()!,
	);

	constructor(home: string) {
		this.path = home;
	}

	load = async (p: string) => {
		if (is_virtual(p)) {
			this.path = p;
			this.entries = [];
			this.selected = null;
			this.error = '';
			return;
		}
		this.error = '';
		// a folder seen before (or preloaded) paints at once; the listing refreshes behind it
		type Listing = { path: string; entries: Entry[] };
		const known = cached<Listing>(`fs:${p}`);
		if (known) {
			this.path = known.path;
			this.entries = known.entries;
			this.selected = null;
		}
		this.loading = !known;
		try {
			const res = (await revalidate(`fs:${p}`, data.fs(p))) as Listing;
			if (known && known.path !== this.path) return; // navigated away meanwhile
			this.path = res.path;
			this.entries = res.entries;
			if (!known) this.selected = null;
		} catch (e) {
			this.error = e instanceof ApiError ? e.message : String(e);
		} finally {
			this.loading = false;
		}
	};

	go = (p: string, push = true) => {
		if (p === this.path) return;
		if (push) {
			this.back = [...this.back, this.path];
			this.fwd = [];
		}
		this.direction = p.length >= this.path.length ? 1 : -1;
		this.load(p);
	};

	go_back = () => {
		const prev = this.back.at(-1);
		if (!prev) return;
		this.back = this.back.slice(0, -1);
		this.fwd = [this.path, ...this.fwd];
		this.direction = -1;
		this.load(prev);
	};

	go_fwd = () => {
		const next = this.fwd[0];
		if (!next) return;
		this.fwd = this.fwd.slice(1);
		this.back = [...this.back, this.path];
		this.direction = 1;
		this.load(next);
	};

	open = (e: Entry) => {
		if (e.dir) return this.go(e.path);
		// only where dpkg and apt can install it (not on Fedora, Arch, Alpine…)
		if (is_package(e.name) && available('deb_packages')) return install_path(e.path);
		this.preview = e;
	};

	new_folder = async () => {
		let name = t('finder.untitled');
		let i = 2;
		while (this.entries.some((e) => e.name === name)) name = `${t('finder.untitled')} ${i++}`;
		try {
			await post('/api/fs/op', { op: 'mkdir', path: join(this.path, name) });
			await this.load(this.path);
			this.selected = join(this.path, name);
			this.start_rename();
		} catch (e) {
			this.error = String((e as Error).message);
		}
	};

	start_rename = async () => {
		const sel = this.sel;
		if (!sel) return;
		this.renaming = sel.path;
		this.rename_value = sel.name;
		await tick();
		const input = document.querySelector<HTMLInputElement>('.finder .rename');
		input?.focus();
		const dot = sel.dir ? -1 : this.rename_value.lastIndexOf('.');
		input?.setSelectionRange(0, dot > 0 ? dot : this.rename_value.length);
	};

	commit_rename = async () => {
		const target = this.entries.find((e) => e.path === this.renaming);
		this.renaming = null;
		const name = this.rename_value.trim();
		if (!target || !name || name === target.name || name.includes('/')) return;
		try {
			await post('/api/fs/op', { op: 'rename', path: target.path, to: join(this.path, name) });
			await this.load(this.path);
			this.selected = join(this.path, name);
		} catch (e) {
			this.error = String((e as Error).message);
		}
	};

	/** ⌘⌫ / toolbar / menu: move to Trash, like macOS. Falls back to asking for
	 *  a permanent delete when the item is on another filesystem (USB stick). */
	move_to_trash = async (target: Entry) => {
		this.error = '';
		try {
			await post('/api/fs/op', { op: 'trash', path: target.path });
			await this.load(this.path);
			window.dispatchEvent(new Event('zerodesk-trash-changed'));
		} catch (e) {
			if (e instanceof ApiError && e.status === 409) this.confirm_delete = target;
			else this.error = String((e as Error).message);
		}
	};

	set_wallpaper = async (e: Entry) => {
		try {
			await use_as_wallpaper(await fetch_device_file(e.path));
		} catch (err) {
			this.error = String((err as Error).message);
		}
	};

	row_menu = (ev: MouseEvent, e: Entry) => {
		this.selected = e.path;
		show_context_menu(ev, [
			{ label: t('apps.open'), action: () => this.open(e) },
			...(e.dir ? [] : [{ label: t('finder.quick_look'), action: () => (this.preview = e) }]),
			...(!e.dir && IMAGE_EXT.test(e.name) ? [{ label: t('finder.set_wallpaper'), action: () => this.set_wallpaper(e) }] : []),
			{ label: t('finder.rename'), action: () => this.start_rename(), break_after: true },
			...(e.dir ? [] : [{ label: t('finder.download'), action: () => this.download(e), break_after: true }]),
			{ label: t('apps.move_to_trash'), action: () => this.move_to_trash(e) },
		]);
	};

	row_drag = (ev: DragEvent, e: Entry) => {
		ev.dataTransfer?.setData(FILE_MIME, e.path);
		ev.dataTransfer?.setData('text/plain', e.name);
		ev.dataTransfer!.effectAllowed = 'move';
	};

	do_delete = async () => {
		const target = this.confirm_delete;
		this.confirm_delete = null;
		if (!target) return;
		try {
			await post('/api/fs/op', { op: 'delete', path: target.path });
			await this.load(this.path);
		} catch (e) {
			this.error = String((e as Error).message);
		}
	};

	download = (e: Entry) => {
		const a = document.createElement('a');
		a.href = devpath(`/api/fs/get?download=1&path=${encodeURIComponent(e.path)}`);
		a.download = e.name;
		a.click();
	};

	/** Upload with progress (XHR, streamed to disk on the device). */
	upload = (files: File[]) => {
		if (!files.length) return;
		const fd = new FormData();
		for (const f of files) fd.append('file', f, (f as File & { webkitRelativePath?: string }).webkitRelativePath || f.name);
		const xhr = new XMLHttpRequest();
		this.upload_pct = 0;
		xhr.upload.onprogress = (e) => e.lengthComputable && (this.upload_pct = Math.round((e.loaded / e.total) * 100));
		xhr.onloadend = () => {
			this.upload_pct = null;
			if (xhr.status !== 200) this.error = xhr.responseText || `HTTP ${xhr.status}`;
			this.load(this.path);
		};
		xhr.open('POST', devpath(`/api/fs/upload?dir=${encodeURIComponent(this.path)}`));
		xhr.send(fd);
	};

	on_keydown = (e: KeyboardEvent) => {
		if (this.renaming || this.preview || installer.open || this.confirm_delete || is_virtual(this.path)) return;
		const list = this.visible;
		const idx = list.findIndex((x) => x.path === this.selected);
		const sel = this.sel;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const n = Math.max(0, Math.min(list.length - 1, idx + (e.key === 'ArrowDown' ? 1 : -1)));
			this.selected = list[n]?.path ?? null;
			document.querySelector(`.finder [data-path="${CSS.escape(this.selected ?? '')}"]`)?.scrollIntoView({ block: 'nearest' });
		} else if (e.key === 'Enter' && sel) {
			e.preventDefault();
			this.start_rename();
		} else if (e.key === ' ' && sel && !sel.dir) {
			e.preventDefault();
			this.preview = sel;
		} else if ((e.key === 'Backspace' && e.metaKey) || e.key === 'Delete') {
			if (sel) this.move_to_trash(sel);
		} else if (e.key === 'ArrowUp' && e.metaKey) {
			this.go(this.crumbs.at(-2) ?? '/');
		} else if ((e.key === 'ArrowDown' && e.metaKey) || (e.key === 'o' && e.metaKey)) {
			if (sel) this.open(sel);
		}
	};
}
