<script lang="ts">
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import {
		download_pending,
		font_family_of,
		presets,
		remove_downloaded,
		shown_theme,
		trial,
		variant_of,
		type Mode,
	} from '🍎/state/presets.svelte.ts';
	import Segmented from '../../common/Segmented.svelte';
	import { MONO, ZERODESK } from './schemes.ts';

	// A few lines of a shell, drawn in the colours, font and cursor the Terminal
	// will use, with its own Light/Dark switch. Under it: what picking a scheme
	// would download (Cancel, Download and Use), or Remove for a downloaded one
	// in use.

	// the scheme shown: the one waiting to be downloaded, or the one in use
	const shown = $derived(presets.themes.find((p) => p.id === shown_theme()));
	const both_modes = $derived(!shown || (!!shown.preview.light && !!shown.preview.dark));
	const colors = $derived((shown && shown.preview[variant_of(shown, trial.preview_mode)]) || ZERODESK[trial.preview_mode]);

	// the preview uses the same font the Terminal will
	let preview_family = $state(MONO);
	$effect(() => {
		const choice = preferences.term_font;
		const local = preferences.term_font_local.trim();
		const font = presets.fonts.find((f) => f.id === choice);
		let live = true;
		if (choice === 'local' && local) preview_family = `"${local.replaceAll('"', '')}", ${MONO}`;
		else if (font?.installed) font_family_of(font).then((f) => live && (preview_family = `"${f}", ${MONO}`), () => live && (preview_family = MONO));
		else preview_family = MONO;
		return () => (live = false);
	});
</script>

<div class="preview-wrap">
	<div class="preview" style:background={colors[0]} style:color={colors[1]} style:font-family={preview_family} style:font-size="{preferences.term_font_size}px">
		<div class="line">
			<span class="seg" style:background={colors[5]} style:color={colors[0]}>&nbsp;~/zerodesk&nbsp;</span><span style:color={colors[5]}
				>{''}</span
			><span style:color={colors[3]}>&nbsp;main</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;ls
		</div>
		<div class="line">
			<span style:color={colors[5]}>apps</span>&nbsp;&nbsp;<span style:color={colors[6]}>docs</span>&nbsp;&nbsp;<span style:color={colors[3]}
				>deploy.sh</span
			>&nbsp;&nbsp;<span style:color={colors[4]}>README.md</span>
		</div>
		<div class="line">
			<span style:color={colors[2]}>✗</span>&nbsp;<span style:color={colors[7]}>0.3s</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;<span
				class="cursor {preferences.term_cursor}"
				style:--c={colors[1]}>&nbsp;</span
			>
		</div>
	</div>
	{#if both_modes}
		<div class="mode {trial.preview_mode}">
			<Segmented
				options={[
					{ value: 'light' as Mode, label: t('settings.light') },
					{ value: 'dark' as Mode, label: t('settings.dark') },
				]}
				value={trial.preview_mode}
				onchange={(v) => (trial.preview_mode = v)}
			/>
		</div>
	{/if}
</div>

<!-- .pane takes no box; it brings Settings' shared buttons (settings.css) -->
<div class="pane">
	{#if trial.pending?.kind === 'theme' && shown}
		{@const busy = !!presets.busy[shown.id]}
		<div class="confirm">
			<span class="what"><b>{shown.name}</b><small>{format_bytes(shown.size)}</small></span>
			<span class="acts">
				<button class="btn" onclick={() => (trial.pending = null)} disabled={busy}>{t('settings.cancel')}</button>
				<button class="btn primary" onclick={download_pending} disabled={busy}>
					{#if busy}<span class="spinner" aria-hidden="true"></span>{/if}{t('settings.download_use')}
				</button>
			</span>
		</div>
	{:else if shown?.installed}
		{@const id = shown.id}
		<div class="confirm">
			<span class="what"><b>{shown.name}</b><small>{t('settings.downloaded')} · {format_bytes(shown.size)}</small></span>
			<span class="acts">
				<button class="btn" onclick={() => remove_downloaded('theme', id)}>{t('settings.remove')}</button>
			</span>
		</div>
	{/if}
</div>

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	.preview-wrap,
	.confirm,
	.preview {
		flex: none;
	}

	.preview-wrap {
		position: relative;
		display: flex;
		flex-direction: column;

		/* the preview's own Light/Dark, top right over the sample; it takes
		   the preview's light or dark colours, not Appearance's */
		.mode {
			position: absolute;
			top: 10px;
			right: 10px;

			&.light {
				--zd-hover: hsla(0, 0%, 0%, 0.06);
				--zd-hairline: hsla(0, 0%, 0%, 0.1);
				--zd-text: #1d1d1f;
				--zd-text-secondary: hsla(0, 0%, 0%, 0.55);
				--zd-control-bg: #fff;
				--zd-control-shadow: 0 0.5px 2px hsla(0, 0%, 0%, 0.18);
			}

			&.dark {
				--zd-hover: hsla(0, 0%, 100%, 0.08);
				--zd-hairline: hsla(0, 0%, 100%, 0.12);
				--zd-text: #f5f5f7;
				--zd-text-secondary: hsla(0, 0%, 100%, 0.6);
				--zd-control-bg: hsla(0, 0%, 100%, 0.2);
				--zd-control-shadow: none;
			}
		}
	}

	/* under the preview: what picking a scheme would download, or remove a downloaded one */
	.confirm {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 12px;
		padding: 10px 12px 10px 16px;
		border-radius: 10px;
		background: var(--zd-hover);
		font-size: 13px;
		animation: confirm-in 220ms var(--zd-ease-out);

		/* not .grow: that one is settings.css's, a column */
		/* never cut: on a narrow window the buttons move to a line of their own */
		.what {
			flex: 1 0 auto;
			display: flex;
			align-items: baseline;
			gap: 8px;

			b {
				font-weight: 500;
				white-space: nowrap;
			}

			small {
				flex: none;
				color: var(--zd-text-secondary);
				font-size: 12px;
				white-space: nowrap;
			}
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

	.spinner {
		width: 12px;
		height: 12px;
		border-radius: 50%;
		border: 1.5px solid hsla(0, 0%, 50%, 0.35);
		border-top-color: currentColor;
		animation: spin 800ms linear infinite;
	}

	@keyframes spin {
		to {
			transform: rotate(1turn);
		}
	}

	@keyframes confirm-in {
		from {
			opacity: 0;
			transform: translateY(-4px);
		}
	}

	.preview {
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 14px 16px;
		border-radius: 12px;
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline);
		line-height: 1.35;
		white-space: nowrap;
		overflow: hidden;
		transition:
			background-color 260ms ease,
			color 260ms ease;
	}

	.line {
		overflow: hidden;
		text-overflow: clip;
	}

	.seg {
		border-radius: 3px 0 0 3px;
	}

	.cursor {
		display: inline-block;
		width: 0.6em;

		&.block {
			background: var(--c);
		}
		&.bar {
			box-shadow: inset 2px 0 0 var(--c);
		}
		&.underline {
			box-shadow: inset 0 -2px 0 var(--c);
		}
	}
</style>
