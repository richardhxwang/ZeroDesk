<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import StoreSearch from './StoreSearch.svelte';
	import type { StoreDevice } from './StoreDevices.svelte';
	import StoreDevices from './StoreDevices.svelte';

	// The window's sidebar, as in Settings: the devices (when there are
	// several), search, then the Store's pages. A narrow window hides it and
	// shows the same as tabs instead.

	type Pane = 'discover' | 'categories' | 'updates';

	let {
		pane,
		query = $bindable(),
		browsing,
		updates,
		ongo,
		onsearch,
		devices = [],
		device = '',
		onpick,
	}: {
		pane: Pane;
		query: string;
		/** false while a search or an app page is shown: no page is highlighted */
		browsing: boolean;
		updates: number;
		ongo: (p: Pane) => void;
		onsearch: () => void;
		devices?: StoreDevice[];
		/** '' for this device */
		device?: string;
		onpick?: (id: string) => void;
	} = $props();
</script>

<aside class="sidebar">
	<div class="lights-band app-window-drag-handle"></div>
	{#if devices.length > 1 && onpick}
		<StoreDevices {devices} {device} {onpick} />
	{/if}
	<StoreSearch bind:value={query} oninput={onsearch} />
	<nav>
		<button class="item" class:active={pane === 'discover' && browsing} onclick={() => ongo('discover')}>
			<i class="f7-icons">star</i><span>{t('store.discover')}</span>
		</button>
		<button class="item" class:active={pane === 'categories' && browsing} onclick={() => ongo('categories')}>
			<i class="f7-icons">square_grid_2x2</i><span>{t('store.categories')}</span>
		</button>
		<button class="item" class:active={pane === 'updates' && browsing} onclick={() => ongo('updates')}>
			<i class="f7-icons">arrow_down_circle</i><span>{t('store.updates')}</span>
			{#if updates}<span class="badge">{updates}</span>{/if}
		</button>
	</nav>
</aside>

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.sidebar {
		display: flex;
		flex-direction: column;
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

	nav {
		display: flex;
		flex-direction: column;
		gap: 1px;
	}

	.item {
		display: flex;
		align-items: center;
		justify-content: flex-start;
		gap: 9px;
		height: 30px;
		padding: 0 8px;
		border-radius: 8px;
		font-size: 13px;
		color: var(--zd-text);

		i {
			width: 18px;
			font-size: 16px;
			color: var(--zd-text-secondary);
			text-align: center;
		}

		&.active {
			background: var(--zd-selected);
			font-weight: 600;
		}
	}

	.badge {
		margin-left: auto;
		min-width: 18px;
		height: 18px;
		padding: 0 5px;
		border-radius: 9px;
		font-size: 11px;
		font-weight: 600;
		line-height: 18px;
		text-align: center;
		color: #fff;
		background: var(--zd-red);
	}

	@container (max-width: 560px) {
		.sidebar {
			display: none;
		}
	}
</style>
