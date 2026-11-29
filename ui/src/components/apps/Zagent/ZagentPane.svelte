<script lang="ts">
	import { type Section, type ZagentSettings } from './zagent_settings.svelte.ts';

	// One settings section's rows in a card, each with the control its type
	// asks for; or, before the sections arrive, why there are none.

	let { z, current, L }: { z: ZagentSettings; current: Section | undefined; L: (en: string, zh: string) => string } = $props();
</script>

{#snippet toggle(on: boolean, label: string, onchange: (v: boolean) => void, disabled = false)}
	<button class="switch" class:on role="switch" aria-checked={on} aria-label={label} {disabled} onclick={() => onchange(!on)}><span></span></button>
{/snippet}

{#if !z.sections}
	<div class="unavailable">
		<p>{z.error ? L('Settings unavailable', '设置不可用') : '…'}</p>
		{#if z.error}<p class="why">{z.error}</p><button class="btn" onclick={z.load}>{L('Retry', '重试')}</button>{/if}
	</div>
{:else if current}
	<div class="card">
		{#each current.rows as row (row.key)}
			{@const list = row.dynamic_options ? (z.dynamic[row.key] ?? []) : [...new Set(row.options)]}
			<div class="row">
				<span class="grow">{row.label}</span>
				{#if row.type === 'toggle'}
					{@render toggle(row.value === 'on', row.label, (v) => z.set(row, v ? 'on' : 'off'), z.busy === row.key)}
				{:else if row.type === 'choice' && row.dynamic_options}
					<input
						class="field wide"
						list="zagent-{row.key}"
						value={z.drafts[row.key] ?? row.value}
						oninput={(e) => (z.drafts[row.key] = (e.currentTarget as HTMLInputElement).value)}
					/>
					<datalist id="zagent-{row.key}">
						{#each list as option (option)}<option value={option}></option>{/each}
					</datalist>
					<button
						class="btn"
						disabled={z.busy === row.key || !z.drafts[row.key] || z.drafts[row.key] === row.value}
						onclick={() => z.set(row, z.drafts[row.key])}>{L('Apply', '应用')}</button>
				{:else if row.type === 'choice'}
					<select class="field select" value={row.value} disabled={z.busy === row.key} onchange={(e) => z.set(row, (e.currentTarget as HTMLSelectElement).value)}>
						{#if !list.includes(row.value)}<option value={row.value}>{row.value}</option>{/if}
						{#each list as option (option)}<option value={option}>{option}</option>{/each}
					</select>
				{:else if row.type === 'text' || row.type === 'secret'}
					<input
						class="field wide"
						type={row.type === 'secret' ? 'password' : 'text'}
						placeholder={row.type === 'secret' ? row.value : ''}
						value={z.drafts[row.key] ?? (row.type === 'secret' ? '' : row.value)}
						oninput={(e) => (z.drafts[row.key] = (e.currentTarget as HTMLInputElement).value)}
					/>
					<button
						class="btn"
						disabled={z.busy === row.key || !z.drafts[row.key] || z.drafts[row.key] === row.value}
						onclick={() => z.set(row, z.drafts[row.key])}>{L('Apply', '应用')}</button>
				{:else if row.type === 'action'}
					{#if row.value && row.value !== '›'}<span class="value">{row.value}</span>{/if}
					<button class="btn" disabled={z.busy === row.key} onclick={() => z.set(row, 'run')}>{z.busy === row.key ? '…' : L('Run', '执行')}</button>
				{:else}
					<span class="value">{row.value}</span>
				{/if}
			</div>
			{#if z.row_error[row.key]}<p class="foot err">{z.row_error[row.key]}</p>{/if}
		{/each}
	</div>
{/if}

<style>
	.unavailable {
		margin: auto;
		text-align: center;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 8px;

		p {
			margin: 0;
		}

		.why {
			max-width: 360px;
			font-size: 12px;
			color: var(--zd-text-tertiary);
		}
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
		min-height: 44px;
		padding: 6px 0;
		font-size: 13px;

		& + .row {
			box-shadow: 0 -0.5px 0 var(--zd-hairline);
		}
	}

	.grow {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}

	.value {
		color: var(--zd-text-secondary);
		font-variant-numeric: tabular-nums;
	}

	.foot {
		margin: -4px 4px 0;
		font-size: 11px;
		color: var(--zd-text-tertiary);
	}

	.err {
		font-size: 12px;
		color: var(--zd-red);
		margin: 0 4px;
	}

	/* ---- controls ---- */

	.btn {
		height: 24px;
		padding: 0 12px;
		border-radius: 7px;
		background: var(--zd-control-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 0.5px 1.5px hsla(0, 0%, 0%, 0.12);
		font-size: 13px;
		color: var(--zd-text);

		&:disabled {
			opacity: 0.5;
		}
	}

	.field {
		height: 26px;
		padding: 0 8px;
		border: 0;
		border-radius: 7px;
		outline: 0;
		background: var(--zd-control-bg);
		box-shadow: 0 0 0 0.5px var(--zd-hairline-strong);
		font: inherit;
		font-size: 13px;
		color: var(--zd-text);

		&:focus {
			box-shadow: 0 0 0 3px color-mix(in srgb, var(--system-color-primary) 30%, transparent);
		}
	}

	.select {
		appearance: none;
		padding-right: 26px;
		background-image: linear-gradient(45deg, transparent 50%, currentColor 50%), linear-gradient(135deg, currentColor 50%, transparent 50%);
		background-position:
			calc(100% - 13px) 11px,
			calc(100% - 9px) 11px;
		background-size:
			4px 4px,
			4px 4px;
		background-repeat: no-repeat;
	}

	.switch {
		flex: none;
		width: 38px;
		height: 22px;
		padding: 2px;
		justify-content: flex-start;
		border-radius: 11px;
		background: var(--zd-hairline-strong);
		transition: background-color 200ms ease;

		span {
			width: 18px;
			height: 18px;
			border-radius: 9px;
			background: #fff;
			box-shadow: 0 1px 3px hsla(0, 0%, 0%, 0.25);
			transition: transform 380ms var(--zd-spring);
		}

		&.on {
			background: var(--zd-green);

			span {
				transform: translateX(16px);
			}
		}

		&:disabled {
			opacity: 0.6;
		}
	}

	.field.wide {
		width: min(320px, 46cqi);
	}

	/* narrow window (Zagent.svelte): label on its own line, controls below */
	:global(.settings.narrow) .row {
		flex-wrap: wrap;
	}

	:global(.settings.narrow) .row > .grow {
		flex-basis: 100%;
	}

	:global(.settings.narrow) .field.wide {
		flex: 1;
		width: auto;
		min-width: 0;
	}
</style>
