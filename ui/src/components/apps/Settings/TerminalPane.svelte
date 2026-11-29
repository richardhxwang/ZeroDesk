<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { load_presets, load_shell, reset_trial } from '🍎/state/presets.svelte.ts';
	import FontCard from './terminal/FontCard.svelte';
	import ShellCards from './terminal/ShellCards.svelte';
	import TermPreview from './terminal/TermPreview.svelte';
	import TextOptions from './terminal/TextOptions.svelte';
	import ThemeGrid from './terminal/ThemeGrid.svelte';

	// Settings › Terminal. Colour schemes and fonts that are not on the device
	// yet sit among the others with a small cloud mark. Picking a scheme shows
	// it in the preview first; nothing is downloaded (agent/presets.go) until
	// Download and Use. Downloaded ones can be removed again. The preview has
	// its own Light/Dark switch, apart from Appearance. Each part is its own
	// component in ./terminal/, sharing that state through presets.svelte.ts;
	// none adds a wrapper, so they stay direct children of Settings' content
	// column.

	let error = $state('');

	// nothing pending, and the preview starts in Appearance's mode, each time the pane opens
	reset_trial(preferences.theme.scheme);

	onMount(() => {
		preferences.seen_terminal_settings = true;
		load_presets().catch((e) => (error = (e as Error).message));
		load_shell().catch((e) => (error = (e as Error).message));
	});
</script>

<TermPreview />
<ThemeGrid />
<FontCard />
<TextOptions />
<ShellCards />

<p class="foot">{t('settings.download_note')} {t('settings.shell_note')}</p>
{#if error}<p class="foot err">{error}</p>{/if}

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	.foot {
		flex: none;
	}

	.foot {
		margin: -4px 4px 0;
		font-size: 11px;
		color: var(--zd-text-tertiary);
	}

	.err {
		color: var(--zd-red) !important;
	}
</style>
