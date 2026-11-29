<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { store_state, type StoreApp } from '🍎/state/appstore.svelte.ts';
	import StoreRow from './StoreRow.svelte';
	import { CATS, cat_name, primary, summary, title } from './catalog.ts';

	// Every page that lists apps: search results, Discover (new, recently
	// updated, all), a "See All" list, Categories and one category, Updates.

	type Pane = 'discover' | 'categories' | 'updates';

	let {
		pane,
		category,
		section,
		query,
		updates,
		onshow,
		onseeall,
		oncategory,
	}: {
		pane: Pane;
		category: string | null;
		section: 'new' | 'updated' | null;
		query: string;
		updates: StoreApp[];
		onshow: (a: StoreApp) => void;
		onseeall: (s: 'new' | 'updated') => void;
		oncategory: (c: string) => void;
	} = $props();

	const apps = $derived(store_state.apps);
	const categories = $derived(
		[...new Set(apps.map(primary))].sort((a, b) => (a === 'Other' ? 1 : b === 'Other' ? -1 : a.localeCompare(b))),
	);
	const by_date = (k: 'published_at' | 'updated_at') => [...apps].sort((a, b) => b[k].localeCompare(a[k]));
	const newest = $derived(by_date('published_at'));
	const latest = $derived(by_date('updated_at'));
	const fresh = $derived(newest.slice(0, 6));
	const updated = $derived(latest.filter((a) => !fresh.includes(a)).slice(0, 6));
	const alpha = $derived([...apps].sort((a, b) => title(a).localeCompare(title(b))));
	const results = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return [];
		return alpha.filter((a) => [title(a), summary(a), a.author, a.package, ...a.categories].some((s) => s?.toLowerCase().includes(q)));
	});
</script>

{#snippet row(a: StoreApp)}
	<StoreRow app={a} {onshow} />
{/snippet}

{#if query.trim()}
	{#if results.length}
		<div class="grid">{#each results as a (a.id)}{@render row(a)}{/each}</div>
	{:else if store_state.loaded}
		<p class="empty">{t('store.no_results')}</p>
	{/if}
{:else if !store_state.loaded}
	<div class="grid" aria-busy="true">
		{#each Array(9) as _, i (i)}
			<StoreRow />
		{/each}
	</div>
{:else if section}
	<div class="grid">{#each (section === 'new' ? newest : latest) as a (a.id)}{@render row(a)}{/each}</div>
{:else if pane === 'discover'}
	<div class="section">
		<h3>{t('store.new')}</h3>
		<button class="see-all" onclick={() => onseeall('new')}>{t('store.see_all')}</button>
	</div>
	<div class="grid">{#each fresh as a (a.id)}{@render row(a)}{/each}</div>
	<div class="section">
		<h3>{t('store.recently_updated')}</h3>
		<button class="see-all" onclick={() => onseeall('updated')}>{t('store.see_all')}</button>
	</div>
	<div class="grid">{#each updated as a (a.id)}{@render row(a)}{/each}</div>
	<h3>{t('store.all_apps', { n: apps.length })}</h3>
	<div class="grid">{#each alpha as a (a.id)}{@render row(a)}{/each}</div>
{:else if pane === 'categories' && !category}
	<div class="cats">
		{#each categories as c (c)}
			<button class="cat" onclick={() => oncategory(c)}>
				<span class="cat-icon" style:--tint={CATS[c]?.[2] ?? '#8e8e93'}><i class="f7-icons">{CATS[c]?.[1] ?? 'app'}</i></span>
				<span class="text"><b>{cat_name(c)}</b><small>{t('store.n_apps', { n: apps.filter((a) => primary(a) === c).length })}</small></span>
			</button>
		{/each}
	</div>
{:else if pane === 'categories' && category}
	<div class="grid">{#each alpha.filter((a) => primary(a) === category) as a (a.id)}{@render row(a)}{/each}</div>
{:else if pane === 'updates'}
	{#if updates.length}
		<div class="list">
			{#each updates as a (a.id)}
				<StoreRow app={a} update {onshow} />
			{/each}
		</div>
	{:else}
		<p class="empty">{t('store.up_to_date')}</p>
	{/if}
{/if}

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	h3 {
		margin: 22px 0 10px;
		font-size: 17px;
		font-weight: 700;

		&:first-child {
			margin-top: 4px;
		}
	}

	.section {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 12px;
		margin: 22px 0 10px;

		&:first-child {
			margin-top: 4px;
		}

		h3 {
			margin: 0;
		}
	}

	.see-all {
		flex: none;
		font-size: 13px;
		color: var(--system-color-primary);

		&:hover {
			text-decoration: underline;
		}
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		column-gap: 24px;
	}

	/* a category tile's name and count (StoreRow has the same rules for its text) */
	.text {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;

		b {
			font-size: 13px;
			font-weight: 600;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		small {
			font-size: 12px;
			color: var(--zd-text-secondary);
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.cats {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
		gap: 10px;
	}

	.cat {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px;
		border-radius: 14px;
		text-align: left;
		background: var(--zd-hover);
		transition: transform 160ms var(--zd-spring);

		&:active {
			transform: scale(0.98);
		}
	}

	.cat-icon {
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: 9px;
		font-size: 19px;
		color: #fff;
		background: var(--tint);
	}

	.empty {
		margin: 40px 0;
		text-align: center;
		font-size: 13px;
		color: var(--zd-text-secondary);
	}
</style>
