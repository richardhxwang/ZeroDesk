<script lang="ts">
	// a pane's colour tile: an icon on a rounded square, as in macOS System Settings
	const { icon, tint, size = 20 }: { icon: string; tint: string; size?: number } = $props();
</script>

<span class="tile" style:--tint={tint} style:--s="{size}px"><i class="f7-icons">{icon}</i></span>

<style>

	.tile {
		flex: none;
		width: var(--s);
		height: var(--s);
		display: grid;
		place-items: center;
		border-radius: calc(var(--s) * 0.24);
		background: linear-gradient(to bottom, color-mix(in srgb, var(--tint) 80%, white), var(--tint));
		box-shadow: inset 0 0 0 0.5px hsla(0, 0%, 0%, 0.12);
		color: #fff;

		:global(body.dark) & {
			box-shadow: inset 0 0 0 0.5px hsla(0, 0%, 100%, 0.18);
		}
		font-size: calc(var(--s) * 0.6);
	}

	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}
</style>
