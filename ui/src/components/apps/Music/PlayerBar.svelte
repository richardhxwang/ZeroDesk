<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { fmt_time } from './library.ts';
	import MusicGlyph from './MusicGlyph.svelte';
	import type { MusicState } from './music_state.svelte.ts';

	// the player: a floating glass capsule, as in Music on macOS 26/27
	let { m }: { m: MusicState } = $props();
</script>

<div class="player">
	<div class="transport">
		<button class="pb" class:on={m.shuffle} aria-label="Shuffle" aria-pressed={m.shuffle} onclick={() => (m.shuffle = !m.shuffle)}><MusicGlyph name="shuffle" size={17} /></button>
		<button class="pb" aria-label="Previous" disabled={!m.current} onclick={() => m.step(-1)}><MusicGlyph name="prev" size={20} /></button>
		<button class="pb big" aria-label={m.playing ? 'Pause' : 'Play'} disabled={!m.shown.length && !m.current} onclick={m.toggle}>
			<MusicGlyph name={m.playing ? 'pause' : 'play'} size={24} />
		</button>
		<button class="pb" aria-label="Next" disabled={!m.current} onclick={() => m.step(1)}><MusicGlyph name="next" size={20} /></button>
		<button
			class="pb"
			class:on={m.repeat !== 'off'}
			aria-label="Repeat"
			onclick={() => (m.repeat = m.repeat === 'off' ? 'all' : m.repeat === 'all' ? 'one' : 'off')}
		>
			<MusicGlyph name="repeat" size={17} />
			{#if m.repeat === 'one'}<i class="one">1</i>{/if}
		</button>
	</div>

	<div class="lcd">
		{#if m.current}
			<span class="art" aria-hidden="true"><MusicGlyph name="note" size={16} /></span>
			<div class="lcd-body">
				<span class="lcd-title">{m.current.title}</span>
				<input
					class="scrub"
					type="range"
					min="0"
					max={m.duration || 0}
					step="0.1"
					value={m.position}
					style:--p="{m.duration ? (m.position / m.duration) * 100 : 0}%"
					onpointerdown={() => (m.scrubbing = true)}
					oninput={m.seek_input}
					onchange={m.seek_commit}
					aria-label="Position"
				/>
				<span class="times tnum"><span>{fmt_time(m.position)}</span><span>-{fmt_time(Math.max(0, m.duration - m.position))}</span></span>
			</div>
		{:else}
			<span class="idle" aria-hidden="true"><MusicGlyph name="note" size={22} /></span>
		{/if}
	</div>

	<div class="vol">
		<MusicGlyph name="volume" size={18} />
		<input
			type="range"
			min="0"
			max="1"
			step="0.01"
			bind:value={m.volume}
			oninput={() => (m.audio.volume = m.volume)}
			style:--p="{m.volume * 100}%"
			aria-label={t('piano.volume')}
		/>
	</div>
</div>

<style>
	.player {
		position: absolute;
		left: 20px;
		right: 20px;
		bottom: 16px;
		z-index: 2;
		height: 54px;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) 150px;
		align-items: center;
		gap: 16px;
		padding: 0 18px 0 12px;
		border-radius: 27px;
		background: var(--zd-glass);
		backdrop-filter: blur(30px) saturate(1.8);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 0 0 0.5px var(--zd-hairline),
			0 6px 20px hsla(0, 0%, 0%, 0.1);
	}

	.transport {
		display: flex;
		align-items: center;
		gap: 2px;
	}

	.pb {
		position: relative;
		width: 34px;
		height: 34px;
		border-radius: 50%;
		color: var(--zd-text-secondary);
		transition:
			background-color 120ms ease,
			transform 160ms var(--zd-spring);

		&.big {
			width: 40px;
			height: 40px;
			color: var(--zd-text);
		}

		&.on {
			color: var(--tint);
		}

		&:hover:not(:disabled) {
			background: var(--zd-hover);
		}

		&:active:not(:disabled) {
			transform: scale(0.88);
		}

		&:disabled {
			color: var(--zd-text-tertiary);
		}

		.one {
			position: absolute;
			right: 4px;
			bottom: 5px;
			font-size: 8px;
			font-style: normal;
			font-weight: 700;
		}
	}

	.lcd {
		min-width: 0;
		height: 42px;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 10px;
	}

	.idle {
		color: var(--zd-text-tertiary);
	}

	.art {
		width: 38px;
		height: 38px;
		flex: none;
		display: grid;
		place-items: center;
		border-radius: 8px;
		background: linear-gradient(#ff6b81, var(--tint));
		color: #fff;
	}

	.lcd-body {
		flex: 1;
		min-width: 0;
		max-width: 380px;
		display: grid;
		grid-template-columns: 1fr;
		row-gap: 2px;
	}

	.lcd-title {
		font-size: 12px;
		font-weight: 600;
		text-align: center;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.times {
		display: flex;
		justify-content: space-between;
		font-size: 9px;
		color: var(--zd-text-tertiary);
	}

	.tnum {
		font-variant-numeric: tabular-nums;
	}

	input[type='range'] {
		appearance: none;
		height: 3px;
		border-radius: 2px;
		background: linear-gradient(to right, var(--zd-text-secondary) var(--p), var(--zd-hairline-strong) var(--p));
		cursor: pointer;

		&::-webkit-slider-thumb {
			appearance: none;
			width: 10px;
			height: 10px;
			border-radius: 50%;
			background: #fff;
			box-shadow: 0 0.5px 2px hsla(0, 0%, 0%, 0.35);
			opacity: 0;
			transition: opacity 120ms ease;
		}

		&:hover::-webkit-slider-thumb,
		&:active::-webkit-slider-thumb {
			opacity: 1;
		}
	}

	.vol {
		display: flex;
		align-items: center;
		gap: 10px;
		color: var(--zd-text-secondary);

		input {
			flex: 1;
			min-width: 0;
		}
	}

	@container (max-width: 640px) {
		.vol,
		.pb:first-child,
		.transport .pb:last-child {
			display: none;
		}

		.player {
			grid-template-columns: auto minmax(0, 1fr);
			left: 12px;
			right: 12px;
		}
	}
</style>
