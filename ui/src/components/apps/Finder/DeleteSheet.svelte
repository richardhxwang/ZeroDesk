<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import FileGlyph from './FileGlyph.svelte';
	import type { Entry } from './finder_state.svelte.ts';

	// Asked when an item cannot go to the Trash (another filesystem, e.g. a USB stick).
	let { entry, on_cancel, on_delete }: { entry: Entry; on_cancel: () => void; on_delete: () => void } = $props();
</script>

<div class="sheet-backdrop">
	<div class="sheet">
		<FileGlyph name={entry.name} dir={entry.dir} size={44} />
		<h3>{t('finder.confirm_delete', { name: entry.name })}</h3>
		<p>{t('finder.confirm_delete_hint')}</p>
		<div class="buttons">
			<button class="btn" onclick={on_cancel}>{t('finder.cancel')}</button>
			<button class="btn destructive" onclick={on_delete}>{t('finder.delete')}</button>
		</div>
	</div>
</div>

<style>
	/* the buttons' base look is the global .finder .btn rule in Finder.svelte */
	.sheet-backdrop {
		position: absolute;
		inset: 0;
		z-index: 30;
		display: flex;
		justify-content: center;
		background: hsla(0, 0%, 0%, 0.08);
		animation: fade 160ms ease;
	}

	.sheet {
		margin-top: var(--zd-titlebar);
		width: 280px;
		height: max-content;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		padding: 20px 20px 16px;
		border-radius: 0 0 var(--zd-radius-window) var(--zd-radius-window);
		background: var(--zd-window-bg);
		box-shadow: 0 12px 40px hsla(0, 0%, 0%, 0.25);
		text-align: center;
		animation: sheet-down 340ms var(--zd-spring);

		h3 {
			margin-top: 8px;
			font-size: 13px;
			font-weight: 600;
			word-break: break-all;
		}

		p {
			font-size: 12px;
			color: var(--zd-text-secondary);
		}

		.buttons {
			margin-top: 12px;
			width: 100%;
			display: grid;
			grid-template-columns: 1fr 1fr;
			gap: 8px;
		}
	}

	.btn.destructive {
		background: var(--zd-red);
		color: #fff;
	}

	@keyframes fade {
		from {
			opacity: 0;
		}
	}

	@keyframes sheet-down {
		from {
			transform: translateY(-100%);
		}
	}
</style>
