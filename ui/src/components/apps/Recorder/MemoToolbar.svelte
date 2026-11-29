<script lang="ts">
	import Glyph from '../common/Glyph.svelte';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { type Track } from '../Music/library.ts';

	// The memo side's toolbar: the list button (narrow window), delete and search.

	let {
		sel,
		narrow,
		query = $bindable(),
		onshowlist,
		ontrash,
	}: { sel: Track | null; narrow: boolean; query: string; onshowlist: () => void; ontrash: (it: Track) => void } = $props();
</script>

<header class="toolbar app-window-drag-handle">
	{#if narrow}
		<button class="glass-circle" aria-label={t('rec.all')} onclick={onshowlist}><Glyph name="sidebar_left" size={17} /></button>
	{/if}
	<div class="capsule">
		<button class="tb" aria-label={t('rec.delete')} disabled={!sel} onclick={() => sel && ontrash(sel)}>
			<Glyph name="trash" size={16} />
		</button>
	</div>
	<label class="search">
		<Glyph name="search" size={13} />
		<input bind:value={query} placeholder={t('rec.search')} />
	</label>
</header>

<style>
	.toolbar {
		flex: none;
		height: var(--zd-titlebar);
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 0 12px;
	}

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

	.glass-circle {
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: 50%;
		color: var(--zd-text-secondary);
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 1px 4px hsla(0, 0%, 0%, 0.08);
		backdrop-filter: blur(20px) saturate(1.6);
	}

	.tb {
		width: 32px;
		height: 28px;
		display: grid;
		place-items: center;
		border-radius: 14px;
		color: var(--zd-text-secondary);

		&:hover:not(:disabled) {
			background: var(--zd-hover);
			color: var(--zd-text);
		}

		&:disabled {
			opacity: 0.35;
		}
	}

	.search {
		display: flex;
		align-items: center;
		gap: 6px;
		width: 200px;
		min-width: 0;
		height: 36px;
		padding: 0 12px;
		border-radius: 18px;
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 1px 4px hsla(0, 0%, 0%, 0.08);
		color: var(--zd-text-tertiary);

		input {
			flex: 1;
			min-width: 0;
			border: 0;
			outline: 0;
			background: none;
			font: inherit;
			font-size: 13px;
			color: var(--zd-text);
		}
	}

	@container (max-width: 620px) {
		.search {
			width: 120px;
		}
	}

	/* narrow window (Recorder.svelte): room on the left for the traffic lights */
	:global(.memos.narrow .detail) .toolbar {
		padding-left: 92px;
		justify-content: flex-start;
	}

	:global(.memos.narrow) .search {
		margin-left: auto;
	}
</style>
