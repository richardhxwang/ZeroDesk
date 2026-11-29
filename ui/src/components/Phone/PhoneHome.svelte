<script lang="ts">
	import { onMount } from 'svelte';
	import { learn_device_icons } from '🍎/lib/icons.svelte.ts';
	import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
	import { data, type DeviceApp } from '🍎/state/app_preload.ts';
	import { config_of, load_web_apps, native_of, open_app, open_device_app, open_peer_app, opens_elsewhere, title_of, web_apps } from '🍎/state/apps.svelte.ts';
	import { devices, peer_windows_for } from '🍎/state/devices.svelte.ts';
	import { available, caps } from '🍎/state/capabilities.svelte.ts';
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import { phone } from '🍎/state/phone.svelte.ts';
	import { session } from '🍎/state/session.svelte.ts';
	import { store_state } from '🍎/state/appstore.svelte.ts';
	import AppIcon from '../SVG/AppIcon.svelte';
	import DeviceIcon from '../SVG/DeviceIcon.svelte';

	// The iOS home screen: pages of app icons (the first one starts with a
	// widget for the Zero itself), page dots, and the Dock.

	type Item = { key: string; name: string; kind: 'builtin' | 'device' | 'web' | 'installing' | 'peer'; id: string; icon?: string; pct?: number; peer?: string };
	/** a home-screen page; a connected device's windows get pages of their own, under its name */
	type Page = { title?: string; items: Item[] };

	// only what this machine can show (no LCD window or Store on a generic Linux machine)
	const here = (id: string) => available(config_of(id).requires);
	const DOCK = $derived(['device', 'finder', 'appstore', 'settings'].filter(here));
	const SYSTEM = $derived([...['terminal', 'desktop', 'about'], ...(caps.platform === 'cp0' ? [] : ['music', 'piano', 'recorder'])].filter(here));
	// the top widget opens the Zero's screen, or About on a machine without one
	const widget_app = $derived(available('device_screen') ? 'device' : 'about');
	const WIDGET_SLOTS = 8; // the widget is about as tall as two rows of icons

	let device_list = $state<DeviceApp[]>(cached<DeviceApp[]>('apps') ?? []);
	let pages_el = $state<HTMLElement>();
	let page = $state(0);

	onMount(() => {
		Promise.all([revalidate('apps', data.apps), load_web_apps(true)])
			.then(([a]) => {
				learn_device_icons(a);
				device_list = a;
			})
			.catch(() => {});
		const refresh = () => revalidate('apps', data.apps).then((a) => (device_list = a)).catch(() => {});
		window.addEventListener('zerodesk-apps-changed', refresh);
		return () => window.removeEventListener('zerodesk-apps-changed', refresh);
	});

	const items = $derived.by<Item[]>(() => {
		// the page says whose apps these are: a tile names only the app
		const system: Item[] = SYSTEM.map((id) => ({ key: id, id, name: t(config_of(id).title), kind: 'builtin' }));
		const devices: Item[] = device_list
			.filter((a) => !a.terminal)
			.map((a) => ({ key: `dev:${a.id}`, id: a.id, name: a.name, kind: 'device' as const }));
		const web_only: Item[] = Object.values(web_apps)
			.filter((w) => !w.device_app)
			.map((w) => ({ key: `web:${w.id}`, id: `web:${w.id}`, name: w.name, kind: 'web' as const }));
		// apps being installed from the App Store, as on iOS: a grey icon whose ring fills
		const installing: Item[] = Object.entries(store_state.tasks)
			.filter(([, task]) => task.phase !== 'auth' && task.action !== 'uninstall')
			.map(([id, task]) => {
				const a = store_state.apps.find((x) => x.id === id);
				return { key: `inst:${id}`, id, name: a?.title ?? task.name ?? '', kind: 'installing' as const, icon: a?.icon ?? task.icon, pct: task.pct };
			})
			.filter((it) => !device_list.some((d) => d.name === it.name));
		return [...system, ...[...devices, ...web_only].sort((a, b) => a.name.localeCompare(b.name)), ...installing];
	});

	// as many rows as fit the screen (a 104 px row + 6 px gap); the widget
	// takes about two rows on the first page
	let pages_h = $state(640);
	const per_page = $derived(Math.max(3, Math.floor((pages_h - 8) / 110)) * 4);
	const pages = $derived.by<Page[]>(() => {
		const first = Math.max(4, per_page - WIDGET_SLOTS);
		const out: Page[] = [{ items: items.slice(0, first) }];
		for (let i = first; i < items.length; i += per_page) out.push({ items: items.slice(i, i + per_page) });
		// the title takes about one row
		const room = Math.max(4, per_page - 4);
		for (const p of devices.peers.filter((d) => d.online)) {
			const list: Item[] = peer_windows_for(p).map((id) => ({ key: `peer:${p.id}:${id}`, id, name: t(config_of(id).title), kind: 'peer', peer: p.id }));
			for (let i = 0; i < list.length; i += room) out.push({ title: p.name, items: list.slice(i, i + room) });
		}
		return out;
	});

	function launch(it: Item) {
		if (it.kind === 'builtin') open_app(it.id);
		else if (it.kind === 'peer' && it.peer) open_peer_app(it.peer, it.id);
		else open_device_app({ id: it.id, name: it.name });
		// a Linux computer's desktop app opens on its own screen, not here: stay on the home screen
		if (it.kind !== 'device' || !opens_elsewhere()) phone.home = false;
	}

	function on_scroll() {
		if (pages_el) page = Math.round(pages_el.scrollLeft / pages_el.clientWidth);
	}

	// only what the machine has: a server has no battery, a container often no temperature sensor
	const battery = $derived(session.sys?.battery?.capacity ? `${session.sys.battery.capacity}%` : '');
	const temp = $derived(session.sys?.tempC ? `${Math.round(session.sys.tempC)}°` : '');
	const address = $derived(session.sys?.addrs?.find((a) => !a.iface.startsWith('tailscale'))?.addr ?? '—');
	const free = $derived(session.sys ? format_bytes(session.sys.diskFree) : '—');
</script>

{#snippet icon(it: Item, size: number)}
	{#if it.kind === 'installing'}
		<span class="inst" style:--p={it.pct ?? 0}>
			{#if it.icon}<img src={it.icon} alt="" width={size} height={size} />{/if}
			<svg viewBox="0 0 40 40" width="30" height="30" aria-hidden="true"><circle cx="20" cy="20" r="16" class="pie" /></svg>
		</span>
	{:else if it.kind === 'builtin' || it.kind === 'peer'}
		<AppIcon id={it.id} {size} />
	{:else if it.kind === 'web'}
		<AppIcon id={it.id} {size} />
	{:else if native_of[it.id]}
		<AppIcon id={native_of[it.id]} {size} />
	{:else}
		<DeviceIcon id={it.id} {size} />
	{/if}
{/snippet}

{#snippet tile(it: Item)}
	<button
		class="tile"
		onclick={() => it.kind !== 'installing' && launch(it)}
		oncontextmenu={(e) => e.preventDefault()}
	>
		<span class="icon">{@render icon(it, 68)}</span>
		<span class="label">{it.kind === 'installing' ? (it.pct ? t('phone.installing') : t('phone.waiting')) : it.name}</span>
	</button>
{/snippet}

<div class="home">
	<div class="pages" bind:this={pages_el} bind:clientHeight={pages_h} onscroll={on_scroll}>
		{#each pages as pg, i (i)}
			<div class="page">
				{#if pg.title}<h2 class="device-title">{pg.title}</h2>{/if}
				{#if i === 0}
					<button class="widget" onclick={() => (open_app(widget_app), (phone.home = false))}>
						<span class="w-head">
							<AppIcon id={widget_app} size={34} />
							<span class="w-name">
								<b>{session.sys?.hostname ?? session.hostname}</b>
								<small>{widget_app === 'device' ? 'Cardputer Zero' : (session.sys?.os ?? 'Linux')}</small>
							</span>
						</span>
						<span class="w-grid">
							{#if battery}<span><small>{t('phone.battery')}</small><b>{battery}</b></span>{/if}
							<span class="wide"><small>{t('phone.address')}</small><b>{address}</b></span>
							<span><small>{t('phone.free')}</small><b>{free}</b></span>
							{#if temp}<span><small>{t('phone.temp')}</small><b>{temp}</b></span>{/if}
						</span>
					</button>
				{/if}
				<div class="grid">{#each pg.items as it (it.key)}{@render tile(it)}{/each}</div>
			</div>
		{/each}
	</div>

	{#if pages.length > 1}
		<div class="dots" aria-hidden="true">
			{#each pages as _, i (i)}<span class:on={i === page}></span>{/each}
		</div>
	{/if}

	<nav class="dock">
		{#each DOCK as id (id)}
			<button class="dock-item" aria-label={title_of(id)} onclick={() => (open_app(id), (phone.home = false))}>
				<AppIcon {id} size={66} />
			</button>
		{/each}
	</nav>
</div>

<style>
	.home {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		padding-top: calc(var(--zd-safe-top) + 18px);
		padding-bottom: calc(env(safe-area-inset-bottom) + 10px);
	}

	.pages {
		flex: 1;
		min-height: 0;
		display: flex;
		overflow-x: auto;
		overflow-y: hidden;
		scroll-snap-type: x mandatory;
		scrollbar-width: none;
		overscroll-behavior-x: contain;

		&::-webkit-scrollbar {
			display: none;
		}
	}

	.page {
		flex: none;
		width: 100%;
		scroll-snap-align: start;
		padding: 4px 18px 0;
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		grid-auto-rows: 104px;
		row-gap: 6px;
	}

	.tile {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		min-width: 0;
		padding-top: 4px;
		transition: transform 160ms var(--zd-spring);

		&:active {
			transform: scale(0.92);
		}
	}

	.icon {
		width: 68px;
		height: 68px;
		filter: drop-shadow(0 2px 6px hsla(0, 0%, 0%, 0.18));
	}

	/* installing: the App Store icon greyed, with a pie that fills */
	.inst {
		position: relative;
		display: grid;
		place-items: center;
		width: 68px;
		height: 68px;
		border-radius: 15px;
		overflow: hidden;
		background: var(--zd-hover);

		img {
			position: absolute;
			inset: 0;
			width: 100%;
			height: 100%;
			filter: grayscale(1) brightness(0.55);
		}

		svg {
			position: relative;
		}

		.pie {
			fill: none;
			stroke: hsla(0, 0%, 100%, 0.92);
			stroke-width: 32;
			stroke-dasharray: 100.5;
			stroke-dashoffset: calc(100.5 * (1 - var(--p)));
			transform: rotate(-90deg) scale(0.5);
			transform-origin: center;
			transition: stroke-dashoffset 250ms linear;
		}
	}

	.label {
		max-width: 100%;
		font-size: 12px;
		font-weight: 500;
		color: #fff;
		text-shadow: 0 1px 3px hsla(0, 0%, 0%, 0.45);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	/* a medium widget: two rows of four icons */
	.widget {
		width: calc(100% - 12px);
		display: flex;
		flex-direction: column;
		gap: 18px;
		margin: 6px 6px 18px;
		padding: 16px 18px;
		border-radius: 26px;
		text-align: left;
		color: var(--zd-text);
		background: var(--zd-glass);
		backdrop-filter: blur(30px) saturate(1.6);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 8px 30px hsla(0, 0%, 0%, 0.18);
	}

	.w-head {
		display: flex;
		align-items: center;
		gap: 10px;
	}

	.w-name {
		display: flex;
		flex-direction: column;
		min-width: 0;

		b {
			font-size: 15px;
			font-weight: 700;
		}

		small {
			font-size: 11px;
			color: var(--zd-text-secondary);
		}
	}

	.device-title {
		margin: 4px 8px 14px;
		font-size: 15px;
		font-weight: 600;
		color: var(--zd-text);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.w-grid {
		display: flex;
		gap: 8px;

		span {
			flex: 1 1 auto;
			display: flex;
			flex-direction: column;
			gap: 2px;
			min-width: 0;

			/* the address needs room for a full IPv4 address */
			&.wide {
				flex-grow: 1.6;
			}
		}

		small {
			font-size: 10px;
			color: var(--zd-text-secondary);
		}

		b {
			font-size: 13px;
			font-weight: 600;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.dots {
		display: flex;
		justify-content: center;
		gap: 8px;
		padding: 8px 0 12px;

		span {
			width: 7px;
			height: 7px;
			border-radius: 50%;
			background: hsla(0, 0%, 100%, 0.4);
			transition: background 200ms ease;

			&.on {
				background: #fff;
			}
		}
	}

	.dock {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		justify-items: center;
		margin: 0 12px;
		padding: 14px 8px;
		border-radius: 34px;
		background: var(--zd-glass);
		backdrop-filter: blur(30px) saturate(1.6);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 10px 30px hsla(0, 0%, 0%, 0.18);
	}

	.dock-item {
		transition: transform 160ms var(--zd-spring);

		&:active {
			transform: scale(0.92);
		}
	}
</style>
