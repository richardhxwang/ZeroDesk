<script lang="ts">
	import Glyph from '../common/Glyph.svelte';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { fmt_cs, type Recording } from './recording.svelte.ts';

	// While recording the window shows only this view: a live waveform under a
	// red playhead, the elapsed time, pause/resume and Done.

	let { rec, dark, onstop }: { rec: Recording; dark: boolean; onstop: () => void } = $props();

	// live waveform while recording: device levels arrive 20 per second; the
	// red playhead stays in the middle and the waveform moves left under it
	const RATE = 20;
	const STEP = 5; // px per level -> 100 px per second
	let live_el = $state<HTMLCanvasElement>();
	let raf = 0;

	function draw_live() {
		const c = live_el;
		if (!c) return;
		const status = rec.status;
		const dpr = devicePixelRatio || 1;
		const w = c.clientWidth;
		const h = c.clientHeight;
		if (c.width !== Math.round(w * dpr)) c.width = Math.round(w * dpr);
		if (c.height !== Math.round(h * dpr)) c.height = Math.round(h * dpr);
		const ctx = c.getContext('2d')!;
		ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
		ctx.clearRect(0, 0, w, h);

		const ruler = 20;
		const band = h - ruler;
		const head = Math.round(w / 2);
		// smooth between status polls
		const drift = status.paused ? 0 : Math.min(0.25, (performance.now() - rec.status_at) / 1000);
		const now = (status.elapsed ?? 0) + drift;
		const shift = drift * RATE * STEP;
		const ink = dark ? 'hsla(0,0%,100%,' : 'hsla(0,0%,0%,';

		ctx.fillStyle = ink + '0.05)';
		ctx.fillRect(0, 0, w, band);

		const levels = status.levels ?? [];
		ctx.fillStyle = '#ff3b30';
		for (let i = levels.length - 1, k = 0; i >= 0; i--, k++) {
			const x = head - k * STEP - 3 - shift;
			if (x < -STEP) break;
			const bh = Math.max(2, levels[i] * (band - 24));
			ctx.beginPath();
			ctx.roundRect(x, (band - bh) / 2, 2, bh, 1);
			ctx.fill();
		}

		// ruler: past on the left, the future greyed on the right
		ctx.font = '10px -apple-system, system-ui, sans-serif';
		ctx.textBaseline = 'middle';
		const px_s = RATE * STEP;
		const first = Math.floor(now - head / px_s) - 1;
		const last = Math.ceil(now + (w - head) / px_s) + 1;
		for (let q = first * 2; q <= last * 2; q++) {
			const s = q / 2;
			if (s < 0) continue;
			const x = head + (s - now) * px_s;
			ctx.fillStyle = ink + (s <= now ? '0.45)' : '0.2)');
			ctx.fillRect(Math.round(x), band + 2, 1, q % 2 ? 3 : 6);
			if (q % 2 === 0) ctx.fillText(`${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`, x + 3, band + 12);
		}

		// playhead with a dot at each end
		ctx.fillStyle = '#ff3b30';
		ctx.fillRect(head - 1, 4, 2, band - 8);
		for (const y of [4, band - 4]) {
			ctx.beginPath();
			ctx.arc(head, y, 3.5, 0, Math.PI * 2);
			ctx.fill();
		}
	}

	// the frame loop ends with this view (its effect cleanup), i.e. when recording stops or the window goes
	$effect(() => {
		if (!rec.status.recording || !live_el) return;
		const loop = () => {
			draw_live();
			raf = requestAnimationFrame(loop);
		};
		raf = requestAnimationFrame(loop);
		return () => cancelAnimationFrame(raf);
	});
</script>

<div class="rec-view">
	<header class="rec-head app-window-drag-handle">
		<p class="memo-title">{t('rec.new')}</p>
		<p class="memo-sub">{t('rec.mic')}</p>
	</header>
	<canvas class="live" bind:this={live_el} aria-hidden="true"></canvas>
	<p class="timer tnum">{fmt_cs(rec.status.elapsed ?? 0)}</p>
	<footer class="rec-foot">
		<button class="capsule pause" aria-label={rec.status.paused ? t('rec.resume') : t('rec.pause')} onclick={() => rec.set_paused(!rec.status.paused)}>
			{#if rec.status.paused}
				<span class="resume">{t('rec.resume')}</span>
			{:else}
				<Glyph name="pause_fill" size={17} />
			{/if}
		</button>
		<button class="done" onclick={onstop}>{t('rec.done')}</button>
	</footer>
</div>

<style>
	/* the same capsule, title and timer looks as the memo view (MemoDetail.svelte) */
	.capsule {
		display: flex;
		align-items: center;
		height: 36px;
		padding: 0 4px;
		border-radius: 18px;
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 1px 4px hsla(0, 0%, 0%, 0.08);
		backdrop-filter: blur(20px) saturate(1.6);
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

	/* ---- recording: the whole window ---- */

	.rec-view {
		position: absolute;
		inset: 0;
		z-index: 2;
		display: flex;
		flex-direction: column;
		align-items: center;
		background: var(--zd-window-bg);
		animation: rec-in 220ms ease-out;
	}

	@keyframes rec-in {
		from {
			opacity: 0;
		}
	}

	.rec-head {
		flex: none;
		width: 100%;
		height: calc(var(--zd-titlebar) + 18px);
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: flex-end;
		padding-bottom: 12px;
	}

	.live {
		flex: 1;
		width: 100%;
		min-height: 140px;
		max-height: 300px;
	}

	.rec-view .timer {
		margin-top: 18px;
	}

	.rec-foot {
		flex: 1;
		width: 100%;
		display: flex;
		align-items: flex-end;
		justify-content: space-between;
		padding: 0 16px 16px;
	}

	.pause {
		min-width: 52px;
		justify-content: center;
		padding: 0 16px;
		color: var(--zd-red);
	}

	.resume {
		font-size: 12px;
		font-weight: 600;
		letter-spacing: 0.4px;
		text-transform: uppercase;
	}

	.done {
		height: 36px;
		padding: 0 18px;
		border-radius: 18px;
		background: hsla(0, 0%, 50%, 0.14);
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
		font-size: 13px;
		font-weight: 500;
		color: var(--zd-text);
	}
</style>
