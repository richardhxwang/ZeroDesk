<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { store_state } from '🍎/state/appstore.svelte.ts';

	// a failed install: a macOS-style alert over the window, not a line that pushes the page down
	let { alert }: { alert: { title: string; message: string } } = $props();
</script>

<div class="alert-layer" role="presentation">
	<div class="alert" role="alertdialog" aria-label={alert.title}>
		<b>{alert.title}</b>
		<p>{alert.message}</p>
		<button class="alert-btn" onclick={() => (store_state.alert = null)}>{t('installer.ok')}</button>
	</div>
</div>

<style>
	.alert-layer {
		position: absolute;
		inset: 0;
		z-index: 40;
		display: grid;
		place-items: center;
		padding: 16px;
		background: hsla(0, 0%, 0%, 0.12);
		animation: fade-in 160ms ease;
	}

	.alert {
		width: min(260px, 100%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 8px;
		padding: 22px 18px 18px;
		border-radius: 22px;
		background: var(--zd-window-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 20px 60px hsla(0, 0%, 0%, 0.3);
		text-align: center;

		b {
			font-size: 13px;
			font-weight: 700;
			line-height: 1.35;
			overflow-wrap: anywhere;
		}

		p {
			margin: 0;
			font-size: 11px;
			line-height: 1.45;
			color: var(--zd-text-secondary);
			overflow-wrap: anywhere;
		}
	}

	.alert-btn {
		width: 100%;
		height: 28px;
		margin-top: 10px;
		border-radius: 14px;
		font-size: 13px;
		font-weight: 500;
		color: var(--system-color-primary-contrast);
		background: var(--system-color-primary);
	}

	@keyframes fade-in {
		from {
			opacity: 0;
		}
	}
</style>
