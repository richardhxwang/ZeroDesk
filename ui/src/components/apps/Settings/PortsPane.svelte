<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Toggle from './Toggle.svelte';

	// Settings › Ports (CardputerZero): 5 V on the expansion and Grove ports
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);
</script>

<div class="pane">
	<div class="card">
		<div class="row">
			<span class="grow">{t('settings.ext5v')}</span>
			<Toggle on={s.ports.ext5v} label={t('settings.ext5v')} onchange={(v) => set_setting('ext5v', v)} disabled={sx.busy === 'ext5v'} />
		</div>
		<div class="row">
			<span class="grow">{t('settings.grove5v')}</span>
			<Toggle on={s.ports.grove5v} label={t('settings.grove5v')} onchange={(v) => set_setting('grove5v', v)} disabled={sx.busy === 'grove5v'} />
		</div>
	</div>
</div>
