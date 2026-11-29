<script lang="ts">
	import { devpath } from '🍎/lib/base.ts';
	import { onDestroy, onMount, untrack } from 'svelte';
	import { api } from '🍎/lib/api.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { store_kind, store_state, watch_jobs, type StoreApp } from '🍎/state/appstore.svelte.ts';
	import { get } from './GetButton.svelte';
	import FlathubBrowse from './FlathubBrowse.svelte';
	import FlatpakSetup from './FlatpakSetup.svelte';
	import StoreBrowse from './StoreBrowse.svelte';
	import StoreDetail from './StoreDetail.svelte';
	import StoreTabs from './StoreTabs.svelte';
	import { cat_name } from './catalog.ts';
	import { app_page, fh, fh_updates, fresh, load_list, load_status } from './flathub.svelte.ts';

	// This device's store, laid out like the Mac App Store's pages: a title
	// bar (back, page name, refresh) over the page. The CardputerZero Store's
	// catalogue is the official registry (agent/store.go); a generic machine's
	// is Flathub (agent/flathub.go). The sidebar around it (AppStore.svelte)
	// picks the page; a narrow window shows tabs instead (unless `nested`,
	// when the window around this frame shows them).

	type Pane = 'discover' | 'categories' | 'updates';

	let {
		pane = $bindable(),
		query = $bindable(),
		updates = $bindable(0),
		browsing = $bindable(true),
		reset = 0,
		top = true,
		nested = false,
	}: {
		pane: Pane;
		query: string;
		/** the badge on Updates */
		updates?: number;
		/** false while an app's page or a search shows: the sidebar highlights no page */
		browsing?: boolean;
		/** changes when the sidebar opens a page: back to that page's start */
		reset?: number;
		/** the title bar is the window's top edge (in a narrow window it leaves room for the window's buttons) */
		top?: boolean;
		nested?: boolean;
	} = $props();

	const kind = store_kind();
	let category = $state<string | null>(null);
	let section = $state<string | null>(null);
	let detail = $state<StoreApp | null>(null);
	let error = $state('');
	let content_el = $state<HTMLElement>();

	const cp0_updates = $derived(store_state.apps.filter((a) => a.update));
	const update_list = $derived(kind === 'flathub' ? fh_updates() : cp0_updates);
	$effect(() => {
		updates = update_list.length;
	});
	$effect(() => {
		browsing = !detail && !query.trim();
	});
	const shown = $derived(detail && kind === 'flathub' ? fresh(detail) : detail);

	// The CardputerZero catalogue is the live registry: new apps and versions
	// appear without anyone touching ZeroDesk. Opening the window, the refresh
	// button and an open window every 10 minutes skip the Zero's 10-minute
	// cache (the registry's own CDN still caches for up to 10 minutes).
	let refreshing = $state(false);

	async function load_cp0(refresh: boolean) {
		const r = await api<{ apps: StoreApp[] }>(`/api/store/catalog${refresh ? '?refresh=1' : ''}`);
		// the agent's image links are paths of this device: in a window of it on another desktop they need its prefix
		r.apps = r.apps.map((a) => ({ ...a, icon: a.icon && devpath(a.icon), screenshots: a.screenshots?.map(devpath) }));
		store_state.apps = r.apps;
		store_state.loaded = true;
		if (detail) detail = r.apps.find((a) => a.id === detail!.id) ?? detail;
	}

	async function load_flathub(refresh: boolean) {
		await load_status(refresh);
		// lists already read are read again (installed state, new apps)
		if (refresh) await Promise.all(Object.keys(fh.lists).map((c) => load_list(c, c.startsWith('cat:') ? 100 : 60, true)));
	}

	async function load(refresh = false) {
		if (refresh) refreshing = true;
		try {
			await (kind === 'flathub' ? load_flathub(refresh) : load_cp0(refresh));
			error = '';
		} catch (e) {
			error = (e as Error).message;
		} finally {
			if (refresh) refreshing = false;
		}
	}

	let timer: ReturnType<typeof setInterval> | undefined;
	onMount(() => {
		load(true);
		void watch_jobs(); // installs the device is running, from before the window opened
		timer = setInterval(() => load(true), 10 * 60 * 1000);
		// an install finished: refresh the catalogue (installed versions, updates)
		const on_done = () => load();
		window.addEventListener('zerodesk-store-changed', on_done);
		return () => window.removeEventListener('zerodesk-store-changed', on_done);
	});
	onDestroy(() => clearInterval(timer));

	// the sidebar opened a page, or a search started
	$effect(() => {
		void reset;
		untrack(() => {
			category = null;
			section = null;
			detail = null;
			content_el?.scrollTo({ top: 0 });
		});
	});
	$effect(() => {
		if (query.trim()) untrack(() => (detail = null));
	});

	function go(p: Pane) {
		pane = p;
		query = '';
		category = null;
		section = null;
		detail = null;
		content_el?.scrollTo({ top: 0 });
	}

	function see_all(s: string) {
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
		// a list entry has the summary only: the page has screenshots, sizes, the release
		if (kind === 'flathub')
			app_page(a.id).then(
				(full) => detail?.id === full.id && (detail = full),
				(e: Error) => (error = e.message),
			);
	}

	function update_all() {
		for (const a of update_list) get(a);
	}

	const SECTION_NAMES: Record<string, Parameters<typeof t>[0]> = { new: 'store.new', updated: 'store.recently_updated', popular: 'store.popular' };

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
							? t(SECTION_NAMES[section] ?? 'store.discover')
							: t('store.discover'),
	);

	const setup = $derived(kind === 'flathub' && fh.status?.flatpak === false);
</script>

<section class="main" class:top class:nested>
	<header class="titlebar app-window-drag-handle">
		{#if detail || category || section}
			<button class="back" aria-label={t('store.back')} onclick={back}>
				<i class="f7-icons">chevron_left</i>
			</button>
		{/if}
		<h1>{header}</h1>
		{#if pane === 'updates' && !detail && !query && update_list.length > 1}
			<button class="get wide" onclick={update_all}>{t('store.update_all')}</button>
		{/if}
		<button class="back refresh" aria-label={t('store.refresh')} title={t('store.refresh')} disabled={refreshing} onclick={() => load(true)}>
			<i class="f7-icons" class:spinning={refreshing}>arrow_clockwise</i>
		</button>
	</header>

	<div class="content" bind:this={content_el}>
		<!-- always there (hidden when wide), so the page below starts at the same height everywhere -->
		<div class="tabs">
			{#if !nested}<StoreTabs {pane} bind:query updates={update_list.length} ongo={go} onsearch={() => (detail = null)} />{/if}
		</div>
		{#if error}<p class="err">{error}</p>{/if}

		{#if setup}
			<FlatpakSetup />
		{:else if shown}
			<StoreDetail app={shown} />
		{:else if kind === 'flathub'}
			<FlathubBrowse {pane} {category} {section} {query} onshow={show} onseeall={see_all} oncategory={pick_category} onerror={(e) => (error = e)} />
		{:else}
			<StoreBrowse {pane} {category} section={section as 'new' | 'updated' | null} {query} updates={cp0_updates} onshow={show} onseeall={see_all} oncategory={pick_category} />
		{/if}
	</div>
</section>

<style>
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
		height: 100%;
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
		flex: none;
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
		font-weight: 600;
		color: var(--system-color-primary);
		background: var(--zd-hover);
		transition: transform 160ms var(--zd-spring);

		&:active:not(:disabled) {
			transform: scale(0.95);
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
		overflow-wrap: anywhere;
	}

	.tabs {
		display: none;
	}

	@container (max-width: 560px) {
		.main:not(.nested) .tabs {
			display: block;
		}

		.main.top .titlebar {
			padding-left: 92px;
		}

		.content {
			padding: 0 16px 24px;
		}
	}
</style>
