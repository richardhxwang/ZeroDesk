<script lang="ts">
	import Glyph from '../common/Glyph.svelte';
	import Toolbar from '../common/Toolbar.svelte';
	import ToolButton from '../common/ToolButton.svelte';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { APPS_LOCATION, TRASH_LOCATION } from '🍎/state/finder_nav.svelte.ts';
	import { install_path } from '🍎/state/installer.svelte.ts';
	import { available } from '🍎/state/capabilities.svelte.ts';
	import type { FinderState } from './finder_state.svelte.ts';

	let {
		f,
		narrow,
		trash_count,
		search = $bindable(),
		on_empty_trash,
		on_upload,
	}: {
		f: FinderState;
		narrow: boolean;
		trash_count: number;
		search: string;
		on_empty_trash: () => void;
		on_upload: () => void;
	} = $props();

	const sel = $derived(f.sel);
</script>

<Toolbar
	inset={narrow ? 92 : 12}
	title={f.folder_name}
	subtitle={narrow ? '' : f.path === TRASH_LOCATION ? t('finder.items', { n: trash_count }) : f.path === APPS_LOCATION ? '' : t('finder.items', { n: f.visible.length })}
>
	{#snippet leading()}
		<ToolButton label="←" onclick={f.go_back} disabled={!f.back.length}>
			<Glyph name="chevron_left" size={15} />
		</ToolButton>
		<ToolButton label="→" onclick={f.go_fwd} disabled={!f.fwd.length}>
			<Glyph name="chevron_right" size={15} />
		</ToolButton>
	{/snippet}
	{#snippet trailing()}
		{#if f.path === TRASH_LOCATION}
			<ToolButton label={t('trash.empty_action')} onclick={on_empty_trash} disabled={!trash_count} text>
				<Glyph name="trash" size={15} />
			</ToolButton>
		{:else if f.path === APPS_LOCATION}
			<label class="search">
				<Glyph name="search" size={12} />
				<input bind:value={search} placeholder={t('launchpad.search')} spellcheck="false" />
			</label>
		{:else}
		{#if sel && !sel.dir}
			{#if sel.name.toLowerCase().endsWith('.deb') && available('deb_packages')}
				<ToolButton label={t('finder.install')} onclick={() => sel && install_path(sel.path)} text>
					<Glyph name="arrow_down_to_line" size={14} />
				</ToolButton>
			{/if}
			<ToolButton label={t('finder.download')} onclick={() => sel && f.download(sel)}>
				<Glyph name="arrow_down_to_line" size={15} />
			</ToolButton>
		{/if}
		{#if sel}
			<ToolButton label={t('apps.move_to_trash')} onclick={() => sel && f.move_to_trash(sel)}>
				<Glyph name="trash" size={15} />
			</ToolButton>
		{/if}
		<ToolButton label={t('finder.new_folder')} onclick={f.new_folder}>
			<Glyph name="folder_badge_plus" size={16} />
		</ToolButton>
		<ToolButton label={t('finder.upload')} onclick={on_upload}>
			<Glyph name="arrow_up_to_line" size={15} />
		</ToolButton>
		<ToolButton label={t('finder.hidden')} pressed={f.show_hidden} onclick={() => (f.show_hidden = !f.show_hidden)}>
			<Glyph name="eye" size={16} />
		</ToolButton>
		{/if}
	{/snippet}
</Toolbar>

<style>
	.search {
		display: flex;
		align-items: center;
		gap: 6px;
		width: 180px;
		height: 28px;
		padding: 0 10px;
		border-radius: 8px;
		background: var(--zd-hover);
		color: var(--zd-text-tertiary);

		input {
			flex: 1;
			min-width: 0;
			border: 0;
			outline: 0;
			background: none;
			font-size: 13px;
			color: var(--zd-text);
		}
	}
</style>
