<script lang="ts">
	import { api_error } from '🍎/lib/api.ts';
	import { devpath } from '🍎/lib/base.ts';
	import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
	import { store_state } from '🍎/state/appstore.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { fh, load_status } from './flathub.svelte.ts';

	// Flathub apps need the flatpak command. Without it, the store offers to
	// install the distribution's package (as the administrator) and to add
	// Flathub for this user (POST /api/flathub/setup).
	let running = $state(false);

	async function setup() {
		running = true;
		try {
			const res = await as_admin(
				async (password) => {
					const r = await fetch(devpath('/api/flathub/setup'), {
						method: 'POST',
						headers: { 'Content-Type': 'application/json' },
						body: JSON.stringify({ password }),
					});
					if (!r.ok) throw await api_error(r);
					return r;
				},
				{ title: t('admin.install_title'), action: t('admin.install_ok'), app: { name: 'Flatpak' }, source: 'App Store', short: t('phone.install') },
			);
			const log = await res.text();
			const exit = /\[exit\] (.*)\s*$/.exec(log.trim())?.[1];
			if (exit !== '0') throw new Error(exit || t('store.failed'));
		} catch (e) {
			if (!(e instanceof Cancelled)) store_state.alert = { title: t('store.flatpak_failed'), message: (e as Error).message };
		} finally {
			running = false;
			load_status().catch(() => {});
		}
	}
</script>

<div class="setup">
	<span class="tile"><i class="f7-icons">cube_box</i></span>
	<h2>Flatpak</h2>
	{#if running}
		<span class="ring" title={t('store.installing')}>
			<svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true"><circle cx="12" cy="12" r="10" class="track" /><circle cx="12" cy="12" r="10" class="fill" /></svg>
		</span>
	{:else}
		<button class="get" disabled={!fh.status?.package_manager} onclick={setup}>{t('store.install_flatpak')}</button>
	{/if}
</div>

<style>
	.setup {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 12px;
		padding: 64px 0 24px;
		text-align: center;
	}

	.tile {
		display: grid;
		place-items: center;
		width: 72px;
		height: 72px;
		border-radius: 16px;
		font-size: 38px;
		color: var(--zd-text-secondary);
		background: var(--zd-hover);
		box-shadow: 0 0 0 0.5px var(--zd-hairline);

		.f7-icons {
			font-size: inherit;
			line-height: 1;
			font-style: normal;
		}
	}

	h2 {
		margin: 0;
		font-size: 20px;
		font-weight: 700;
	}

	/* GetButton's capsule */
	.get {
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
		display: grid;
		place-items: center;
		height: 26px;
		color: var(--system-color-primary);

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
			stroke-dashoffset: 50;
			transform-origin: center;
			animation: spin 900ms linear infinite;
		}
	}

	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
</style>
