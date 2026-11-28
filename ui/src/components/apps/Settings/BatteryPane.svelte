<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { preferences, type Lang } from '🍎/state/preferences.svelte.ts';
	import { sx, type DeviceSettings } from './settings_state.svelte.ts';

	// Settings › Battery (CardputerZero): what the fuel gauge reports
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);
	const b = $derived(s.battery);

	const fmt_status = (v: string) =>
		({ Charging: t('settings.charging'), Discharging: t('settings.discharging'), Full: t('settings.charged'), 'Not charging': t('settings.not_charging') })[v] ?? v;
	const HEALTH: Partial<Record<Lang, Record<string, string>>> = {
		zh: { Good: '良好', Overheat: '过热', Dead: '损坏', 'Over voltage': '过压', Cold: '过冷' },
		ja: { Good: '良好', Overheat: '過熱', Dead: '故障', 'Over voltage': '過電圧', Cold: '低温' },
	};
	const fmt_health = (v: string) => HEALTH[preferences.lang]?.[v] ?? v;
	const num = (v: number | string | undefined) => (typeof v === 'number' ? v : Number(v ?? NaN));
</script>

<div class="pane">
	{#if b}
		<div class="hero battery">
			<span class="cell" style:--level="{num(b.capacity)}%" class:charging={b.status === 'Charging'}><span></span></span>
			<div class="hero-text">
				<b class="big">{num(b.capacity)}%</b>
				<small>{fmt_status(String(b.status))}</small>
			</div>
		</div>
		<div class="card">
			<div class="row"><span class="grow">{t('settings.battery_health')}</span><span class="value">{fmt_health(String(b.health))}</span></div>
			{#if b.charge_full && b.charge_full_design}
				<div class="row"><span class="grow">{t('settings.capacity')}</span><span class="value">{Math.round((num(b.charge_full) / num(b.charge_full_design)) * 100)}%</span></div>
			{/if}
			<div class="row"><span class="grow">{t('settings.cycles')}</span><span class="value">{b.cycle_count}</span></div>
			<div class="row"><span class="grow">{t('settings.temperature')}</span><span class="value">{(num(b.temp) / 10).toFixed(1)} °C</span></div>
			<div class="row"><span class="grow">{t('settings.voltage')}</span><span class="value">{(num(b.voltage_now) / 1e6).toFixed(2)} V</span></div>
		</div>
	{/if}
</div>

<style>

	/* battery cell drawn with CSS */
	.cell {
		position: relative;
		width: 54px;
		height: 26px;
		padding: 3px;
		border-radius: 7px;
		box-shadow: inset 0 0 0 1.5px var(--zd-text-tertiary);

		&::after {
			content: '';
			position: absolute;
			right: -5px;
			top: 9px;
			width: 3px;
			height: 8px;
			border-radius: 0 2px 2px 0;
			background: var(--zd-text-tertiary);
		}

		span {
			display: block;
			width: var(--level);
			height: 100%;
			border-radius: 4px;
			background: var(--zd-text);
		}

		&.charging span {
			background: var(--zd-green);
		}
	}
</style>
