<script lang="ts">
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { download_pending, local_font_available, pick_font, presets, remove_downloaded, trial } from '🍎/state/presets.svelte.ts';

	// Settings › Terminal › Font: the system font, the downloadable ones and a font installed on the computer.
	// Picking one not on the device asks first, under its row; downloaded ones can be removed.

	const local_missing = $derived(
		preferences.term_font === 'local' && !!preferences.term_font_local.trim() && !local_font_available(preferences.term_font_local),
	);
</script>

{#snippet cloud(id: string, installed: boolean)}
	{#if presets.busy[id]}
		<span class="spinner" aria-label="…"></span>
	{:else if !installed}
		<i class="f7-icons cloud" aria-hidden="true">cloud_download</i>
	{/if}
{/snippet}

<h2>{t('settings.term_font')}</h2>
<div class="card">
	<button class="row pick" onclick={() => pick_font('system')}>
		<span class="grow"><span class="name">{t('settings.term_font_system')}</span></span>
		{#if preferences.term_font === 'system'}<i class="f7-icons check">checkmark_alt</i>{/if}
	</button>
	{#each presets.fonts as f (f.id)}
		<div class="row pick" role="button" tabindex="0" onclick={() => pick_font(f.id)} onkeydown={(e) => e.key === 'Enter' && pick_font(f.id)}>
			<span class="grow">
				<span class="name">{f.name}</span>
				{#if presets.failed[f.id]}<small class="err">{t('settings.download_failed')}</small>
				{:else if f.nerd}<small>{t('settings.term_nerd')}</small>{/if}
			</span>
			{#if f.installed}
				<button class="link" onclick={(e) => (e.stopPropagation(), remove_downloaded('font', f.id))}>{t('settings.remove')}</button>
			{/if}
			{#if !f.installed && !presets.busy[f.id]}<span class="size">{format_bytes(f.size)}</span>{/if}
			{@render cloud(f.id, f.installed)}
			{#if preferences.term_font === f.id}<i class="f7-icons check">checkmark_alt</i>{/if}
		</div>
		{#if trial.pending?.kind === 'font' && trial.pending.id === f.id}
			{@const busy = !!presets.busy[f.id]}
			<div class="row sub">
				<span class="grow"><small>{t('settings.font_preview_later')}</small></span>
				<!-- .pane takes no box; it brings Settings' shared buttons (settings.css) -->
				<span class="pane"
					><span class="acts">
						<button class="btn" onclick={() => (trial.pending = null)} disabled={busy}>{t('settings.cancel')}</button>
						<button class="btn primary" onclick={download_pending} disabled={busy}>
							{#if busy}<span class="spinner" aria-hidden="true"></span>{/if}{t('settings.download_use')}
						</button>
					</span></span
				>
			</div>
		{/if}
	{/each}
	<div class="row pick local" role="button" tabindex="0" onclick={() => pick_font('local')} onkeydown={(e) => e.key === 'Enter' && pick_font('local')}>
		<span class="grow">
			<span class="name">{t('settings.term_font_local')}</span>
			<input
				bind:value={preferences.term_font_local}
				placeholder={t('settings.term_font_local_ph')}
				spellcheck="false"
				autocomplete="off"
				onfocus={() => (preferences.term_font = 'local')}
			/>
			{#if local_missing}<small>{t('settings.term_font_missing')}</small>{/if}
		</span>
		{#if preferences.term_font === 'local'}<i class="f7-icons check">checkmark_alt</i>{/if}
	</div>
</div>

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	h2,
	.card {
		flex: none;
	}

	h2 {
		margin: 6px 4px -4px;
		font-size: 13px;
		font-weight: 600;
	}

	/* the "not on the device yet" mark: present, quiet */
	.cloud {
		position: absolute;
		right: 7px;
		bottom: 6px;
		font-size: 13px;
		color: #fff;
		opacity: 0.7;
		mix-blend-mode: difference;
	}

	.row .cloud {
		position: static;
		mix-blend-mode: normal;
		color: var(--zd-text-tertiary);
		opacity: 1;
	}

	.spinner {
		position: absolute;
		right: 7px;
		bottom: 7px;
		width: 12px;
		height: 12px;
		border-radius: 50%;
		border: 1.5px solid hsla(0, 0%, 50%, 0.35);
		border-top-color: var(--zd-text);
		animation: spin 800ms linear infinite;

		.row & {
			position: static;
		}
	}

	@keyframes spin {
		to {
			transform: rotate(1turn);
		}
	}

	.card {
		border-radius: 12px;
		background: var(--zd-hover);
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline);
		padding: 0 14px;
	}

	.row {
		display: flex;
		align-items: center;
		gap: 12px;
		width: 100%;
		min-height: 44px;
		padding: 6px 0;
		font-size: 13px;
		text-align: left;
		justify-content: flex-start;

		& + .row {
			box-shadow: 0 -0.5px 0 var(--zd-hairline);
		}

		&.pick {
			cursor: default;
		}
	}

	.grow {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;

		small {
			font-size: 11px;
			color: var(--zd-text-tertiary);
		}
	}

	.name {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.local input {
		margin-top: 4px;
		width: min(100%, 280px);
		height: 26px;
		padding: 0 9px;
		/* no browser default inset border */
		border: 0;
		outline: 0;
		border-radius: 6px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		font: inherit;
		font-size: 12px;
		color: var(--zd-text);
		transition: box-shadow 160ms ease;

		&:focus {
			box-shadow:
				var(--zd-control-shadow),
				0 0 0 2px var(--zd-hairline-strong);
		}
	}

	/* under a font row: confirm the download */
	.row.sub {
		flex-wrap: wrap;
		row-gap: 8px;
		animation: confirm-in 220ms var(--zd-ease-out);

		/* never cut: on a narrow window the buttons move to a line of their own */
		.grow {
			flex: 1 0 auto;
		}

		small {
			color: var(--zd-text-secondary);
			font-size: 12px;
			white-space: nowrap;
		}

		.acts {
			display: flex;
			gap: 12px;
			margin-left: auto;
		}

		/* Settings' buttons, laid out to hold a spinner */
		.btn {
			display: inline-flex;
			align-items: center;
			gap: 6px;
			flex: none;
			white-space: nowrap;
		}
	}

	@keyframes confirm-in {
		from {
			opacity: 0;
			transform: translateY(-4px);
		}
	}

	.size {
		font-size: 11px;
		color: var(--zd-text-tertiary);
		font-variant-numeric: tabular-nums;
	}

	.check {
		font-size: 14px;
		font-weight: 600;
	}

	.link {
		font-size: 12px;
		color: var(--zd-text-secondary);
		padding: 2px 4px;
	}

	.err {
		color: var(--zd-red) !important;
	}
</style>
