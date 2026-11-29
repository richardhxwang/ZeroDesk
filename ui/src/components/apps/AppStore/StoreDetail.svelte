<script lang="ts">
	import { format_bytes, format_date, t } from '🍎/state/i18n.svelte.ts';
	import { store_kind, store_state, type StoreApp } from '🍎/state/appstore.svelte.ts';
	import GetButton, { uninstall } from './GetButton.svelte';
	import StoreIcon from './StoreIcon.svelte';
	import { cat_name, description, PERMS, primary, summary, title } from './catalog.ts';

	// An app's page: large icon and Get button, a strip of facts, screenshots,
	// the description and the information table.
	let { app: a }: { app: StoreApp } = $props();

	const flathub = $derived(store_kind() === 'flathub');
	const task = $derived(store_state.tasks[a.id]);
	const size = (n: number) => (n > 0 ? format_bytes(n) : '—');
</script>

<div class="hero">
	<StoreIcon src={a.icon} size={112} />
	<div class="hero-text">
		<h2>{title(a)}</h2>
		<p>{summary(a)}</p>
		<div class="hero-actions">
			<GetButton app={a} />
			{#if flathub && a.installed && !task}
				<button class="remove" onclick={() => uninstall(a)}>{t('store.uninstall')}</button>
			{/if}
			<!-- a runtime the app needs, which can be large; not the app itself -->
			{#if task?.step && task.step !== a.id}<small class="step">{t('store.step', { name: task.step })}</small>{/if}
		</div>
	</div>
</div>

<div class="strip">
	<div><small>{t('store.category')}</small><b>{cat_name(primary(a))}</b></div>
	<div><small>{t('store.developer')}</small><b>{a.author}</b></div>
	<div><small>{t('store.size')}</small><b>{size(a.size)}</b></div>
	<div><small>{t('store.version')}</small><b>{a.version || '—'}</b></div>
</div>

{#if a.screenshots?.length}
	<div class="shots" class:flathub>
		{#each a.screenshots as s (s)}<img src={s} alt="" loading="lazy" width="480" height="255" draggable="false" />{/each}
	</div>
{/if}

<p class="description">{description(a)}</p>

<h3>{t('store.information')}</h3>
<dl class="info">
	<div><dt>{t('store.developer')}</dt><dd>{a.author}</dd></div>
	<div><dt>{t('store.size')}</dt><dd>{size(a.size)}</dd></div>
	{#if a.installed_size}<div><dt>{t('store.installed_size')}</dt><dd>{format_bytes(a.installed_size)}</dd></div>{/if}
	<div><dt>{t('store.category')}</dt><dd>{a.categories.map(cat_name).join(', ')}</dd></div>
	<div><dt>{t('store.version')}</dt><dd>{a.version || '—'}{a.installed && a.installed !== a.version ? ` (${t('store.installed_v', { v: a.installed })})` : ''}</dd></div>
	<div><dt>{t('store.updated')}</dt><dd>{a.updated_at ? format_date(a.updated_at) : '—'}</dd></div>
	<div><dt>{t('store.license')}</dt><dd>{a.license || '—'}</dd></div>
	{#if a.runtime}<div><dt>{t('store.runtime')}</dt><dd>{a.runtime}</dd></div>{/if}
	{#if !flathub}<div>
		<dt>{t('store.permissions')}</dt>
		<dd>
			{Object.entries(a.permissions ?? {})
				.filter(([, v]) => v)
				.map(([k]) => (PERMS[k] ? t(PERMS[k] as never) : k))
				.join(', ') || '—'}
		</dd>
	</div>{/if}
	{#if a.homepage}
		<div><dt>{t('store.website')}</dt><dd><a href={a.homepage} target="_blank" rel="noreferrer">{a.homepage.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '')}</a></dd></div>
	{/if}
	{#if a.source_repo}
		<div><dt>{t('store.source')}</dt><dd><a href={a.source_repo} target="_blank" rel="noreferrer">{a.source_repo.replace(/^https:\/\/(www\.)?/, '')}</a></dd></div>
	{/if}
</dl>

<style>
	/* same as the page headings in StoreBrowse */
	h3 {
		margin: 22px 0 10px;
		font-size: 17px;
		font-weight: 700;

		&:first-child {
			margin-top: 4px;
		}
	}

	.hero {
		display: flex;
		gap: 22px;
		align-items: center;
		padding: 6px 0 18px;
	}

	.hero-text {
		min-width: 0;

		h2 {
			margin: 0;
			font-size: 24px;
			font-weight: 700;
		}

		p {
			margin: 4px 0 0;
			font-size: 14px;
			color: var(--zd-text-secondary);
		}
	}

	.hero-actions {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 12px;
		margin-top: 14px;
	}

	.remove {
		font-size: 13px;
		color: var(--zd-text-secondary);

		&:hover {
			color: var(--zd-text);
		}
	}

	.step {
		min-width: 0;
		font-size: 12px;
		color: var(--zd-text-secondary);
		overflow-wrap: anywhere;
	}

	.strip {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		border-block: 0.5px solid var(--zd-hairline);

		div {
			display: flex;
			flex-direction: column;
			align-items: center;
			gap: 3px;
			min-width: 0;
			padding: 10px 6px;

			& + div {
				border-left: 0.5px solid var(--zd-hairline);
			}
		}

		small {
			font-size: 10px;
			font-weight: 600;
			text-transform: uppercase;
			color: var(--zd-text-tertiary);
		}

		b {
			max-width: 100%;
			font-size: 13px;
			font-weight: 600;
			color: var(--zd-text-secondary);
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.shots {
		display: flex;
		gap: 14px;
		margin: 20px -28px 0;
		padding: 0 28px;
		overflow-x: auto;
		scrollbar-width: none;

		img {
			flex: none;
			width: 480px;
			max-width: 80%;
			height: auto;
			aspect-ratio: 320 / 170;
			border-radius: 14px;
			background: #000;
			image-rendering: pixelated;
			box-shadow: 0 0 0 0.5px var(--zd-hairline);
		}
	}

	/* desktop apps' screenshots: their own size and shape, not the LCD's */
	.shots.flathub img {
		width: auto;
		height: auto;
		max-width: 80%;
		max-height: 300px;
		aspect-ratio: auto;
		background: none;
		image-rendering: auto;
	}

	.description {
		margin: 20px 0 0;
		font-size: 13px;
		line-height: 1.55;
		white-space: pre-line;
	}

	.info {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
		gap: 14px 24px;
		margin: 0;

		div {
			min-width: 0;
		}

		dt {
			font-size: 11px;
			color: var(--zd-text-tertiary);
		}

		dd {
			margin: 3px 0 0;
			font-size: 13px;
			overflow-wrap: anywhere;
		}

		a {
			color: var(--system-color-primary);
		}
	}

	@container (max-width: 560px) {
		.shots {
			margin-inline: -16px;
			padding-inline: 16px;
		}

		.strip {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
</style>
