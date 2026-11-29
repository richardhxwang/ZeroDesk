<script lang="ts">
	import { here } from '🍎/state/devices.svelte.ts';
	import { icon_url } from '🍎/lib/icons.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import MusicGlyph from './MusicGlyph.svelte';
	import type { MusicState } from './music_state.svelte.ts';

	let { m, on_search }: { m: MusicState; on_search: () => void } = $props();
</script>

<aside class="sidebar">
	<div class="lights-band app-window-drag-handle"></div>
	<button class="item" onclick={on_search}>
		<span class="ic"><MusicGlyph name="search" /></span><span>{t('music.search')}</span>
	</button>
	<p class="section">{t('music.library')}</p>
	<button class="item" class:active={m.view === 'recent'} onclick={() => (m.view = 'recent')}>
		<span class="ic"><MusicGlyph name="clock" /></span><span>{t('music.recent')}</span>
	</button>
	<button class="item" class:active={m.view === 'songs'} onclick={() => (m.view = 'songs')}>
		<span class="ic"><MusicGlyph name="note" /></span><span>{t('music.songs')}</span>
	</button>
	<span class="grow"></span>
	<div class="source">
		<img src={icon_url('cardputer-light')} alt="" width="32" height="32" />
		<span class="source-text"><b>{here().name}</b><small>~/Music</small></span>
	</div>
</aside>

<style>
	/* floating sidebar, concentric with the window corner */
	.sidebar {
		display: flex;
		flex-direction: column;
		gap: 2px;
		margin: var(--zd-sidebar-inset);
		margin-right: 0;
		padding: 0 10px 10px;
		border-radius: var(--zd-radius-sidebar);
		background: var(--zd-sidebar-bg);
		backdrop-filter: blur(30px) saturate(1.4);
		box-shadow: 0 0 0 0.5px var(--zd-hairline);
		min-height: 0;
	}

	.lights-band {
		height: calc(var(--zd-titlebar) - var(--zd-sidebar-inset));
		flex: none;
	}

	.item {
		justify-content: flex-start;
		gap: 10px;
		height: 32px;
		padding: 0 10px;
		border-radius: 10px;
		font-size: 13px;
		color: var(--zd-text);
		transition: background-color 120ms ease;

		.ic {
			display: grid;
			place-items: center;
			width: 20px;
			color: var(--zd-text-secondary);
		}

		&:hover {
			background: var(--zd-hover);
		}

		&.active {
			background: var(--zd-selected);
			color: var(--tint);
			font-weight: 600;

			.ic {
				color: var(--tint);
			}
		}
	}

	.section {
		margin: 14px 10px 4px;
		font-size: 11px;
		font-weight: 600;
		color: var(--zd-text-tertiary);
	}

	.grow {
		flex: 1;
	}

	.source {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 6px 4px 0;

		img {
			flex: none;
		}
	}

	.source-text {
		display: flex;
		flex-direction: column;
		min-width: 0;
		font-size: 12px;
		line-height: 1.3;

		b {
			font-weight: 600;
		}

		small {
			font-size: 11px;
			color: var(--zd-text-secondary);
		}
	}

	@container (max-width: 640px) {
		.sidebar {
			display: none;
		}
	}
</style>
