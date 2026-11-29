<script lang="ts">
	import Glyph from '../common/Glyph.svelte';

	// Music's own names for its glyphs, drawn a little smaller than asked, as before.
	const F7: Record<string, string> = {
		clock: 'clock',
		note: 'music_note',
		prev: 'backward_fill',
		next: 'forward_fill',
		play: 'play_fill',
		pause: 'pause_fill',
		volume: 'speaker_2_fill',
	};

	let { name, size = 18 }: { name: string; size?: number } = $props();
</script>

<Glyph name={F7[name] ?? name} size={Math.round(size * 0.9)} />
