<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';

	// The search field: in the sidebar, and above the page tabs in a narrow window.
	let { value = $bindable(), small = false, oninput }: { value: string; small?: boolean; oninput: () => void } = $props();
</script>

<label class={['search', small && 'small']}>
	<i class="f7-icons">search</i>
	<input bind:value placeholder={t('store.search')} {oninput} />
</label>

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.search {
		flex: none;
		display: flex;
		align-items: center;
		gap: 6px;
		height: 28px;
		padding: 0 10px;
		margin-bottom: 10px;
		border-radius: 14px;
		background: var(--zd-hover);
		color: var(--zd-text-tertiary);
		font-size: 13px;

		input {
			flex: 1;
			min-width: 0;
			border: 0;
			outline: 0;
			background: none;
			font: inherit;
			color: var(--zd-text);
		}
	}
</style>
