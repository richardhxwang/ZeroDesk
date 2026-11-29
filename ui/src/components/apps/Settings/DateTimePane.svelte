<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { locale_of } from '🍎/state/preferences.svelte.ts';
	import { set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Toggle from './Toggle.svelte';

	// Settings › Date & Time
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);

	function local_input(iso: string) {
		const d = new Date(iso);
		const p = (n: number) => String(n).padStart(2, '0');
		return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
	}
	let manual = $state(sx.s ? local_input(sx.s.time.now) : '');
	// Linux's Etc/GMT-8 means UTC+8 (POSIX signs are inverted)
	const fmt_tz = (z = '') => {
		const m = /^Etc\/GMT([+-])(\d+)$/.exec(z);
		return m ? `UTC${m[1] === '-' ? '+' : '−'}${m[2]}` : z;
	};
</script>

<div class="pane">
	<div class="card">
		<div class="row">
			<span class="grow">{t('settings.auto_time')}{#if s.time.ntp && s.time.synced}<small class="muted">{t('settings.synced')}</small>{/if}</span>
			<Toggle on={!!s.time.ntp} label={t('settings.auto_time')} onchange={(v) => set_setting('ntp', v)} disabled={sx.busy === 'ntp' || s.time.can_ntp === false} />
		</div>
		<div class="row">
			<span class="grow">{t('settings.datetime')}</span>
			{#if s.time.ntp}
				<span class="value">{new Date(s.time.now).toLocaleString(locale_of())}</span>
			{:else}
				<input class="field" type="datetime-local" bind:value={manual} />
				<button class="btn" disabled={sx.busy === 'time'} onclick={() => set_setting('time', manual.replace('T', ' '))}>{t('settings.set')}</button>
			{/if}
		</div>
		<div class="row"><span class="grow">{t('settings.timezone')}</span><span class="value">{fmt_tz(s.time.timezone)}</span></div>
	</div>
</div>
