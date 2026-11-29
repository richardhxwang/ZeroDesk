<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import StoreSearch from './StoreSearch.svelte';

	// A narrow window has no sidebar: its pages are tabs under a search field.
	type Pane = 'discover' | 'categories' | 'updates';

	let {
		pane,
		query = $bindable(),
		updates,
		ongo,
		onsearch,
	}: { pane: Pane; query: string; updates: number; ongo: (p: Pane) => void; onsearch: () => void } = $props();
</script>

<div class="tabs">
	<StoreSearch bind:value={query} small oninput={onsearch} />
	<div class="seg">
		<button class:on={pane === 'discover'} onclick={() => ongo('discover')}>{t('store.discover')}</button>
		<button class:on={pane === 'categories'} onclick={() => ongo('categories')}>{t('store.categories')}</button>
		<button class:on={pane === 'updates'} onclick={() => ongo('updates')}>{t('store.updates')}{updates ? ` ${updates}` : ''}</button>
	</div>
</div>

<style>
	.tabs {
		display: flex;
		flex-direction: column;
		gap: 10px;
		margin-bottom: 8px;
	}

	.seg {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 2px;
		padding: 2px;
		border-radius: 10px;
		background: var(--zd-hover);

		button {
			height: 26px;
			min-width: 0;
			border-radius: 8px;
			font-size: 12px;
			font-weight: 500;
			color: var(--zd-text-secondary);
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;

			&.on {
				color: var(--zd-text);
				background: var(--zd-window-bg);
				box-shadow: 0 1px 3px hsla(0, 0%, 0%, 0.12);
			}
		}
	}
</style>
