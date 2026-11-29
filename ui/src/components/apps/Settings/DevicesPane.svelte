<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import { open_app, open_peer_app } from '🍎/state/apps.svelte.ts';
	import { show_context_menu } from '🍎/state/contextmenu.svelte.ts';
	import {
		access_token,
		add_peer,
		add_peer_from_1password,
		devices,
		here,
		load_onepassword,
		load_peers,
		onepassword,
		onepassword_devices,
		peer_address,
		remove_peer,
		rename_peer,
		type OPDevice,
		type Peer,
	} from '🍎/state/devices.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import type { ApiError } from '🍎/lib/api.ts';

	// Settings › Devices: every device on this desktop, alike — the one that
	// served this page is simply listed first — and that device's access token,
	// for connecting it from another desktop.

	let address = $state('');
	let token = $state('');
	/** how this desktop reaches the device: its address, or an SSH tunnel to user@host */
	let via = $state<'network' | 'ssh'>('network');
	let remote_port = $state('');
	let adding = $state(false);
	let error = $state('');

	let own = $state('');
	let own_shown = $state(false);
	let copied = $state(false);

	onMount(() => {
		load_peers();
		if (!EMBED) load_onepassword();
	});

	// ---- devices saved in 1Password (Settings › Connectors) ----
	const op_ready = $derived(!!onepassword.status?.connected && !!onepassword.status.vault && onepassword.status.installed);
	let op_list = $state<OPDevice[] | null>(null);
	let op_loading = $state(false);
	let op_url = $state<Record<string, string>>({});
	let op_adding = $state('');

	async function show_op() {
		op_loading = true;
		error = '';
		try {
			op_list = await onepassword_devices();
			op_url = Object.fromEntries(op_list.map((d) => [d.id, d.urls[0]]));
		} catch (err) {
			error = add_error(err as ApiError);
		} finally {
			op_loading = false;
		}
	}

	async function connect_op(d: OPDevice) {
		if (op_adding) return;
		op_adding = d.id;
		error = '';
		const url = op_url[d.id] ?? d.urls[0];
		try {
			await add_peer_from_1password(d.id, url);
		} catch (err) {
			error = add_error(err as ApiError, url);
		} finally {
			op_adding = '';
		}
	}

	async function connect(e: SubmitEvent) {
		e.preventDefault();
		if (adding || !address.trim() || (!token.trim() && via !== 'ssh')) return;
		adding = true;
		error = '';
		try {
			const port = parseInt(remote_port, 10);
			await add_peer(address.trim(), token.trim(), via === 'ssh' ? { via: 'ssh', ...(port ? { remote_port: port } : {}) } : {});
			address = '';
			token = '';
			remote_port = '';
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
		public_http: 'devices.err_public_http',
		ssh_host_key: 'devices.err_ssh_host_key',
		ssh_auth: 'devices.err_ssh_auth',
		ssh_unreachable: 'devices.err_ssh_unreachable',
		ssh_missing: 'devices.err_ssh_missing',
		ssh_no_token: 'devices.err_ssh_no_token',
		ssh_failed: 'devices.err_ssh_failed',
		op_token: 'conn.err_op_token',
		op_missing: 'conn.err_op_missing',
		op_not_found: 'conn.err_op_not_found',
		op_no_token: 'devices.err_op_no_token',
	};

	// a sentence in the user's language; the agent's own message only for a reason this page does not know
	function add_error(err: ApiError, host = address.trim()): string {
		const key = ADD_ERRORS[err.code ?? ''];
		return key ? t(key, { host: peer_address(host) }) : err.message;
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

	// navigator.clipboard exists only on secure pages; ZeroDesk on a local network is plain HTTP
	async function copy_text(text: string) {
		if (navigator.clipboard?.writeText) {
			try {
				return await navigator.clipboard.writeText(text);
			} catch {
				/* fall back below */
			}
		}
		const area = document.createElement('textarea');
		area.value = text;
		area.setAttribute('readonly', '');
		area.style.cssText = 'position:fixed;left:-9999px;top:0';
		document.body.append(area);
		area.select();
		const ok = document.execCommand('copy');
		area.remove();
		if (!ok) throw new Error(t('devices.copy_failed'));
	}

	async function copy_own() {
		try {
			if (!own) own = await access_token();
			await copy_text(own);
			copied = true;
			setTimeout(() => (copied = false), 1600);
		} catch (err) {
			error = (err as Error).message;
		}
	}

	const platform = (p: Peer) => (p.platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic'));
</script>

<div class="pane">
	<div class="card">
		<div class="row">
			<button class="peer grow" onclick={() => open_app('finder')}>
				<span class="name">{here().name}</span>
				<small>
					<span class="dot on"></span>
					{t('devices.online')} · {here().platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic')} · {location.host}
				</small>
			</button>
		</div>
		{#each devices.peers as p (p.id)}
			<div class="row">
				<button class="peer grow" disabled={!p.online} onclick={() => open_peer_app(p.id, 'finder')}>
					<span class="name">{p.name}</span>
					<small>
						<span class="dot" class:on={p.online}></span>
						{p.online ? t('devices.online') : t('devices.unreachable')} · {platform(p)} · {peer_address(p.url)}
					</small>
				</button>
				<button class="more" aria-label={t('devices.rename')} onclick={(e) => menu(e, p)}><i class="f7-icons">ellipsis_circle</i></button>
			</div>
		{/each}
	</div>

	<form class="card add" onsubmit={connect}>
		<div class="row">
			<span class="label">{t('devices.via')}</span>
			<label class="popup">
				<select bind:value={via} aria-label={t('devices.via')}>
					<option value="network">{t('devices.via_network')}</option>
					<option value="ssh">SSH</option>
				</select>
				<i class="f7-icons" aria-hidden="true">chevron_up_chevron_down</i>
			</label>
		</div>
		<label class="row">
			<span class="label">{t('devices.address')}</span>
			<input class="field" bind:value={address} placeholder={via === 'ssh' ? t('devices.ssh_address_ph') : t('devices.address_ph')} autocomplete="off" spellcheck="false" autocapitalize="off" />
		</label>
		{#if via === 'ssh'}
			<label class="row">
				<span class="label">{t('devices.remote_port')}</span>
				<input class="field" bind:value={remote_port} placeholder="8686" inputmode="numeric" autocomplete="off" spellcheck="false" />
			</label>
		{/if}
		<label class="row">
			<span class="label">{t('devices.token')}</span>
			<!-- over SSH the device's token is read there with the same keys (agent/sshtunnel.go) -->
			<input class="field" bind:value={token} placeholder={via === 'ssh' ? t('devices.token_ssh_ph') : t('devices.token_ph')} autocomplete="off" spellcheck="false" type="password" />
		</label>
		<div class="row end">
			{#if error}<span class="err grow">{error}</span>{/if}
			<button class="btn primary" type="submit" disabled={adding || !address.trim() || (!token.trim() && via !== 'ssh')}>{adding ? t('devices.adding') : t('devices.add')}</button>
		</div>
	</form>

	{#if op_ready && !EMBED}
		<h2>1Password</h2>
		<div class="card">
			{#if op_list === null}
				<div class="row end">
					<button class="btn" disabled={op_loading} onclick={show_op}>{op_loading ? t('devices.op_loading') : t('devices.op_show')}</button>
				</div>
			{:else if op_list.length === 0}
				<div class="row"><span class="grow muted">{t('devices.op_empty')}</span></div>
			{:else}
				{#each op_list as d (d.id)}
					<div class="row">
						<span class="grow">
							<span class="name">{d.name}</span>
							{#if d.urls.length > 1}
								<label class="popup addr-pick">
									<select bind:value={op_url[d.id]} aria-label={t('devices.address')}>
										{#each d.urls as u (u)}<option value={u}>{peer_address(u)}</option>{/each}
									</select>
									<i class="f7-icons" aria-hidden="true">chevron_up_chevron_down</i>
								</label>
							{:else}
								<small class="muted addr">{peer_address(d.urls[0])}</small>
							{/if}
						</span>
						<button class="btn" disabled={!!op_adding} onclick={() => connect_op(d)}>{op_adding === d.id ? t('devices.adding') : t('devices.add')}</button>
					</div>
				{/each}
			{/if}
		</div>
	{/if}

	<!-- the token is handed only to a browser signed in to this device itself, not to a window shown on another desktop -->
	{#if !EMBED}
		<h2>{t('devices.this_token', { name: here().name })}</h2>
		<div class="card">
			<div class="row">
				<!-- a read-only field, so the token can also be selected and copied by hand -->
				<input class="field token" readonly value={own_shown ? own : '••••••••••••••••••••••••'} aria-label={t('devices.token')} onfocus={(e) => own_shown && e.currentTarget.select()} />
				<button class="btn" onclick={toggle_own}>{own_shown ? t('devices.hide') : t('devices.show')}</button>
				<button class="btn" onclick={copy_own}>{copied ? t('devices.copied') : t('devices.copy')}</button>
			</div>
		</div>
	{/if}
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
		min-width: 96px;
		flex: none;
		white-space: nowrap;
	}

	.addr {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	/* several addresses: a small pop-up in place of the address line */
	.addr-pick {
		align-self: flex-start;
		max-width: 100%;
		margin-top: 2px;

		select {
			max-width: 100%;
			height: 20px;
			font-size: 11px;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.field {
		flex: 1;
		min-width: 0;
	}

	.token {
		font-size: 12px;
		user-select: text;
		-webkit-user-select: text;
	}
</style>
