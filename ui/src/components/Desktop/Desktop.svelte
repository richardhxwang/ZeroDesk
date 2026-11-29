<script lang="ts">
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { onMount } from 'svelte';
	import { apps, clean_icon, clean_meta, close_app, load_web_apps, open_app, open_peer_app, open_settings, peer_window_id, peer_windows, window_controls, type AppID } from '🍎/state/apps.svelte.ts';
	import { load_peers, peer_of, peer_windows_for } from '🍎/state/devices.svelte.ts';
	import { preload_everything } from '🍎/state/app_preload.ts';
	import { check_session, session } from '🍎/state/session.svelte.ts';
	import Dock from '../Dock/Dock.svelte';
	import Launchpad from '../Launchpad/Launchpad.svelte';
	import Banners from '../SystemUI/Banners.svelte';
	import DropToInstall from '../SystemUI/DropToInstall.svelte';
	import Installer from '../SystemUI/Installer.svelte';
	import PasswordSheet from '../SystemUI/PasswordSheet.svelte';
	import PowerAlert from '../SystemUI/PowerAlert.svelte';
	import Login from '../SystemUI/Login.svelte';
	import Tour from '../SystemUI/Tour.svelte';
	import TopBar from '../TopBar/TopBar.svelte';
	import ContextMenu from './ContextMenu.svelte';
	import ContextMenuHost from './ContextMenuHost.svelte';
	import Wallpaper from './Wallpaper.svelte';
	import PhoneShell from '../Phone/PhoneShell.svelte';
	import { phone } from '🍎/state/phone.svelte.ts';
	import WindowsArea from './Window/WindowsArea.svelte';

	let main_el = $state<HTMLElement>();

	onMount(() => {
		check_session();
		// a window of another device (Embed.svelte) asks to open a window, which
		// opens here as a window of that device, or to close itself
		const on_message = (e: MessageEvent) => {
			// windows of other devices are sandboxed: opaque origin ("null"); the frame is what identifies them
			if (e.origin !== 'null' && e.origin !== location.origin) return;
			const frame = [...document.querySelectorAll<HTMLIFrameElement>('iframe[data-peer]')].find((f) => f.contentWindow === e.source);
			if (!frame?.dataset.peer) return;
			if (e.data?.zerodesk === 'open' && typeof e.data.window === 'string' && peer_can_open(frame.dataset.peer, e.data.window)) {
				const pane = typeof e.data.pane === 'string' ? e.data.pane : undefined;
				const wid = peer_window_id(frame.dataset.peer, e.data.window);
				const was_open = !!apps.open[wid];
				open_peer_app(frame.dataset.peer, e.data.window, typeof e.data.name === 'string' ? e.data.name : undefined, pane, clean_meta(e.data.meta));
				// Settings already open on another pane: move it to the asked one
				if (was_open && pane) document.querySelector<HTMLIFrameElement>(`iframe[data-window="${CSS.escape(wid)}"]`)?.contentWindow?.postMessage({ zerodesk: 'nav', pane }, '*');
			} else if (e.data?.zerodesk === 'icon' && typeof e.data.window === 'string' && peer_can_open(frame.dataset.peer, e.data.window)) {
				// the icon of a window that page asked for, read from its own device
				const w = peer_windows[peer_window_id(frame.dataset.peer, e.data.window)];
				const icon = clean_icon(e.data.icon);
				if (w && icon) w.icon = icon;
			} else if (frame.dataset.window) {
				// the window's own title bar is inside the frame: it reports presses, drags and double-clicks
				const id = frame.dataset.window as AppID;
				if (e.data?.zerodesk === 'close') close_app(id);
				else if (e.data?.zerodesk === 'focus') open_app(id);
				else if (e.data?.zerodesk === 'drag') window_controls[id]?.move_by(Number(e.data.dx) || 0, Number(e.data.dy) || 0);
				else if (e.data?.zerodesk === 'zoom') window_controls[id]?.zoom();
				else if (e.data?.zerodesk === 'resize') window_controls[id]?.resize(Number(e.data.width) || 0, Number(e.data.height) || 0);
				// a window that just loaded asks for the preferences
				else if (e.data?.zerodesk === 'ready') (e.source as Window | null)?.postMessage(prefs_message(), '*');
				// its Terminal's Appearance button: this desktop's own Settings
				else if (e.data?.zerodesk === 'host-settings' && typeof e.data.pane === 'string') open_settings(e.data.pane);
			}
		};
		addEventListener('message', on_message);
		return () => removeEventListener('message', on_message);
	});
	// A window of another device may ask for that device's own windows only:
	// the ones it offers, or one of its apps (dev:/web:), never this desktop's
	// own windows or Launchpad.
	function peer_can_open(peer_id: string, id: string): boolean {
		if (/^(dev|web):[\w.+@-]{1,128}$/.test(id)) return true;
		const p = peer_of(peer_id);
		return !!p && (peer_windows_for(p) as string[]).includes(id);
	}

	// Windows of other devices follow this desktop's light/dark, language and
	// Terminal settings (Embed.svelte): they are this browser's preferences.
	// Downloaded Terminal schemes and fonts live on this device, so only the
	// built-in ones and fonts of this computer are passed on.
	function prefs_message() {
		const builtin_theme = preferences.term_theme === 'zerodesk';
		const builtin_font = preferences.term_font === 'system' || preferences.term_font === 'local';
		return {
			zerodesk: 'prefs',
			scheme: preferences.theme.scheme,
			lang: preferences.lang,
			reduced_motion: preferences.reduced_motion,
			term: {
				...(builtin_theme ? { term_theme: preferences.term_theme } : {}),
				...(builtin_font ? { term_font: preferences.term_font, term_font_local: preferences.term_font_local } : {}),
				term_font_size: preferences.term_font_size,
				term_cursor: preferences.term_cursor,
				term_cursor_blink: preferences.term_cursor_blink,
			},
		};
	}
	$effect(() => {
		const msg = prefs_message();
		for (const f of document.querySelectorAll<HTMLIFrameElement>('iframe[data-peer]')) f.contentWindow?.postMessage(msg, '*');
	});
	$effect(() => {
		if (session.authed) {
			load_web_apps();
			load_peers();
			preload_everything();
		}
	});
</script>

<div bind:this={main_el} class="container">
	<Wallpaper />
	{#if session.authed}
		{#if phone.active}
			<PhoneShell />
		{:else}
			<main>
				<TopBar />
				<WindowsArea />
				<Launchpad />
				<Dock />
				<Tour />
			</main>
		{/if}
		<Banners />
		<DropToInstall />
		<Installer />
		<PasswordSheet />
		<PowerAlert />
		<ContextMenu target_element={main_el} />
		<ContextMenuHost />
	{:else if session.authed === false}
		<Login />
	{/if}
</div>

<style>
	.container {
		height: 100%;
		width: 100%;
	}

	main {
		height: 100%;
		width: 100%;
		display: grid;
		grid-template-rows: auto 1fr auto;
	}
</style>
