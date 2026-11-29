<script lang="ts">
	import { devpath } from '🍎/lib/base.ts';
	import { onDestroy, onMount } from 'svelte';
	import { api } from '🍎/lib/api.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { store_state, type StoreApp } from '🍎/state/appstore.svelte.ts';
	import { get } from './GetButton.svelte';
	import StoreAlert from './StoreAlert.svelte';
	import StoreBrowse from './StoreBrowse.svelte';
	import StoreDetail from './StoreDetail.svelte';
	import StoreSearch from './StoreSearch.svelte';
	import StoreSidebar from './StoreSidebar.svelte';
	import { cat_name } from './catalog.ts';

	// The App Store, laid out like the Mac App Store: a sidebar (search,
	// Discover, Categories, Updates) and pages of apps with a Get button
	// that becomes a progress ring while the Zero downloads and installs
	// the package, then Open. The catalogue is the official CardputerZero
	// registry (agent/store.go).

	type Pane = 'discover' | 'categories' | 'updates';

	let pane = $state<Pane>('discover');
	let category = $state<string | null>(null);
	let section = $state<'new' | 'updated' | null>(null);
	let detail = $state<StoreApp | null>(null);
	let query = $state('');
	let error = $state('');
	let content_el = $state<HTMLElement>();

	const updates = $derived(store_state.apps.filter((a) => a.update));

	// The catalogue is the live registry: new apps and versions appear without
	// anyone touching ZeroDesk. Opening the window, the refresh button and an
	// open window every 10 minutes skip the Zero's 10-minute cache (the
	// registry's own CDN still caches for up to 10 minutes).
	let refreshing = $state(false);

	async function load(refresh = false) {
		if (refresh) refreshing = true;
		try {
			const r = await api<{ apps: StoreApp[] }>(`/api/store/catalog${refresh ? '?refresh=1' : ''}`);
			// the agent's image links are paths of this device: under /d/<id>/ they need its prefix
			r.apps = r.apps.map((a) => ({ ...a, icon: a.icon && devpath(a.icon), screenshots: a.screenshots?.map(devpath) }));
			store_state.apps = r.apps;
			store_state.loaded = true;
			error = '';
			if (detail) detail = r.apps.find((a) => a.id === detail!.id) ?? detail;
		} catch (e) {
			error = (e as Error).message;
		} finally {
			if (refresh) refreshing = false;
		}
	}

	let timer: ReturnType<typeof setInterval> | undefined;
	onMount(() => {
		load(true);
		timer = setInterval(() => load(true), 10 * 60 * 1000);
	});
	onDestroy(() => clearInterval(timer));

	function go(p: Pane) {
		pane = p;
		category = null;
		section = null;
		detail = null;
		query = '';
		content_el?.scrollTo({ top: 0 });
	}

	function see_all(s: 'new' | 'updated') {
		section = s;
		category = null;
		detail = null;
		query = '';
		content_el?.scrollTo({ top: 0 });
	}

	function pick_category(c: string) {
		category = c;
		content_el?.scrollTo({ top: 0 });
	}

	function back() {
		if (detail) detail = null;
		else if (section) section = null;
		else category = null;
	}

	function show(a: StoreApp) {
		detail = a;
		content_el?.scrollTo({ top: 0 });
	}

	function update_all() {
		for (const a of updates) get(a);
	}

	// an install finished: refresh the catalogue (installed versions, updates)
	onMount(() => {
		const on_done = () => load();
		window.addEventListener('zerodesk-store-changed', on_done);
		return () => window.removeEventListener('zerodesk-store-changed', on_done);
	});

	const header = $derived(
		detail
			? ''
			: query.trim()
				? t('store.results')
				: pane === 'categories'
					? category
						? cat_name(category)
						: t('store.categories')
					: pane === 'updates'
						? t('store.updates')
						: section
							? section === 'new'
								? t('store.new')
								: t('store.recently_updated')
							: t('store.discover'),
	);
</script>

<div class="store">
	<StoreSidebar {pane} bind:query browsing={!query && !detail} updates={updates.length} ongo={go} onsearch={() => (detail = null)} />

	<section class="main">
		<header class="titlebar app-window-drag-handle">
			{#if detail || category || section}
				<button class="back" aria-label={t('store.back')} onclick={back}>
					<i class="f7-icons">chevron_left</i>
				</button>
			{/if}
			<h1>{header}</h1>
			{#if pane === 'updates' && !detail && !query && updates.length > 1}
				<button class="get wide" onclick={update_all}>{t('store.update_all')}</button>
			{/if}
			<button class="back refresh" aria-label={t('store.refresh')} title={t('store.refresh')} disabled={refreshing} onclick={() => load(true)}>
				<i class="f7-icons" class:spinning={refreshing}>arrow_clockwise</i>
			</button>
		</header>

		<div class="content" bind:this={content_el}>
			<!-- narrow window: the sidebar's pages as tabs -->
			<div class="tabs">
				<StoreSearch bind:value={query} small oninput={() => (detail = null)} />
				<div class="seg">
					<button class:on={pane === 'discover'} onclick={() => go('discover')}>{t('store.discover')}</button>
					<button class:on={pane === 'categories'} onclick={() => go('categories')}>{t('store.categories')}</button>
					<button class:on={pane === 'updates'} onclick={() => go('updates')}>{t('store.updates')}{updates.length ? ` ${updates.length}` : ''}</button>
				</div>
			</div>
			{#if error}<p class="err">{error}</p>{/if}

			{#if detail}
				<StoreDetail app={detail} />
			{:else}
				<StoreBrowse {pane} {category} {section} {query} {updates} onshow={show} onseeall={see_all} oncategory={pick_category} />
			{/if}
		</div>
	</section>
</div>

{#if store_state.alert}
	<StoreAlert alert={store_state.alert} />
{/if}

<style>
	.store {
		position: relative;
		display: grid;
		grid-template-columns: 220px minmax(0, 1fr);
		height: 100%;
		min-height: 0;
	}

	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.main {
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
	}

	.titlebar {
		flex: none;
		height: var(--zd-titlebar);
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 28px;

		h1 {
			flex: 1;
			min-width: 0;
			font-size: 15px;
			font-weight: 600;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.back {
		display: grid;
		place-items: center;
		width: 30px;
		height: 30px;
		margin-left: -8px;
		border-radius: 50%;
		font-size: 15px;
		color: var(--zd-text-secondary);

		&:hover {
			background: var(--zd-hover);
		}
	}

	.refresh {
		margin: 0 -8px 0 0;

		&:disabled {
			opacity: 0.5;
		}
		.spinning {
			animation: turn 900ms linear infinite;
		}
	}

	@keyframes turn {
		to {
			transform: rotate(360deg);
		}
	}

	/* "Update All": GetButton's capsule (its rules, copied for this one button) */
	.get {
		flex: none;
		min-width: 64px;
		height: 26px;
		padding: 0 14px;
		border-radius: 13px;
		font-size: 13px;
		font-weight: 700;
		color: var(--system-color-primary);
		background: var(--zd-hover);
		transition: transform 160ms var(--zd-spring);

		&:active:not(:disabled) {
			transform: scale(0.95);
		}

		&:disabled {
			opacity: 0.45;
		}

		&.wide {
			font-weight: 600;
		}
	}

	.content {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
		padding: 0 28px 32px;
	}

	.err {
		margin: 6px 0 10px;
		text-align: center;
		font-size: 13px;
		color: var(--zd-red);
	}

	.tabs {
		display: none;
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
			border-radius: 8px;
			font-size: 12px;
			font-weight: 500;
			color: var(--zd-text-secondary);
			white-space: nowrap;

			&.on {
				color: var(--zd-text);
				background: var(--zd-window-bg);
				box-shadow: 0 1px 3px hsla(0, 0%, 0%, 0.12);
			}
		}
	}

	@container (max-width: 560px) {
		.tabs {
			display: flex;
		}

		.store {
			grid-template-columns: minmax(0, 1fr);
		}

		.titlebar {
			padding-left: 92px;
		}

		.content {
			padding: 0 16px 24px;
		}
	}
</style>
