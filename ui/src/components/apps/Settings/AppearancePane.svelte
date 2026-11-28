<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { LANGS, preferences, type Appearance, type Lang } from '🍎/state/preferences.svelte.ts';
	import Segmented from '../common/Segmented.svelte';
	import Toggle from './Toggle.svelte';
	import WallpaperPane from './WallpaperPane.svelte';

	// Settings › Appearance: light/dark, language, motion, and the desktop picture
</script>

<div class="pane">
	<div class="card">
		<div class="row">
			<span class="grow">{t('settings.appearance')}</span>
			<Segmented
				options={[
					{ value: 'auto' as Appearance, label: t('settings.auto') },
					{ value: 'light' as Appearance, label: t('settings.light') },
					{ value: 'dark' as Appearance, label: t('settings.dark') },
				]}
				value={preferences.appearance}
				onchange={(v) => (preferences.appearance = v)}
			/>
		</div>
		<div class="row">
			<span class="grow">{t('settings.language')}</span>
			<label class="popup">
				<select value={preferences.lang} aria-label={t('settings.language')} onchange={(e) => (preferences.lang = e.currentTarget.value as Lang)}>
					{#each LANGS as l (l.value)}<option value={l.value}>{l.label}</option>{/each}
				</select>
				<i class="f7-icons" aria-hidden="true">chevron_up_chevron_down</i>
			</label>
		</div>
		<div class="row">
			<span class="grow">{t('settings.motion')}</span>
			<Toggle on={preferences.reduced_motion} label={t('settings.motion')} onchange={(v) => (preferences.reduced_motion = v)} />
		</div>
	</div>
	{#if preferences.appearance === 'auto'}<p class="foot">{t('settings.auto_note')}</p>{/if}
	<WallpaperPane />
</div>
