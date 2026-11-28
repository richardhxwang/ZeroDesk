<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Slider from './Slider.svelte';

	// Settings › Display (CardputerZero): the LCD's backlight and when it turns off
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);
	const TIMEOUTS = [0, 10, 30, 60, 300];
	const fmt_timeout = (n: number) => (n === 0 ? t('settings.never') : n < 60 ? `${n}s` : `${n / 60}min`);

	// the live value while dragging, one write when released; the periodic refresh must not move it
	let brightness = $state(sx.s?.display.brightness ?? 100);
	let editing = false;
	$effect(() => {
		if (sx.s && !sx.busy && !editing) brightness = sx.s.display.brightness;
	});
</script>

<div class="pane">
	<div class="card">
		<div class="row tall">
			<span class="label">{t('settings.brightness')}</span>
			<Slider bind:value={brightness} min={10} max={100} low="sun_min_fill" high="sun_max_fill" oninput={() => (editing = true)} onchange={() => ((editing = false), set_setting('brightness', brightness))} />
		</div>
		<div class="row">
			<span class="grow">{t('settings.screen_off')}</span>
			<select class="field select" value={s.display.timeout} onchange={(e) => set_setting('timeout', Number((e.currentTarget as HTMLSelectElement).value))}>
				{#each TIMEOUTS as n (n)}<option value={n}>{fmt_timeout(n)}</option>{/each}
			</select>
		</div>
	</div>
	{#if !s.display.screen_on}<p class="foot">{t('settings.screen_is_off')}</p>{/if}
</div>
