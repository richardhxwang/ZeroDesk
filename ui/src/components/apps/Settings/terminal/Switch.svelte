<script lang="ts">
	// An on/off switch, like the Mac's.
	const {
		on,
		label,
		disabled,
		onclick,
	}: {
		on: boolean;
		label: string;
		disabled?: boolean;
		onclick: () => void;
	} = $props();
</script>

<button class="switch" class:on role="switch" aria-checked={on} aria-label={label} {disabled} {onclick}><span></span></button>

<style>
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
	}
</style>
