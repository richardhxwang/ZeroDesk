<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { pick_theme, presets, shown_theme, trial, type Mode } from '🍎/state/presets.svelte.ts';
	import { ZERODESK } from './schemes.ts';

	// Settings › Terminal › Colours: the built-in scheme and the downloadable ones.
	// Picking one not on the device only shows it in the preview (TermPreview
	// asks before downloading); the mark follows the scheme the preview shows.

	const shown = $derived(shown_theme());
</script>

{#snippet swatch(preview: Partial<Record<Mode, string[]>>)}
	{#each ['light', 'dark'] as const as mode (mode)}
		{@const c = preview[mode]}
		{#if c}
			<span class="half {mode}" class:whole={!preview.light || !preview.dark} style:background={c[0]}>
				<span class="bars">
					<i style:background={c[5]}></i><i style:background={c[3]}></i><i style:background={c[6]}></i>
					<i class="long" style:background={c[1]}></i>
				</span>
			</span>
		{/if}
	{/each}
{/snippet}

{#snippet cloud(id: string, installed: boolean)}
	{#if presets.busy[id]}
		<span class="spinner" aria-label="…"></span>
	{:else if !installed}
		<i class="f7-icons cloud" aria-hidden="true">cloud_download</i>
	{/if}
{/snippet}

<h2>{t('settings.term_colors')}</h2>
<div class="themes">
	<button class="theme" class:on={shown === 'zerodesk'} onclick={() => pick_theme('zerodesk')}>
		<span class="swatch">{@render swatch(ZERODESK)}</span>
		<span class="cap"><b>ZeroDesk</b></span>
	</button>
	{#each presets.themes as th (th.id)}
		<button
			class="theme"
			class:on={shown === th.id}
			class:trial={trial.pending?.id === th.id}
			onclick={() => pick_theme(th.id)}
			title={presets.failed[th.id] ?? th.name}
		>
			<span class="swatch">
				{@render swatch(th.preview)}
				{@render cloud(th.id, th.installed)}
			</span>
			<span class="cap"
				><b>{th.name}</b>{#if presets.failed[th.id]}<small class="err">{t('settings.download_failed')}</small>{/if}</span
			>
		</button>
	{:else}
		{#if !presets.loaded}{#each [0, 1, 2, 3, 4, 5, 6] as i (i)}<span class="theme ghost"><span class="swatch"></span></span>{/each}{/if}
	{/each}
</div>

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	h2,
	.themes {
		flex: none;
	}

	h2 {
		margin: 6px 4px -4px;
		font-size: 13px;
		font-weight: 600;
	}

	.themes {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
		gap: 14px 12px;
		padding: 4px 2px;
	}

	.theme {
		display: flex;
		flex-direction: column;
		/* buttons centre their content: keep swatches level when a name wraps */
		justify-content: flex-start;
		align-items: stretch;
		gap: 6px;
		min-width: 0;
		padding: 0;
		text-align: left;

		.swatch {
			position: relative;
			height: 58px;
			border-radius: 9px;
			overflow: hidden;
			box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
			transition: box-shadow 180ms ease;

			/* light variant on the left, dark on the right, split on a slant */
			.half {
				position: absolute;
				inset: 0;

				&.light:not(.whole) {
					clip-path: polygon(0 0, 64% 0, 40% 100%, 0 100%);
				}
				&.dark:not(.whole) {
					clip-path: polygon(64% 0, 100% 0, 100% 100%, 40% 100%);

					.bars {
						left: auto;
						right: 9px;
					}
				}
			}

			/* the hairline sits above the halves */
			&::after {
				content: '';
				position: absolute;
				inset: 0;
				border-radius: inherit;
				box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
				pointer-events: none;
			}
		}

		&.on .swatch {
			box-shadow:
				0 0 0 2px var(--zd-window-bg),
				0 0 0 4px var(--zd-text);
		}

		/* picked, not downloaded yet */
		&.trial .swatch {
			box-shadow:
				0 0 0 2px var(--zd-window-bg),
				0 0 0 4px var(--zd-text-tertiary);
		}

		&.ghost .swatch {
			background: var(--zd-hover);
		}

		.bars {
			position: absolute;
			left: 10px;
			width: 46px;
			top: 14px;
			display: flex;
			flex-wrap: wrap;
			gap: 5px;

			i {
				height: 5px;
				width: 12px;
				border-radius: 3px;
			}

			.long {
				width: 44px;
				opacity: 0.85;
			}
		}

		.cap {
			display: flex;
			flex-direction: column;
			gap: 1px;
			padding: 0 2px;
			min-width: 0;

			/* one line: names are kept short enough to fit, never cut off */
			b {
				font-size: 12px;
				font-weight: 500;
				line-height: 1.3;
				white-space: nowrap;
			}

			small {
				font-size: 11px;
				color: var(--zd-text-tertiary);
			}
		}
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
	}

	@keyframes spin {
		to {
			transform: rotate(1turn);
		}
	}

	.err {
		color: var(--zd-red) !important;
	}
</style>
