<script lang="ts">
	// a macOS slider between two icons: `value` follows the drag, onchange fires once on release
	let {
		value = $bindable(),
		min,
		max,
		low,
		high,
		disabled = false,
		oninput,
		onchange,
	}: { value: number; min: number; max: number; low: string; high: string; disabled?: boolean; oninput?: () => void; onchange?: () => void } = $props();
</script>

<div class="slider-row">
	<i class="f7-icons end">{low}</i>
	<input type="range" {min} {max} bind:value style:--v="{((value - min) / (max - min)) * 100}%" {disabled} {oninput} {onchange} />
	<i class="f7-icons end">{high}</i>
</div>

<style>

	.slider-row {
		display: flex;
		align-items: center;
		gap: 10px;

		.end {
			font-size: 14px;
			color: var(--zd-text-tertiary);
		}

		input {
			flex: 1;
			min-width: 0;
		}
	}

	input[type='range'] {
		appearance: none;
		height: 22px;
		background: transparent;

		&::-webkit-slider-runnable-track {
			height: 4px;
			border-radius: 2px;
			background: linear-gradient(to right, var(--system-color-primary) var(--v), var(--zd-hairline-strong) var(--v));
		}

		&::-webkit-slider-thumb {
			appearance: none;
			width: 20px;
			height: 20px;
			margin-top: -8px;
			border-radius: 50%;
			background: #fff;
			box-shadow:
				0 0 0 0.5px hsla(0, 0%, 0%, 0.18),
				0 1px 4px hsla(0, 0%, 0%, 0.25);
		}

		&::-moz-range-track {
			height: 4px;
			border-radius: 2px;
			background: linear-gradient(to right, var(--system-color-primary) var(--v), var(--zd-hairline-strong) var(--v));
		}

		&::-moz-range-thumb {
			width: 20px;
			height: 20px;
			border: 0;
			border-radius: 50%;
			background: #fff;
			box-shadow: 0 1px 4px hsla(0, 0%, 0%, 0.25);
		}

		&:disabled {
			opacity: 0.4;
		}
	}

	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}
</style>
