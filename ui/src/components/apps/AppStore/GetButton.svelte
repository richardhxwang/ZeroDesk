<script module lang="ts">
	import { open_device_app } from '🍎/state/apps.svelte.ts';
	import { enqueue, store_kind, type StoreApp } from '🍎/state/appstore.svelte.ts';
	import { title } from './catalog.ts';
	import { fh } from './flathub.svelte.ts';

	// ---- Get / Update / Open ----

	export const get = (a: StoreApp) => enqueue(a, title(a));
	export const uninstall = (a: StoreApp) => enqueue(a, title(a), 'uninstall');

	/** Flathub apps open in the computer's own desktop session, if it has one */
	const no_session = () => store_kind() === 'flathub' && fh.status?.graphical_session === false;

	function open(a: StoreApp) {
		if (a.desktop_id) open_device_app({ id: a.desktop_id, name: title(a) });
	}
</script>

<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { cancel_queued, store_state } from '🍎/state/appstore.svelte.ts';

	let { app: a }: { app: StoreApp } = $props();

	const task = $derived(store_state.tasks[a.id]);
</script>

{#if task?.phase === 'queued'}
	<!-- waiting for the install before it; a click takes it out of the queue -->
	<button class="get queued" title={t('store.cancel_waiting')} onclick={(e) => (e.stopPropagation(), cancel_queued(a.id))}>{t('store.waiting')}</button>
{:else if task && task.phase !== 'auth'}
	<!-- the Mac App Store's ring: it fills with the download and install;
	     a short spinning arc only until the first progress arrives -->
	<span class="ring" class:spin={task.phase === 'waiting'} title={task.step ? t('store.step', { name: task.step }) : t('store.installing')} style:--p={task.phase === 'waiting' ? 0.2 : task.pct}>
		<svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true">
			<circle cx="12" cy="12" r="10" class="track" />
			<circle cx="12" cy="12" r="10" class="fill" />
			<rect x="8.5" y="8.5" width="7" height="7" rx="1.2" />
		</svg>
	</span>
{:else if task}
	<!-- waiting for the password: the button stays, the ring comes after -->
	<button class="get" disabled>{a.update ? t('store.update') : t('store.get')}</button>
{:else if a.update}
	<button class="get" onclick={(e) => (e.stopPropagation(), get(a))}>{t('store.update')}</button>
{:else if a.installed}
	<button class="get" disabled={!a.desktop_id || no_session()} title={no_session() ? t('store.no_session') : undefined} onclick={(e) => (e.stopPropagation(), open(a))}>{t('store.open')}</button>
{:else}
	<button class="get" onclick={(e) => (e.stopPropagation(), get(a))}>{t('store.get')}</button>
{/if}

<style>
	/* the App Store's capsule button (the window's "Update All" has a copy of these rules) */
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
	}

	.ring {
		flex: none;
		display: grid;
		place-items: center;
		width: 64px;
		height: 26px;
		color: var(--system-color-primary);

		svg {
			overflow: visible;
		}

		circle {
			fill: none;
			stroke-width: 2.4;
		}

		.track {
			stroke: var(--zd-hover);
		}

		.fill {
			stroke: currentColor;
			stroke-linecap: round;
			stroke-dasharray: 62.8;
			stroke-dashoffset: calc(62.8 * (1 - var(--p)));
			transform: rotate(-90deg);
			transform-origin: center;
			transition: stroke-dashoffset 200ms linear;
		}

		rect {
			fill: currentColor;
		}

		&.spin .fill {
			animation: spin 900ms linear infinite;
		}
	}

	.get.queued {
		font-weight: 500;
		color: var(--zd-text-secondary);
	}

	@keyframes spin {
		to {
			transform: rotate(270deg);
		}
	}
</style>
