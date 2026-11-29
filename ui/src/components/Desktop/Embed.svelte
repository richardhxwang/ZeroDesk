<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED, tell_host } from '🍎/lib/base.ts';
	import { apps, device_windows, is_device_window, is_web_window, load_web_apps, settings_nav, web_windows } from '🍎/state/apps.svelte.ts';
	import { check_session, session } from '🍎/state/session.svelte.ts';
	import { LANGS, preferences, type Lang } from '🍎/state/preferences.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import AppNexus from '../apps/AppNexus.svelte';
	import Banners from '../SystemUI/Banners.svelte';
	import Installer from '../SystemUI/Installer.svelte';
	import PasswordSheet from '../SystemUI/PasswordSheet.svelte';
	import ContextMenuHost from './ContextMenuHost.svelte';

	// One window of this device inside another device's desktop (PeerApp.svelte
	// there loads /d/<id>/?embed=<window id>). Only the window's content shows;
	// the desktop around it draws the frame, and windows this one opens are
	// handed to it (apps.svelte.ts open_in_host).
	const params = new URLSearchParams(location.search);
	const name = params.get('name') ?? '';
	// This page runs sandboxed, with no storage: the desktop around it passes
	// its appearance and language here, and later changes by message.
	const scheme = params.get('scheme');
	if (scheme === 'light' || scheme === 'dark') preferences.theme.scheme = scheme;
	const lang = params.get('lang');
	if (lang && LANGS.some((l) => l.value === lang)) preferences.lang = lang as Lang;
	// Settings opened at one pane (from a Terminal's Appearance button, say)
	if (EMBED === 'settings' && params.get('pane')) settings_nav.pane = params.get('pane')!;
	if (is_device_window(EMBED)) device_windows[EMBED] = { app: EMBED.slice(4), name };
	if (is_web_window(EMBED)) web_windows[EMBED] = {};
	// this page is that one window, open from the start; close_app marks it closed
	apps.open[EMBED] = true;
	apps.active = EMBED;

	let root = $state<HTMLElement>();

	onMount(() => {
		check_session();
		// the desktop's light/dark and language changes (Desktop.svelte), from it only
		const on_message = (e: MessageEvent) => {
			if (e.source !== window.parent) return;
			const v = e.data;
			if (v?.zerodesk === 'nav' && EMBED === 'settings' && typeof v.pane === 'string') settings_nav.pane = v.pane;
			if (v?.zerodesk !== 'prefs') return;
			if ((v.scheme === 'light' || v.scheme === 'dark') && v.scheme !== preferences.theme.scheme) preferences.theme.scheme = v.scheme;
			if (typeof v.lang === 'string' && v.lang !== preferences.lang && LANGS.some((l) => l.value === v.lang)) preferences.lang = v.lang as Lang;
			if (typeof v.reduced_motion === 'boolean') preferences.reduced_motion = v.reduced_motion;
			// only the known Terminal settings, each of its own type
			const term = v.term && typeof v.term === 'object' ? v.term : {};
			for (const k of ['term_theme', 'term_font', 'term_font_local', 'term_cursor'] as const) if (typeof term[k] === 'string') (preferences[k] as string) = term[k];
			if (typeof term.term_font_size === 'number' && term.term_font_size >= 8 && term.term_font_size <= 40) preferences.term_font_size = term.term_font_size;
			if (typeof term.term_cursor_blink === 'boolean') preferences.term_cursor_blink = term.term_cursor_blink;
		};
		addEventListener('message', on_message);
		tell_host('ready');

		// The desktop around this page draws the window but cannot see presses
		// inside it: tell it, so the window comes to the front, and moves when
		// its title bar (drawn here) is dragged or double-clicked.
		const on_title_bar = (t: EventTarget | null) => {
			const el = t as HTMLElement | null;
			return !!el?.closest?.('.app-window-drag-handle') && !el.closest('button, input, label, a, select');
		};
		const on_down = (e: PointerEvent) => {
			tell_host('focus');
			if (e.button !== 0 || !on_title_bar(e.target)) return;
			const el = e.target as HTMLElement;
			el.setPointerCapture(e.pointerId);
			let x = e.screenX;
			let y = e.screenY;
			const move = (ev: PointerEvent) => {
				tell_host('drag', { dx: ev.screenX - x, dy: ev.screenY - y });
				x = ev.screenX;
				y = ev.screenY;
			};
			const up = () => {
				el.removeEventListener('pointermove', move);
				el.removeEventListener('pointerup', up);
				el.removeEventListener('pointercancel', up);
			};
			el.addEventListener('pointermove', move);
			el.addEventListener('pointerup', up);
			el.addEventListener('pointercancel', up);
		};
		const on_dbl = (e: MouseEvent) => on_title_bar(e.target) && tell_host('zoom');
		addEventListener('pointerdown', on_down, true);
		addEventListener('dblclick', on_dbl, true);
		return () => {
			removeEventListener('message', on_message);
			removeEventListener('pointerdown', on_down, true);
			removeEventListener('dblclick', on_dbl, true);
		};
	});

	// which device apps have a web window: Finder and Apps decide how to open an app by it
	$effect(() => {
		if (session.authed) load_web_apps();
	});
</script>

<div class="embed" bind:this={root}>
	{#if session.authed}
		<!-- once the window closed itself (its last terminal tab ended) the desktop around it removes the frame -->
		{#if apps.open[EMBED]}
			<AppNexus app_id={EMBED} is_being_dragged={false} />
		{/if}
		<Banners />
		<Installer />
		<PasswordSheet />
		<ContextMenuHost />
	{:else if session.authed === false}
		<p class="refused">{t('devices.refused')}</p>
	{/if}
</div>

<style>
	.embed {
		position: fixed;
		inset: 0;
		overflow: hidden;
		background: var(--zd-window-bg);
	}

	.refused {
		height: 100%;
		display: grid;
		place-items: center;
		padding: 24px;
		text-align: center;
	}
</style>
