<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import type { StoreApp } from '🍎/state/appstore.svelte.ts';
	import StoreRow from './StoreRow.svelte';
	import { cat_icon, cat_name, FLATHUB_CATS } from './catalog.ts';
	import { fh, fh_updates, fresh, installed, load_list, search } from './flathub.svelte.ts';

	// Flathub's pages: Discover (popular, new, recently updated), a "See All"
	// list, Categories and one category, Updates (with the installed apps),
	// search results. Lists come from the device page by page (flathub.svelte.ts).

	type Pane = 'discover' | 'categories' | 'updates';

	let {
		pane,
		category,
		section,
		query,
		onshow,
		onseeall,
		oncategory,
		onerror,
	}: {
		pane: Pane;
		category: string | null;
		section: string | null;
		query: string;
		onshow: (a: StoreApp) => void;
		onseeall: (s: string) => void;
		oncategory: (c: string) => void;
		onerror: (e: string) => void;
	} = $props();

	const SECTIONS = [
		['popular', 'store.popular'],
		['new', 'store.new'],
		['updated', 'store.recently_updated'],
	] as const;

	function need(c: string, per = 60) {
		if (!fh.lists[c]) load_list(c, per).then(() => onerror(''), (e: Error) => onerror(e.message));
	}

	$effect(() => {
		if (query.trim()) return;
		if (section) need(section);
		else if (pane === 'discover') for (const [c] of SECTIONS) need(c);
		else if (pane === 'categories' && category) need(`cat:${category}`, 100);
	});

	// search as the user types, a moment after the last key
	let results = $state<StoreApp[] | null>(null);
	let searched = '';
	$effect(() => {
		const q = query.trim();
		if (!q) {
			results = null;
			searched = '';
			return;
		}
		const timer = setTimeout(() => {
			searched = q;
			search(q).then(
				(r) => searched === q && ((results = r), onerror('')),
				(e: Error) => onerror(e.message),
			);
		}, 300);
		return () => clearTimeout(timer);
	});

	const list = (c: string) => (fh.lists[c] ?? []).map(fresh);
</script>

{#snippet rows(apps: StoreApp[] | undefined, n = 0)}
	{#if !apps}
		<div class="grid" aria-busy="true">
			{#each Array(n || 6) as _, i (i)}<StoreRow />{/each}
		</div>
	{:else}
		<div class="grid">{#each apps as a (a.id)}<StoreRow app={a} {onshow} />{/each}</div>
	{/if}
{/snippet}

{#if query.trim()}
	{#if results?.length}
		{@render rows(results.map(fresh))}
	{:else if results}
		<p class="empty">{t('store.no_results')}</p>
	{/if}
{:else if section}
	{@render rows(fh.lists[section] && list(section), 12)}
{:else if pane === 'discover'}
	{#each SECTIONS as [c, label] (c)}
		<div class="section">
			<h3>{t(label)}</h3>
			<button class="see-all" onclick={() => onseeall(c)}>{t('store.see_all')}</button>
		</div>
		{@render rows(fh.lists[c] && list(c).slice(0, 6))}
	{/each}
{:else if pane === 'categories' && !category}
	<div class="cats">
		{#each FLATHUB_CATS as c (c)}
			{@const [icon, tint] = cat_icon(c)}
			<button class="cat" onclick={() => oncategory(c)}>
				<span class="cat-icon" style:--tint={tint}><i class="f7-icons">{icon}</i></span>
				<b>{cat_name(c)}</b>
			</button>
		{/each}
	</div>
{:else if pane === 'categories' && category}
	{@render rows(fh.lists[`cat:${category}`] && list(`cat:${category}`), 12)}
{:else if pane === 'updates'}
	{#if !fh.status}
		{@render rows(undefined, 3)}
	{:else}
		{#if fh_updates().length}
			<div class="list">
				{#each fh_updates() as a (a.id)}<StoreRow app={a} update {onshow} />{/each}
			</div>
		{:else}
			<p class="empty small">{t('store.up_to_date')}</p>
		{/if}
		{#if installed().length}
			<h3>{t('store.installed')}</h3>
			<div class="grid">{#each installed() as a (a.id)}<StoreRow app={a} {onshow} />{/each}</div>
		{/if}
	{/if}
{/if}

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	/* the same headings, grid and tiles as StoreBrowse */
	h3 {
		margin: 22px 0 10px;
		font-size: 17px;
		font-weight: 700;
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

	.cats {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
		gap: 10px;
	}

	.cat {
		display: flex;
		align-items: center;
		justify-content: flex-start;
		gap: 12px;
		min-width: 0;
		padding: 12px;
		border-radius: 14px;
		text-align: left;
		background: var(--zd-hover);
		transition: transform 160ms var(--zd-spring);

		&:active {
			transform: scale(0.98);
		}

		b {
			min-width: 0;
			font-size: 13px;
			font-weight: 600;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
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

		&.small {
			margin: 16px 0 4px;
		}
	}
</style>
