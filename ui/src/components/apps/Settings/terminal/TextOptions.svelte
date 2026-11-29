<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { preferences, type CursorStyle } from '🍎/state/preferences.svelte.ts';
	import Segmented from '../../common/Segmented.svelte';
	import Switch from './Switch.svelte';

	// Settings › Terminal: text size and cursor.

	const step_size = (d: number) => (preferences.term_font_size = Math.min(20, Math.max(10, preferences.term_font_size + d)));
</script>

<div class="card">
	<div class="row">
		<span class="grow">{t('settings.term_size')}</span>
		<div class="stepper">
			<button aria-label="-" onclick={() => step_size(-1)} disabled={preferences.term_font_size <= 10}>−</button>
			<span class="num">{preferences.term_font_size}</span>
			<button aria-label="+" onclick={() => step_size(1)} disabled={preferences.term_font_size >= 20}>+</button>
		</div>
	</div>
	<div class="row">
		<span class="grow">{t('settings.term_cursor')}</span>
		<Segmented
			options={[
				{ value: 'block' as CursorStyle, label: t('settings.cursor_block') },
				{ value: 'bar' as CursorStyle, label: t('settings.cursor_bar') },
				{ value: 'underline' as CursorStyle, label: t('settings.cursor_underline') },
			]}
			value={preferences.term_cursor}
			onchange={(v) => (preferences.term_cursor = v)}
		/>
	</div>
	<div class="row">
		<span class="grow">{t('settings.term_blink')}</span>
		<Switch
			on={preferences.term_cursor_blink}
			label={t('settings.term_blink')}
			onclick={() => (preferences.term_cursor_blink = !preferences.term_cursor_blink)}
		/>
	</div>
</div>

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	.card {
		flex: none;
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
	}

	.grow {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;
	}

	.stepper {
		display: flex;
		align-items: center;
		gap: 2px;
		border-radius: 7px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);

		button {
			width: 28px;
			height: 24px;
			font-size: 15px;

			&:disabled {
				opacity: 0.35;
			}
		}

		.num {
			min-width: 24px;
			text-align: center;
			font-size: 12px;
			font-variant-numeric: tabular-nums;
		}
	}
</style>
