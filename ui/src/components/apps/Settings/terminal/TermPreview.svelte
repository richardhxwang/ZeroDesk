<script lang="ts">
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { font_family_of, presets, variant_of } from '🍎/state/presets.svelte.ts';
	import { MONO, ZERODESK } from './schemes.ts';

	// A few lines of a shell, drawn in the colours, font and cursor the Terminal will use.

	// the variant the Terminal shows right now
	const colors = $derived.by(() => {
		const scheme = preferences.theme.scheme;
		const th = presets.themes.find((p) => p.id === preferences.term_theme);
		return (th && th.preview[variant_of(th, scheme)]) || ZERODESK[scheme];
	});

	// the preview uses the same font the Terminal will
	let preview_family = $state(MONO);
	$effect(() => {
		const choice = preferences.term_font;
		const local = preferences.term_font_local.trim();
		const font = presets.fonts.find((f) => f.id === choice);
		let live = true;
		if (choice === 'local' && local) preview_family = `"${local.replaceAll('"', '')}", ${MONO}`;
		else if (font?.installed) font_family_of(font).then((f) => live && (preview_family = `"${f}", ${MONO}`), () => live && (preview_family = MONO));
		else preview_family = MONO;
		return () => (live = false);
	});
</script>

<div class="preview" style:background={colors[0]} style:color={colors[1]} style:font-family={preview_family} style:font-size="{preferences.term_font_size}px">
	<div class="line">
		<span class="seg" style:background={colors[5]} style:color={colors[0]}>&nbsp;~/zerodesk&nbsp;</span><span style:color={colors[5]}
			>{''}</span
		><span style:color={colors[3]}>&nbsp;main</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;ls
	</div>
	<div class="line">
		<span style:color={colors[5]}>apps</span>&nbsp;&nbsp;<span style:color={colors[6]}>docs</span>&nbsp;&nbsp;<span style:color={colors[3]}
			>deploy.sh</span
		>&nbsp;&nbsp;<span style:color={colors[4]}>README.md</span>
	</div>
	<div class="line">
		<span style:color={colors[2]}>✗</span>&nbsp;<span style:color={colors[7]}>0.3s</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;<span
			class="cursor {preferences.term_cursor}"
			style:--c={colors[1]}>&nbsp;</span
		>
	</div>
</div>

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	.preview {
		flex: none;
	}

	.preview {
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 14px 16px;
		border-radius: 12px;
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline);
		line-height: 1.35;
		white-space: nowrap;
		overflow: hidden;
		transition:
			background-color 260ms ease,
			color 260ms ease;
	}

	.line {
		overflow: hidden;
		text-overflow: clip;
	}

	.seg {
		border-radius: 3px 0 0 3px;
	}

	.cursor {
		display: inline-block;
		width: 0.6em;

		&.block {
			background: var(--c);
		}
		&.bar {
			box-shadow: inset 2px 0 0 var(--c);
		}
		&.underline {
			box-shadow: inset 0 -2px 0 var(--c);
		}
	}
</style>
