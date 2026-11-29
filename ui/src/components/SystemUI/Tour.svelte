<script module lang="ts">
	import { persisted } from '🍎/state/persisted.svelte.ts';
	import { TOUR_SEEN_KEY } from '🍎/state/session.svelte.ts';

	/** The tour was finished or skipped in this browser (per device address, as
	 *  localStorage is; a hand-off to the device's other address carries it). */
	const seen = persisted(TOUR_SEEN_KEY, false as boolean);
</script>

<script lang="ts">
	// The first-sign-in tour: four places on the desktop, once per browser.
	// Skipped with the close button or Esc; ZeroDesk › ZeroDesk Tour plays it
	// again (menus.ts sends 'zerodesk-tour').
	import { driver, type Driver, type DriveStep } from 'driver.js';
	import 'driver.js/dist/driver.css';
	import { onMount } from 'svelte';
	import { admin } from '🍎/state/admin.svelte.ts';
	import { devices } from '🍎/state/devices.svelte.ts';
	import { is_dock_hidden } from '🍎/state/dock.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import { installer } from '🍎/state/installer.svelte.ts';
	import { launchpad } from '🍎/state/launchpad.svelte.ts';
	import { menubar_state } from '🍎/state/menubar.svelte.ts';
	import { power } from '🍎/state/power.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { https_move, tour_running } from '🍎/state/session.svelte.ts';

	/** Wait this long after the desktop settles, so windows opened at sign-in are in place. */
	const SETTLE_MS = 1200;
	/** Start without the device list if it has not come by then. */
	const DEVICES_WAIT_MS = 6000;
	/** Start even if the move to the HTTPS name is still pending by then (a
	 *  certificate that is slow to come): the move then waits for the tour. */
	const MOVE_WAIT_MS = 150_000;
	// a sheet, alert or panel of the desktop or of a window (never the tour's own popover)
	const MODAL = '[role="dialog"]:not(.driver-popover), [role="alertdialog"], dialog[open]';

	let tour: Driver | null = null;
	/** unmounting (the phone layout took over): ending the tour then does not count as seen */
	let leaving = false;
	// a browser signed in over HTTP stays on this address: decided once the
	// move to the HTTPS name is no longer pending, so the tour is not cut off
	// by it (the page moving on starts it at the new address, or carries a
	// tour finished here along). A move that takes longer waits for the tour.
	let staying = $state(false);
	let devices_waited = $state(false);
	let retry = $state(0);

	let moved = false;
	https_move.then(
		(how) => {
			moved = how === 'moving';
			staying = !moved;
		},
		() => (staying = true),
	);
	const move_timer = setTimeout(() => (staying = !moved), MOVE_WAIT_MS);
	const devices_timer = setTimeout(() => (devices_waited = true), DEVICES_WAIT_MS);

	const blocked = $derived(
		admin.open || installer.open || !!power.ask || !!power.phase || launchpad.open || is_dock_hidden.value || !!menubar_state.active,
	);

	// first sign-in in this browser: start once nothing else is in front
	$effect(() => {
		void retry;
		if (seen.value || tour || !staying || blocked || !(devices.loaded || devices_waited)) return;
		const timer = setTimeout(() => {
			if (document.querySelector(MODAL)) retry++;
			else start();
		}, SETTLE_MS);
		return () => clearTimeout(timer);
	});

	onMount(() => {
		const replay = () => {
			if (tour) return;
			menubar_state.active = '';
			// after the menu that asked has closed
			requestAnimationFrame(start);
		};
		window.addEventListener('zerodesk-tour', replay);
		return () => {
			window.removeEventListener('zerodesk-tour', replay);
			clearTimeout(devices_timer);
			clearTimeout(move_timer);
			leaving = true;
			tour?.destroy();
		};
	});

	const shown = (sel: string) => {
		const el = document.querySelector<HTMLElement>(sel);
		const r = el?.getBoundingClientRect();
		return !!r && r.width > 0 && r.height > 0 && r.bottom > 0 && r.top < innerHeight;
	};

	/** Only the places this desktop has: no step ever highlights nothing. */
	function build_steps(): DriveStep[] {
		const app_store =
			document.querySelector<HTMLElement>('[data-dock-app="appstore"]') ??
			document.querySelector<HTMLElement>('[data-dock-app^="peer:"][data-dock-app$=":appstore"]');
		const places: { sel: string; key: string; side: 'top' | 'bottom'; radius: number }[] = [
			{ sel: '[data-tour="dock"]', key: 'dock', side: 'top', radius: 24 },
			{ sel: '[data-menu="devices"]', key: 'devices', side: 'bottom', radius: 9 },
			{ sel: '[data-dock-app="settings"] .icon', key: 'connect', side: 'top', radius: 15 },
			...(app_store?.dataset.dockApp
				? [{ sel: `[data-dock-app="${CSS.escape(app_store.dataset.dockApp)}"] .icon`, key: 'store', side: 'top' as const, radius: 15 }]
				: []),
		];
		return places
			.filter((p) => shown(p.sel))
			.map((p, i) => ({
				element: p.sel,
				data: { radius: p.radius },
				popover: {
					title: t(`tour.${p.key}_title` as MsgKey),
					description: t(`tour.${p.key}_body` as MsgKey),
					side: p.side,
					align: p.key === 'devices' ? 'start' : 'center',
					// the first step has nothing to go back to
					showButtons: i === 0 ? ['next', 'close'] : ['next', 'previous', 'close'],
				},
			}));
	}

	function start() {
		if (tour) return;
		const steps = build_steps();
		if (!steps.length) {
			seen.value = true;
			return;
		}
		const reduced = preferences.reduced_motion || matchMedia('(prefers-reduced-motion: reduce)').matches;
		const dark = preferences.theme.scheme === 'dark';
		tour = driver({
			steps,
			animate: !reduced,
			duration: 220,
			overlayColor: '#000',
			overlayOpacity: dark ? 0.5 : 0.32,
			stagePadding: 4,
			stageRadius: 12,
			popoverOffset: 12,
			popoverClass: 'zd-tour',
			// the highlighted place is shown, not used: Next moves on
			disableActiveInteraction: true,
			overlayClickBehavior: 'none',
			allowClose: true,
			smoothScroll: false,
			scrollIntoView: false,
			showProgress: steps.length > 1,
			progressText: t('tour.progress', { current: '{{current}}', total: '{{total}}' }),
			nextBtnText: t('tour.next'),
			prevBtnText: t('tour.back'),
			doneBtnText: t('tour.done'),
			onHighlightStarted: (_el, step, { driver: d }) => {
				const radius = step.data?.radius;
				if (typeof radius === 'number' && d.getConfig().stageRadius !== radius) d.setConfig({ ...d.getConfig(), stageRadius: radius });
			},
			onPopoverRender: (pop) => {
				pop.closeButton.setAttribute('aria-label', t('tour.close'));
				pop.closeButton.innerHTML =
					'<svg viewBox="0 0 12 12" width="10" height="10" aria-hidden="true"><path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>';
			},
			// finished, closed or Esc: all count as seen
			onDestroyed: () => {
				tour = null;
				if (!leaving) seen.value = true;
				tour_running(false, !leaving);
			},
		});
		tour_running(true);
		tour.drive();
	}
</script>

<style>
	:global(.driver-popover.zd-tour) {
		box-sizing: border-box;
		min-width: 0;
		width: max-content;
		max-width: min(300px, calc(100vw - 32px));
		padding: 20px;
		border-radius: 18px;
		font-family: var(--system-font-family);
		color: var(--zd-text);
		background: var(--zd-window-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 18px 50px hsla(0, 0%, 0%, 0.28);
	}

	:global(.driver-popover.zd-tour .driver-popover-title) {
		/* clear of the close button */
		padding-inline-end: 28px;
		font-size: 15px;
		font-weight: 600;
		line-height: 1.3;
		color: var(--zd-text);
	}

	:global(.driver-popover.zd-tour .driver-popover-description) {
		margin-top: 6px;
		font-size: 13px;
		line-height: 1.5;
		color: var(--zd-text-secondary);
		overflow-wrap: anywhere;
	}

	:global(.driver-popover.zd-tour .driver-popover-close-btn) {
		top: 14px;
		right: 14px;
		width: 24px;
		height: 24px;
		display: grid;
		place-items: center;
		border-radius: 12px;
		color: var(--zd-text-tertiary);
		transition:
			color 120ms ease,
			background-color 120ms ease;
	}

	:global(.driver-popover.zd-tour .driver-popover-close-btn:hover),
	:global(.driver-popover.zd-tour .driver-popover-close-btn:focus-visible) {
		color: var(--zd-text);
		background: var(--zd-hover);
	}

	:global(.driver-popover.zd-tour .driver-popover-footer) {
		margin-top: 18px;
		gap: 12px;
	}

	:global(.driver-popover.zd-tour .driver-popover-progress-text) {
		font-size: 12px;
		color: var(--zd-text-tertiary);
		white-space: nowrap;
	}

	:global(.driver-popover.zd-tour .driver-popover-navigation-btns) {
		gap: 12px;
	}

	:global(.driver-popover.zd-tour .driver-popover-navigation-btns button + button) {
		margin-inline-start: 0;
	}

	:global(.driver-popover.zd-tour .driver-popover-footer-btn) {
		height: 28px;
		padding: 0 14px;
		border: 0;
		border-radius: 14px;
		display: inline-flex;
		align-items: center;
		font-family: inherit;
		font-size: 13px;
		font-weight: 500;
		line-height: 1;
		white-space: nowrap;
		text-shadow: none;
		color: var(--zd-text);
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		transition: filter 120ms ease;
	}

	:global(.driver-popover.zd-tour .driver-popover-footer-btn:hover) {
		filter: brightness(0.96);
	}

	:global(.driver-popover.zd-tour .driver-popover-footer-btn:focus-visible) {
		box-shadow: var(--system-focus-outline);
	}

	:global(.driver-popover.zd-tour .driver-popover-next-btn) {
		color: var(--system-color-primary-contrast);
		background: var(--system-color-primary);
		box-shadow: none;
	}

	:global(.driver-popover.zd-tour .driver-popover-arrow) {
		border-width: 6px;
		border-color: var(--zd-window-bg);
	}

	:global(.driver-popover.zd-tour .driver-popover-arrow-side-left) {
		border-color: transparent transparent transparent var(--zd-window-bg);
	}

	:global(.driver-popover.zd-tour .driver-popover-arrow-side-right) {
		border-color: transparent var(--zd-window-bg) transparent transparent;
	}

	:global(.driver-popover.zd-tour .driver-popover-arrow-side-top) {
		border-color: var(--zd-window-bg) transparent transparent transparent;
	}

	:global(.driver-popover.zd-tour .driver-popover-arrow-side-bottom) {
		border-color: transparent transparent var(--zd-window-bg) transparent;
	}

	@media (prefers-reduced-motion: reduce) {
		:global(.driver-popover.zd-tour),
		:global(.driver-popover.zd-tour *) {
			transition: none;
		}
	}
</style>
