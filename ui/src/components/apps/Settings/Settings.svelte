<script lang="ts">
	import 'framework7-icons/css/framework7-icons.css';
	import './settings.css';
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import AppIcon from '🍎/components/SVG/AppIcon.svelte';
	import { apps, settings_nav } from '🍎/state/apps.svelte.ts';
	import { caps } from '🍎/state/capabilities.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import AppearancePane from './AppearancePane.svelte';
	import BatteryPane from './BatteryPane.svelte';
	import ConnectorsPane from './ConnectorsPane.svelte';
	import DateTimePane from './DateTimePane.svelte';
	import DevicesPane from './DevicesPane.svelte';
	import DisplayPane from './DisplayPane.svelte';
	import GeneralPane from './GeneralPane.svelte';
	import NetworkPane from './NetworkPane.svelte';
	import PortsPane from './PortsPane.svelte';
	import { load_settings, sx } from './settings_state.svelte.ts';
	import SoundPane from './SoundPane.svelte';
	import TerminalPane from './TerminalPane.svelte';
	import Tile from './Tile.svelte';
	import WifiPane from './WifiPane.svelte';

	// System Settings, laid out like macOS: a floating sidebar (search, the
	// device card, panes with colour tiles) and grouped inset cards on the
	// right. Each pane is its own file; they share the device's settings
	// (settings_state.svelte.ts) and the card styles (settings.css).

	type Pane = 'wifi' | 'network' | 'devices' | 'connectors' | 'battery' | 'appearance' | 'terminal' | 'display' | 'sound' | 'ports' | 'datetime' | 'general';

	// cp0: settings of the CardputerZero's own hardware (Wi-Fi radio, battery gauge,
	// backlight, sound card, expansion ports); other machines do not show them
	const ALL_PANES: { id: Pane; label: MsgKey; icon: string; tint: string; group: number; cp0?: boolean }[] = [
		{ id: 'wifi', label: 'settings.wifi', icon: 'wifi', tint: '#0a84ff', group: 0, cp0: true },
		{ id: 'network', label: 'settings.network', icon: 'globe', tint: '#0a84ff', group: 0 },
		{ id: 'devices', label: 'settings.devices', icon: 'device_laptop', tint: '#30b0c7', group: 0 },
		{ id: 'connectors', label: 'settings.connectors', icon: 'link', tint: '#af52de', group: 0 },
		{ id: 'battery', label: 'settings.battery', icon: 'battery_100', tint: '#34c759', group: 0, cp0: true },
		{ id: 'general', label: 'settings.general', icon: 'gear_alt_fill', tint: '#8e8e93', group: 1 },
		{ id: 'appearance', label: 'settings.appearance', icon: 'circle_lefthalf_fill', tint: '#3a3a3c', group: 1 },
		{ id: 'terminal', label: 'settings.terminal', icon: 'chevron_left_slash_chevron_right', tint: '#3a3a3c', group: 1 },
		{ id: 'display', label: 'settings.display', icon: 'sun_max_fill', tint: '#0a84ff', group: 1, cp0: true },
		{ id: 'sound', label: 'settings.sound', icon: 'speaker_3_fill', tint: '#ff2d55', group: 1, cp0: true },
		{ id: 'ports', label: 'settings.ports', icon: 'bolt_fill', tint: '#ff9500', group: 2, cp0: true },
		{ id: 'datetime', label: 'settings.datetime', icon: 'clock_fill', tint: '#8e8e93', group: 2 },
	];
	// these two keep their own data; the others show the device's settings once they are in
	const OWN_DATA: Pane[] = ['devices', 'connectors', 'terminal'];

	// In a window shown on another desktop: devices, appearance and Terminal are
	// that desktop's (its browser's preferences, its connections), set in its own Settings.
	const HOST_PANES: Pane[] = ['devices', 'connectors', 'appearance', 'terminal'];
	const PANES = $derived(ALL_PANES.filter((p) => (!p.cp0 || caps.platform === 'cp0') && !(EMBED && HOST_PANES.includes(p.id))));
	let pane = $state<Pane>(caps.platform === 'cp0' ? 'wifi' : 'network');
	let query = $state('');
	$effect(() => {
		const want = settings_nav.pane as Pane;
		if (!want || !PANES.some((p) => p.id === want)) return;
		pane = want;
		query = '';
		show_list = false;
		settings_nav.pane = '';
	});

	const shown = $derived(query.trim() ? PANES.filter((p) => t(p.label).toLowerCase().includes(query.trim().toLowerCase())) : PANES);
	const current = $derived(PANES.find((p) => p.id === pane) ?? PANES[0]);

	// narrow window: the sidebar becomes an overlay opened from the title bar
	let root_width = $state(800);
	const narrow = $derived(root_width < 520);
	let show_list = $state(false);

	onMount(() => {
		load_settings();
		const timer = setInterval(() => {
			if (apps.active === 'settings' && !sx.busy && !sx.joining) load_settings();
		}, 8000);
		return () => clearInterval(timer);
	});
</script>

<div class="settings" class:narrow class:show-list={show_list} bind:clientWidth={root_width}>
	<aside class="sidebar">
		<div class="lights-band app-window-drag-handle"></div>
		<label class="search">
			<i class="f7-icons">search</i>
			<input bind:value={query} placeholder={t('settings.search')} />
		</label>
		<button class="device" class:active={pane === 'general' && !query} onclick={() => ((pane = 'general'), (show_list = false))}>
			<AppIcon id={caps.platform === 'cp0' ? 'device' : 'about'} size={42} />
			<span class="device-text"><b>{sx.s?.hostname ?? (caps.platform === 'cp0' ? 'CardputerZero' : '')}</b><small>{caps.platform === 'cp0' ? 'Cardputer Zero' : t('devices.platform_generic')}</small></span>
		</button>
		<nav class="panes">
			{#each shown as p, i (p.id)}
				{#if i > 0 && shown[i - 1].group !== p.group}<span class="gap"></span>{/if}
				<button class="item" class:active={pane === p.id} onclick={() => ((pane = p.id), (show_list = false))}>
					<Tile icon={p.icon} tint={p.tint} />
					<span>{t(p.label)}</span>
					{#if p.id === 'terminal' && !preferences.seen_terminal_settings}<span class="new-dot" aria-hidden="true"></span>{/if}
				</button>
			{/each}
		</nav>
	</aside>

	<section class="detail">
		<header class="titlebar app-window-drag-handle">
			{#if narrow}
				<button class="list-btn" aria-label={t('app.settings')} onclick={() => (show_list = true)}><i class="f7-icons">sidebar_left</i></button>
			{/if}
			<h1>{t(current.label)}</h1>
		</header>

		<div class="content">
			{#if OWN_DATA.includes(current.id) || sx.s}
				{#if current.id === 'wifi'}
					<WifiPane />
				{:else if current.id === 'network'}
					<NetworkPane />
				{:else if current.id === 'devices'}
					<DevicesPane />
				{:else if current.id === 'connectors'}
					<ConnectorsPane />
				{:else if current.id === 'battery'}
					<BatteryPane />
				{:else if current.id === 'general'}
					<GeneralPane />
				{:else if current.id === 'appearance'}
					<AppearancePane />
				{:else if current.id === 'terminal'}
					<TerminalPane />
				{:else if current.id === 'display'}
					<DisplayPane />
				{:else if current.id === 'sound'}
					<SoundPane />
				{:else if current.id === 'ports'}
					<PortsPane />
				{:else if current.id === 'datetime'}
					<DateTimePane />
				{/if}
			{:else}
				<!-- first open without any data yet: the final layout, values blank -->
				<div class="pane">
					<div class="hero">
						<Tile icon={current.icon} tint={current.tint} size={44} />
						<div class="hero-text"><b>{t(current.label)}</b></div>
					</div>
					<div class="card skeleton" aria-busy="true">
						{#each [0, 1, 2, 3] as i (i)}<div class="row"></div>{/each}
					</div>
					{#if sx.error}<p class="foot">{sx.error}</p>{/if}
				</div>
			{/if}
			{#if sx.error && sx.s && !OWN_DATA.includes(current.id)}<p class="err">{sx.error}</p>{/if}
		</div>
	</section>
</div>

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.settings {
		position: relative;
		display: grid;
		grid-template-columns: 236px minmax(0, 1fr);
		height: 100%;
		min-height: 0;
	}

	/* ---- sidebar ---- */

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
		overflow-y: auto;
		scrollbar-width: none;
	}

	.lights-band {
		height: calc(var(--zd-titlebar) - var(--zd-sidebar-inset));
		flex: none;
	}

	.search {
		flex: none;
		display: flex;
		align-items: center;
		gap: 6px;
		height: 28px;
		padding: 0 10px;
		margin-bottom: 8px;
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

	.device {
		flex: none;
		justify-content: flex-start;
		gap: 10px;
		padding: 6px 8px;
		margin-bottom: 6px;
		border-radius: 10px;
		text-align: left;

		&.active {
			background: var(--zd-selected);
		}
	}

	.device-text {
		display: flex;
		flex-direction: column;
		min-width: 0;

		b {
			font-size: 13px;
			font-weight: 600;
		}

		small {
			font-size: 11px;
			color: var(--zd-text-secondary);
		}
	}

	.panes {
		display: flex;
		flex-direction: column;
		gap: 1px;
	}

	.gap {
		height: 12px;
	}

	.item {
		justify-content: flex-start;
		gap: 9px;
		height: 30px;
		padding: 0 8px;
		border-radius: 8px;
		font-size: 13px;

		&.active {
			background: var(--zd-selected);
			font-weight: 600;
		}
	}

	.new-dot {
		width: 6px;
		height: 6px;
		margin-left: auto;
		margin-right: 2px;
		border-radius: 50%;
		background: var(--zd-text-tertiary);
	}

	/* ---- detail ---- */

	.detail {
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
		padding: 0 24px;

		h1 {
			font-size: 15px;
			font-weight: 600;
		}
	}

	.content {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
		padding: 4px 24px 28px;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}

	@container (max-width: 600px) {
		.settings {
			grid-template-columns: 180px minmax(0, 1fr);
		}

		.content {
			padding: 4px 14px 20px;
		}
	}

	.list-btn {
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		margin-right: 10px;
		border-radius: 50%;
		font-size: 17px;
		color: var(--zd-text-secondary);
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 1px 4px hsla(0, 0%, 0%, 0.08);
	}

	.settings.narrow {
		grid-template-columns: minmax(0, 1fr);

		.sidebar {
			display: none;
			position: absolute;
			inset: 0;
			z-index: 6;
			margin: var(--zd-sidebar-inset);
		}

		&.show-list .sidebar {
			display: flex;
		}

		.titlebar {
			padding-left: 92px;
		}

		.content {
			padding: 4px 14px 20px;
		}

	}
</style>
