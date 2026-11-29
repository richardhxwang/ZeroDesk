<script lang="ts">
	import Glyph from '../common/Glyph.svelte';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import { APPS_LOCATION } from '🍎/state/finder_nav.svelte.ts';
	import type { FinderState } from './finder_state.svelte.ts';

	let { f, home }: { f: FinderState; home: string } = $props();

	const PLACE_GLYPH: Record<string, string> = {
		apps: 'square_grid_2x2',
		home: 'house',
		desk: 'desktopcomputer',
		doc: 'doc',
		down: 'arrow_down_circle',
		pic: 'photo',
		music: 'music_note',
	};
	const places: { key: MsgKey; path: string; icon: 'apps' | 'home' | 'desk' | 'doc' | 'down' | 'pic' | 'music' }[] = $derived([
		{ key: 'finder.applications', path: APPS_LOCATION, icon: 'apps' },
		{ key: 'finder.home', path: home, icon: 'home' },
		{ key: 'finder.desktop', path: `${home}/Desktop`, icon: 'desk' },
		{ key: 'finder.documents', path: `${home}/Documents`, icon: 'doc' },
		{ key: 'finder.downloads', path: `${home}/Downloads`, icon: 'down' },
		{ key: 'finder.pictures', path: `${home}/Pictures`, icon: 'pic' },
		{ key: 'finder.music', path: `${home}/Music`, icon: 'music' },
	]);
	const devices: { key: MsgKey; path: string }[] = [
		{ key: 'finder.root', path: '/' },
		{ key: 'finder.usb', path: '/media' },
	];
</script>

<aside class="sidebar">
	<div class="sidebar-pad app-window-drag-handle"></div>
	<p class="section">{t('finder.favorites')}</p>
	{#each places as p}
		<button class="place" class:active={f.path === p.path} onclick={() => f.go(p.path)}>
			<Glyph name={PLACE_GLYPH[p.icon] ?? 'folder'} size={15} />
			<span>{t(p.key)}</span>
		</button>
	{/each}
	<p class="section">{t('finder.device')}</p>
	{#each devices as d}
		<button class="place" class:active={f.path === d.path} onclick={() => f.go(d.path)}>
			<!-- framework7-icons has no drive glyph -->
			<svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true">
				<rect x="2.8" y="5.5" width="14.4" height="9" rx="2" fill="none" stroke="currentColor" stroke-width="1.4" />
				<circle cx="14" cy="10" r="1" fill="currentColor" />
			</svg>
			<span>{t(d.key)}</span>
		</button>
	{/each}
</aside>

<style>
	.sidebar {
		display: flex;
		flex-direction: column;
		gap: 1px;
		padding: 0 10px 12px;
		background: var(--zd-sidebar-bg);
		backdrop-filter: blur(30px);
		box-shadow: inset -0.5px 0 0 var(--zd-hairline-strong);
		overflow-y: auto;
	}

	/* narrow window: no sidebar (Finder.svelte sets .narrow) */
	:global(.finder.narrow) .sidebar {
		display: none;
	}

	.sidebar-pad {
		height: var(--zd-titlebar);
		flex: none;
	}

	.section {
		margin: 12px 8px 4px;
		font-size: 11px;
		font-weight: 600;
		color: var(--zd-text-tertiary);
	}

	.place {
		justify-content: flex-start;
		gap: 8px;
		height: 28px;
		padding: 0 8px;
		border-radius: var(--zd-radius-control);
		font-size: 13px;
		color: var(--zd-text);
		transition: background-color 120ms ease;

		svg {
			color: var(--zd-text-secondary);
			flex: none;
		}

		span {
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		&:hover {
			background: var(--zd-hover);
		}

		&.active {
			background: var(--zd-selected);
		}
	}
</style>
