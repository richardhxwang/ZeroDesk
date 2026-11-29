<script lang="ts">
	import { devpath } from '🍎/lib/base.ts';
	import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
	import { data } from '🍎/state/app_preload.ts';
	import Glyph from '../common/Glyph.svelte';
	import { onDestroy, onMount } from 'svelte';
	import WaveSurfer from 'wavesurfer.js';
	import TimelinePlugin from 'wavesurfer.js/dist/plugins/timeline.js';
	import MinimapPlugin from 'wavesurfer.js/dist/plugins/minimap.js';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { locale_of, preferences } from '🍎/state/preferences.svelte.ts';
	import { fmt_time, type Track } from '../Music/library.ts';
	import { fmt_cs } from './recording.svelte.ts';
	import MemoToolbar from './MemoToolbar.svelte';

	// The selected memo on the right: a grey band with a scrolling waveform
	// under a playhead, a time ruler, an overview strip, a big timer and the
	// transport capsule. Waveform, ruler and overview are wavesurfer.js with
	// its Timeline and Minimap plugins, under the toolbar (MemoToolbar).

	type Peaks = { duration: number; peaks: number[] };

	let {
		sel,
		selected,
		narrow,
		query = $bindable(),
		live,
		onshowlist,
		ontrash,
		onduration,
	}: {
		sel: Track | null;
		selected: string | null;
		narrow: boolean;
		query: string;
		/** false once the window has closed: late replies then do nothing */
		live: () => boolean;
		onshowlist: () => void;
		ontrash: (it: Track) => void;
		/** the player found the real length of the recording at `path` */
		onduration: (path: string | null, d: number) => void;
	} = $props();

	let band_el = $state<HTMLElement>();
	let ruler_el = $state<HTMLElement>();
	let overview_el = $state<HTMLElement>();
	let ws: WaveSurfer | null = null;
	let playing = $state(false);
	let position = $state(0);
	let duration = $state(0);

	const dark = $derived(preferences.theme.scheme === 'dark');
	const full_fmt = $derived(new Intl.DateTimeFormat(locale_of(preferences.lang), { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }));

	const src = (p: string) => devpath(`/api/fs/get?path=${encodeURIComponent(p)}`);

	/** a memo was selected: start at its beginning */
	export function show(it: Track) {
		position = 0;
		duration = it.duration ?? 0;
		load_wave(it.path);
	}

	/** the shown memo went away (trashed) */
	export function clear() {
		ws?.empty();
		position = duration = 0;
	}

	export function pause() {
		ws?.pause();
	}

	// long recordings: the Zero computes the peaks, the audio streams
	async function load_wave(path: string) {
		if (!ws) return;
		try {
			// a finished recording never changes: peaks seen before (or preloaded) draw at once
			const key = `peaks:${path}`;
			const r = cached<Peaks>(key) ?? ((await revalidate(key, data.peaks(path))) as Peaks);
			if (!live() || selected !== path || !ws) return;
			await ws.load(src(path), [r.peaks], r.duration);
		} catch {
			if (live() && selected === path) ws?.load(src(path)).catch(() => {});
		}
	}

	// ---- waveform (wavesurfer.js) ----

	function colors() {
		return dark
			? { wave: 'hsla(0,0%,100%,0.42)', progress: 'hsla(0,0%,100%,0.92)', ruler: 'hsla(0,0%,100%,0.5)', overlay: 'hsla(0,0%,100%,0.14)' }
			: { wave: 'hsla(0,0%,0%,0.32)', progress: 'hsla(0,0%,0%,0.86)', ruler: 'hsla(0,0%,0%,0.45)', overlay: 'hsla(0,0%,0%,0.08)' };
	}

	function build() {
		if (!band_el || !ruler_el || !overview_el) return;
		const was = ws?.getCurrentTime() ?? 0;
		ws?.destroy();
		ruler_el.replaceChildren();
		overview_el.replaceChildren();
		const c = colors();
		const accent = getComputedStyle(band_el).getPropertyValue('--system-color-primary').trim() || '#0a84ff';
		ws = WaveSurfer.create({
			container: band_el,
			height: 'auto',
			waveColor: c.wave,
			progressColor: c.progress,
			cursorColor: accent,
			cursorWidth: 2,
			barWidth: 2,
			barGap: 2,
			barRadius: 1,
			barMinHeight: 1,
			normalize: true,
			minPxPerSec: 60,
			fillParent: true,
			autoScroll: true,
			autoCenter: true,
			hideScrollbar: true,
			dragToSeek: true,
			plugins: [
				TimelinePlugin.create({
					container: ruler_el,
					height: 18,
					timeInterval: 0.5,
					primaryLabelInterval: 1,
					secondaryLabelOpacity: 0,
					formatTimeCallback: (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`,
					style: { color: c.ruler, fontSize: '10px', fontVariantNumeric: 'tabular-nums' },
				}),
				MinimapPlugin.create({
					container: overview_el,
					height: 30,
					waveColor: c.wave,
					progressColor: c.progress,
					cursorColor: accent,
					cursorWidth: 2,
					barWidth: 1,
					barGap: 1,
					normalize: true,
					overlayColor: c.overlay,
					dragToSeek: true,
				}),
			],
		});
		ws.on('play', () => (playing = true));
		ws.on('pause', () => (playing = false));
		ws.on('finish', () => (playing = false));
		ws.on('timeupdate', (s) => (position = s));
		ws.on('ready', (d) => {
			duration = d;
			if (was && was < d) ws?.setTime(was);
			onduration(selected, d);
		});
		if (selected) load_wave(selected);
	}

	// rebuild with the right colours when the appearance changes
	let built_dark: boolean | null = null;
	$effect(() => {
		const d = dark;
		if (built_dark === null || built_dark === d || !band_el) return;
		built_dark = d;
		build();
	});

	export function toggle() {
		if (!sel || !ws) return;
		ws.playPause();
	}

	export function skip(d: number) {
		if (!ws) return;
		ws.setTime(Math.max(0, Math.min(duration, ws.getCurrentTime() + d)));
	}

	// mounted before Recorder.svelte's onMount, which then selects the first memo
	onMount(() => {
		built_dark = dark;
		build();
	});
	onDestroy(() => ws?.destroy());
</script>

<section class="detail">
	<MemoToolbar {sel} {narrow} bind:query {onshowlist} {ontrash} />

	<div class="memo" class:hidden={!sel}>
		<div class="memo-head">
			<p class="memo-title">{sel?.title ?? ''}</p>
			<p class="memo-sub tnum">{sel ? `${full_fmt.format(sel.modified)} · ${fmt_time(duration || sel.duration || 0)}` : ''}</p>
		</div>
		<div class="band" bind:this={band_el}></div>
		<div class="ruler" bind:this={ruler_el}></div>
		<div class="overview" bind:this={overview_el}></div>
		<p class="timer tnum">{fmt_cs(position)}</p>
		<div class="transport">
			<button class="tc" aria-label="-15s" onclick={() => skip(-15)}>
				<Glyph name="gobackward_15" size={22} />
			</button>
			<button class="tc" aria-label={playing ? 'Pause' : 'Play'} onclick={toggle}>
				{#if playing}
					<Glyph name="pause_fill" size={22} />
				{:else}
					<Glyph name="play_fill" size={22} />
				{/if}
			</button>
			<button class="tc" aria-label="+15s" onclick={() => skip(15)}>
				<Glyph name="goforward_15" size={22} />
			</button>
		</div>
	</div>
	{#if !sel}
		<div class="none">
			<Glyph name="waveform" size={88} />
			<p>{t('rec.none')}</p>
		</div>
	{/if}
</section>

<style>
	.detail {
		position: relative;
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
	}

	.memo {
		flex: 1;
		min-height: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		padding-bottom: 20px;

		&.hidden {
			visibility: hidden;
		}
	}

	.memo-head {
		flex: none;
		text-align: center;
		padding: 2px 24px 14px;
		max-width: 100%;
	}

	.memo-title {
		font-size: 13px;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.memo-sub {
		margin-top: 2px;
		font-size: 11px;
		color: var(--zd-text-secondary);
	}

	.band {
		flex: 1;
		width: 100%;
		min-height: 120px;
		max-height: 260px;
		background: hsla(0, 0%, 50%, 0.08);

		/* playhead: a dot at each end, like Voice Memos */
		& :global(div::part(cursor)) {
			overflow: visible;
		}

		& :global(div::part(cursor)::before),
		& :global(div::part(cursor)::after) {
			content: '';
			position: absolute;
			left: 50%;
			width: 7px;
			height: 7px;
			margin-left: -3.5px;
			border-radius: 50%;
			background: inherit;
		}

		& :global(div::part(cursor)::before) {
			top: 0;
		}

		& :global(div::part(cursor)::after) {
			bottom: 0;
		}
	}

	.ruler {
		flex: none;
		width: 100%;
		height: 18px;
		overflow: hidden;
	}

	.overview {
		flex: none;
		width: calc(100% - 48px);
		margin-top: 14px;
		border-radius: 6px;
		overflow: hidden;
	}

	.timer {
		flex: none;
		margin-top: 16px;
		font-size: 28px;
		font-weight: 700;
		letter-spacing: -0.3px;
	}

	.tnum {
		font-variant-numeric: tabular-nums;
	}

	.transport {
		flex: none;
		display: flex;
		align-items: center;
		gap: 4px;
		margin-top: 14px;
		height: 48px;
		padding: 0 8px;
		border-radius: 24px;
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 2px 10px hsla(0, 0%, 0%, 0.1);
		backdrop-filter: blur(20px) saturate(1.6);
	}

	.tc {
		width: 44px;
		height: 36px;
		display: grid;
		place-items: center;
		border-radius: 18px;
		color: var(--zd-text);
		transition: transform 140ms var(--zd-spring);

		&:hover {
			background: var(--zd-hover);
		}

		&:active {
			transform: scale(0.9);
		}
	}

	.none {
		position: absolute;
		inset: var(--zd-titlebar) 0 0 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 14px;
		color: var(--zd-text-tertiary);

		p {
			font-size: 22px;
			font-weight: 700;
		}
	}
</style>
