<script lang="ts">
	import { ARROWS, DEVICE_ROWS } from '🍎/lib/keymap.ts';
	import { t } from '🍎/state/i18n.svelte.ts';

	// The on-screen keyboard under the screen. Which keys are held lives in
	// ScreenView, which sends them to the device.
	const {
		held,
		down,
		up,
	}: {
		held: Record<number, boolean>;
		down: (code: number) => void;
		up: (code: number) => void;
	} = $props();
</script>

<div class="keys" role="group" aria-label={t('device.keyboard')}>
	{#each DEVICE_ROWS as row}
		<div class="row">
			{#each row as [label, code, w]}
				<button
					class="key"
					class:down={held[code]}
					style:flex-grow={w ?? 1}
					tabindex="-1"
					onpointerdown={(e) => (e.preventDefault(), down(code))}
					onpointerup={() => up(code)}
					onpointerleave={() => up(code)}>{label}</button
				>
			{/each}
		</div>
	{/each}
	<div class="row arrows">
		{#each ARROWS as [label, code]}
			<button
				class="key"
				class:down={held[code]}
				tabindex="-1"
				onpointerdown={(e) => (e.preventDefault(), down(code))}
				onpointerup={() => up(code)}
				onpointerleave={() => up(code)}>{label}</button
			>
		{/each}
	</div>
</div>

<style>
	.keys {
		width: min(640px, calc(100% - 40px));
		display: flex;
		flex-direction: column;
		gap: 5px;
		padding: 10px;
		border-radius: var(--zd-radius-panel);
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		animation: rise 320ms var(--zd-spring);
	}

	.row {
		display: flex;
		gap: 5px;

		&.arrows {
			justify-content: flex-end;

			.key {
				flex: 0 0 52px;
			}
		}
	}

	.key {
		flex: 1 1 0;
		min-width: 0;
		height: 30px;
		border-radius: var(--zd-radius-control);
		background: var(--zd-window-bg);
		box-shadow:
			0 0.5px 0 hsla(0, 0%, 0%, 0.18),
			inset 0 0 0 0.5px var(--zd-hairline);
		font-size: 12px;
		color: var(--zd-text);
		transition:
			transform 160ms var(--zd-spring),
			background-color 100ms ease;

		&.down {
			transform: scale(0.94);
			background: var(--zd-selected);
		}
	}

	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(10px);
		}
	}
</style>
