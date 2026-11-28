<script lang="ts">
	import { onMount } from 'svelte';
	import { open_peer_app } from '🍎/state/apps.svelte.ts';
	import { show_context_menu } from '🍎/state/contextmenu.svelte.ts';
	import { access_token, add_peer, devices, load_peers, remove_peer, rename_peer, type Peer } from '🍎/state/devices.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import type { ApiError } from '🍎/lib/api.ts';

	// Settings › Devices: the other devices this desktop shows, and this
	// device's access token for connecting it from another desktop.

	let address = $state('');
	let token = $state('');
	let adding = $state(false);
	let error = $state('');

	let own = $state('');
	let own_shown = $state(false);
	let copied = $state(false);

	onMount(() => {
		load_peers();
	});

	async function connect(e: SubmitEvent) {
		e.preventDefault();
		if (adding || !address.trim() || !token.trim()) return;
		adding = true;
		error = '';
		try {
			await add_peer(address.trim(), token.trim());
			address = '';
			token = '';
		} catch (err) {
			error = add_error(err as ApiError);
		} finally {
			adding = false;
		}
	}

	const ADD_ERRORS: Record<string, MsgKey> = {
		unreachable: 'devices.err_unreachable',
		token: 'devices.err_token',
		old_version: 'devices.err_old_version',
		bad_answer: 'devices.err_bad_answer',
		bad_address: 'devices.err_bad_address',
		self: 'devices.err_self',
		too_many: 'devices.err_too_many',
	};

	// a sentence in the user's language; the agent's own message only for a reason this page does not know
	function add_error(err: ApiError): string {
		const key = ADD_ERRORS[err.code ?? ''];
		return key ? t(key, { host: address.trim() }) : err.message;
	}

	function menu(e: MouseEvent, p: Peer) {
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		show_context_menu(new MouseEvent('contextmenu', { clientX: r.left, clientY: r.bottom + 4 }), [
			{
				label: t('devices.rename'),
				action: () => {
					const name = prompt(t('devices.rename_prompt'), p.name)?.trim();
					if (name && name !== p.name) rename_peer(p.id, name).catch((err: Error) => (error = err.message));
				},
			},
			{
				label: t('devices.remove'),
				action: () => {
					if (confirm(t('devices.remove_confirm', { name: p.name }))) remove_peer(p.id).catch((err: Error) => (error = err.message));
				},
			},
		]);
	}

	async function toggle_own() {
		if (own_shown) {
			own_shown = false;
			return;
		}
		try {
			own = await access_token();
			own_shown = true;
		} catch (err) {
			error = (err as Error).message;
		}
	}

	async function copy_own() {
		try {
			if (!own) own = await access_token();
			await navigator.clipboard.writeText(own);
			copied = true;
			setTimeout(() => (copied = false), 1600);
		} catch (err) {
			error = (err as Error).message;
		}
	}

	const platform = (p: Peer) => (p.platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic'));
</script>

<div class="pane">
	<h2>{t('devices.other')}</h2>
	<div class="card">
		{#each devices.peers as p (p.id)}
			<div class="row">
				<button class="peer grow" disabled={!p.online} onclick={() => open_peer_app(p.id, 'finder')}>
					<span class="name">{p.name}</span>
					<small>
						<span class="dot" class:on={p.online}></span>
						{p.online ? t('devices.online') : t('devices.unreachable')} · {platform(p)} · {p.url.replace(/^https?:\/\//, '')}
					</small>
				</button>
				<button class="more" aria-label={t('devices.rename')} onclick={(e) => menu(e, p)}><i class="f7-icons">ellipsis_circle</i></button>
			</div>
		{:else}
			<div class="row"><span class="grow muted">{devices.loaded ? t('devices.none') : ''}</span></div>
		{/each}
	</div>

	<form class="card add" onsubmit={connect}>
		<label class="row">
			<span class="label">{t('devices.address')}</span>
			<input class="field" bind:value={address} placeholder={t('devices.address_ph')} autocomplete="off" spellcheck="false" />
		</label>
		<label class="row">
			<span class="label">{t('devices.token')}</span>
			<input class="field" bind:value={token} placeholder={t('devices.token_ph')} autocomplete="off" spellcheck="false" type="password" />
		</label>
		<div class="row end">
			{#if error}<span class="err grow">{error}</span>{/if}
			<button class="btn primary" type="submit" disabled={adding || !address.trim() || !token.trim()}>{adding ? t('devices.adding') : t('devices.add')}</button>
		</div>
	</form>

	<h2>{t('devices.this_token')}</h2>
	<div class="card">
		<div class="row">
			<code class="grow token">{own_shown ? own : '••••••••••••••••••••••••'}</code>
			<button class="btn" onclick={toggle_own}>{own_shown ? t('devices.hide') : t('devices.show')}</button>
			<button class="btn" onclick={copy_own}>{copied ? t('devices.copied') : t('devices.copy')}</button>
		</div>
	</div>
</div>

<style>
	/* cards, rows, buttons and fields come from settings.css */
	.row.end {
		justify-content: flex-end;
	}

	.peer {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 3px;
		padding: 0;
		text-align: left;

		.name {
			font-weight: 500;
		}

		small {
			color: var(--zd-text-secondary);
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
			max-width: 100%;
		}

		&:disabled {
			opacity: 0.7;
		}
	}

	.dot {
		display: inline-block;
		width: 7px;
		height: 7px;
		margin-right: 4px;
		border-radius: 50%;
		background: var(--zd-text-secondary);
		vertical-align: 1px;

		&.on {
			background: var(--zd-green, #34c759);
		}
	}

	.more {
		color: var(--zd-text-secondary);
		font-size: 18px;
	}

	.label {
		width: 96px;
		flex: none;
	}

	.field {
		flex: 1;
		min-width: 0;
	}

	.token {
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
