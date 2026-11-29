<script lang="ts">
	import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
	import { data } from '🍎/state/app_preload.ts';
	import { onDestroy, onMount, tick } from 'svelte';
	import { post } from '🍎/lib/api.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { apps } from '🍎/state/apps.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { type Track } from '../Music/library.ts';
	import MemoDetail from './MemoDetail.svelte';
	import MemoList from './MemoList.svelte';
	import RecordingView from './RecordingView.svelte';
	import { Recording } from './recording.svelte.ts';

	// Voice Memos for the Zero, laid out like the macOS app: recordings list on
	// the left (MemoList), the selected memo on the right (MemoDetail).
	// Recording uses the Zero's microphone (agent /api/rec/*, recording.svelte.ts)
	// into ~/Recordings, shared with the device's own Recorder app; while
	// recording the window shows only the recording view (RecordingView).
	// This component holds the library: which memos exist, which is selected,
	// renaming, trashing and the keyboard.

	// last known recordings paint at once; a refresh follows (lib/swr)
	let items = $state<Track[]>([...(cached<Track[]>('recordings') ?? [])].sort((a, b) => b.modified - a.modified));
	let selected = $state<string | null>(null);
	// narrow window: the list becomes an overlay toggled from the toolbar (Voice Memos' sidebar button)
	let memos_width = $state(800);
	const narrow = $derived(memos_width < 520);
	let show_list = $state(true);
	let query = $state('');
	let renaming = $state<string | null>(null);
	let rename_value = $state('');
	let list = $state<MemoList>();
	let detail = $state<MemoDetail>();

	const rec = new Recording();
	const live = rec.live;

	const dark = $derived(preferences.theme.scheme === 'dark');
	const sel = $derived(items.find((x) => x.path === selected) ?? null);
	const shown = $derived(query.trim() ? items.filter((x) => x.title.toLowerCase().includes(query.trim().toLowerCase())) : items);

	// ---- library ----

	async function load() {
		const list = [...((await revalidate('recordings', data.recordings)) as Track[])];
		if (!live()) return;
		items = list.sort((a, b) => b.modified - a.modified);
		if (!selected && items[0]) select(items[0]);
	}

	function select(it: Track) {
		show_list = false;
		if (selected === it.path) return;
		selected = it.path;
		detail?.show(it);
	}

	function set_duration(path: string | null, d: number) {
		items = items.map((x) => (x.path === path ? { ...x, duration: d } : x));
	}

	// ---- recording ----

	const start = () => rec.start(() => detail?.pause());

	const stop = () =>
		rec.stop(async (path) => {
			selected = null;
			await load();
			const it = items.find((x) => x.path === path);
			if (it) select(it);
		});

	// ---- list editing ----

	async function begin_rename(it: Track) {
		renaming = it.path;
		rename_value = it.title;
		await tick();
		list?.select_rename();
	}

	async function commit_rename() {
		const it = items.find((x) => x.path === renaming);
		renaming = null;
		const name = rename_value.trim();
		if (!it || !name || name === it.title) return;
		const to = it.path.slice(0, it.path.lastIndexOf('/') + 1) + name + '.' + it.ext;
		try {
			await post('/api/fs/op', { op: 'rename', path: it.path, to });
			if (selected === it.path) selected = to;
			await load();
		} catch (e) {
			rec.error = (e as Error).message;
		}
	}

	async function trash(it: Track) {
		const i = items.findIndex((x) => x.path === it.path);
		if (selected === it.path) {
			detail?.clear();
			selected = null;
		}
		await post('/api/fs/op', { op: 'trash', path: it.path });
		window.dispatchEvent(new CustomEvent('zerodesk-trash-changed'));
		if (!live()) return;
		await load();
		if (!live()) return;
		const next = items[Math.min(i, items.length - 1)];
		if (next && !selected) select(next);
	}

	function on_key(e: KeyboardEvent) {
		if ((e.target as HTMLElement).closest('input')) return;
		if (rec.status.recording) {
			if (e.key === ' ') {
				e.preventDefault();
				rec.set_paused(!rec.status.paused);
			}
			return;
		}
		const i = shown.findIndex((x) => x.path === selected);
		if (e.key === ' ') {
			e.preventDefault();
			detail?.toggle();
		} else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const n = shown[Math.max(0, Math.min(shown.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))];
			if (n) select(n);
		} else if (e.key === 'Enter' && sel) {
			begin_rename(sel);
		} else if ((e.key === 'Backspace' || e.key === 'Delete') && e.metaKey && sel) {
			trash(sel);
		} else if (e.key === 'ArrowRight' && sel) {
			detail?.skip(15);
		} else if (e.key === 'ArrowLeft' && sel) {
			detail?.skip(-15);
		}
	}

	// MemoDetail has built its player by now (children mount first)
	onMount(async () => {
		if (!selected && items[0]) select(items[0]);
		await rec.refresh_status();
		if (!live()) return;
		if (rec.status.recording) rec.start_poll();
		await load();
	});
	onDestroy(() => rec.dispose());

	// pick up recordings made on the Zero itself when the window comes back to front
	$effect(() => {
		if (apps.active === 'recorder' && !rec.status.recording) load();
	});
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="memos" class:narrow class:show-list={show_list} tabindex="0" role="application" aria-label={t('app.recorder')} onkeydown={on_key} bind:clientWidth={memos_width}>
	<MemoList bind:this={list} {shown} {selected} bind:renaming bind:rename_value onselect={select} onrename={begin_rename} oncommit={commit_rename} onrecord={start} />

	<MemoDetail
		bind:this={detail}
		{sel}
		{selected}
		{narrow}
		bind:query
		{live}
		onshowlist={() => (show_list = true)}
		ontrash={trash}
		onduration={set_duration}
	/>

	{#if rec.status.recording}
		<RecordingView {rec} {dark} onstop={stop} />
	{/if}

	{#if rec.error}<p class="error">{rec.error}</p>{/if}
</div>

<style>
	.memos {
		position: relative;
		display: grid;
		grid-template-columns: 300px minmax(0, 1fr);
		height: 100%;
		min-height: 0;
		outline: none;
		background: var(--zd-window-bg);
	}

	@container (max-width: 620px) {
		.memos {
			grid-template-columns: 170px minmax(0, 1fr);
		}
	}

	/* the list (MemoList) and toolbar (MemoDetail) restyle themselves under .memos.narrow */
	.memos.narrow {
		grid-template-columns: minmax(0, 1fr);
	}

	.error {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 72px;
		z-index: 3;
		text-align: center;
		font-size: 12px;
		color: var(--zd-red);
	}
</style>
