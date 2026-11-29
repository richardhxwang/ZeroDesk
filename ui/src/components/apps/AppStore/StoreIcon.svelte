<script lang="ts">
	// An app's rounded-square icon; without a src it is the empty tile (loading rows).
	let { src, size }: { src?: string; size: number } = $props();
</script>

<span class="icon" style:--s="{size}px">
	{#if src}<img {src} alt="" loading="lazy" width={size} height={size} draggable="false" />{/if}
</span>

<style>
	.icon {
		flex: none;
		width: var(--s);
		height: var(--s);
		border-radius: calc(var(--s) * 0.225);
		overflow: hidden;
		background: var(--zd-hover);
		box-shadow: 0 0 0 0.5px var(--zd-hairline);

		img {
			display: block;
			width: 100%;
			height: 100%;
			object-fit: cover;
		}
	}
</style>
