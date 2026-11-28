<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Slider from './Slider.svelte';
	import Toggle from './Toggle.svelte';

	// Settings › Sound (CardputerZero): the speaker
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);

	// the live value while dragging, one write when released; the periodic refresh must not move it
	let volume = $state(sx.s?.sound.volume ?? 50);
	let editing = false;
	$effect(() => {
		if (sx.s && !sx.busy && !editing) volume = sx.s.sound.volume;
	});
</script>

<div class="pane">
	<div class="card">
		<div class="row tall">
			<span class="label">{t('settings.volume')}</span>
			<Slider bind:value={volume} min={0} max={100} low="speaker_fill" high="speaker_3_fill" disabled={s.sound.muted} oninput={() => (editing = true)} onchange={() => ((editing = false), set_setting('volume', volume))} />
		</div>
		<div class="row">
			<span class="grow">{t('settings.mute')}</span>
			<Toggle on={s.sound.muted} label={t('settings.mute')} onchange={(v) => set_setting('mute', v)} disabled={sx.busy === 'mute'} />
		</div>
	</div>
</div>
