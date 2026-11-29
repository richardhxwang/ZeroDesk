import { devpath } from '🍎/lib/base.ts';
import { api, api_error } from '🍎/lib/api.ts';
import { revalidate } from '🍎/lib/swr.svelte.ts';
import { install_progress } from '🍎/lib/install_progress.ts';
import { data } from '🍎/state/app_preload.ts';
import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
import { t } from '🍎/state/i18n.svelte.ts';
import { installer } from '🍎/state/installer.svelte.ts';
import { notify } from '🍎/state/notifications.svelte.ts';
import { session } from '🍎/state/session.svelte.ts';

// The Installer's steps for one package, apart from its window (Installer.svelte):
// copy a dropped file over and read the package, then install it with the
// administrator password and follow apt's output.

export type Info = {
	package: string;
	name: string;
	version: string;
	description: string;
	size_kb: number;
	installed?: string;
	has_icon: boolean;
};
export type Phase = 'opening' | 'ready' | 'replace' | 'installing' | 'restarting' | 'error';

export class InstallerFlow {
	phase = $state<Phase>('opening');
	path = $state('');
	info = $state<Info | null>(null);
	/** upload progress while a dropped file is copied over; null: not known */
	pct = $state<number | null>(null);
	error = $state('');
	log = $state('');
	progress = $state<number | null>(null);
	authorizing = $state(false);
	/** the device took the password; the install itself has not printed yet */
	accepted = $state(false);

	file_name = $derived(installer.file?.name ?? this.path.split('/').pop() ?? '');
	title = $derived(this.info?.name ?? this.file_name.replace(/\.deb$/i, ''));
	last_line = $derived(
		this.log
			.split('\n')
			.map((l) => l.trim())
			.filter((l) => l && !l.startsWith('[exit]') && !/^((pm|dl)status|status|processing):/.test(l))
			.pop() ?? '',
	);
	/** the package's own icon, when it has one */
	icon_src = $derived(devpath(`/api/deb/icon?path=${encodeURIComponent(this.path)}`));

	open = async () => {
		this.info = null;
		this.error = '';
		this.log = '';
		this.phase = 'opening';
		this.pct = null;
		try {
			this.path = installer.file ? await this.copy(installer.file) : (installer.path ?? '');
			this.pct = null;
			this.info = await api<Info>(`/api/deb/info?path=${encodeURIComponent(this.path)}`);
			this.phase = 'ready';
		} catch {
			this.fail(t('installer.not_package', { name: this.file_name }));
		}
	};

	/** Copy a dropped file into ~/Downloads on the Zero, with progress. */
	private copy(file: File): Promise<string> {
		return new Promise((resolve, reject) => {
			const fd = new FormData();
			fd.append('file', file, file.name);
			const xhr = new XMLHttpRequest();
			this.pct = 0;
			xhr.upload.onprogress = (e) => e.lengthComputable && (this.pct = e.loaded / e.total);
			xhr.onloadend = () => {
				if (xhr.status !== 200) return reject(new Error(xhr.responseText || `HTTP ${xhr.status}`));
				const saved = (JSON.parse(xhr.responseText).saved ?? []) as string[];
				saved[0] ? resolve(saved[0]) : reject(new Error('upload failed'));
			};
			xhr.open('POST', devpath(`/api/fs/upload?dir=${encodeURIComponent(`${session.home}/Downloads`)}`));
			xhr.send(fd);
		});
	}

	private fail(msg: string) {
		this.phase = 'error';
		this.error = msg;
	}

	dropped_on_apps = () => {
		if (this.info?.installed) this.phase = 'replace';
		else this.install();
	};

	install = async () => {
		// the progress panel appears once the password is accepted, as on a Mac
		this.phase = 'ready';
		this.authorizing = true;
		this.log = '';
		this.progress = null;
		try {
			const res = await as_admin(
				async (password) => {
					// the moment the password is entered, the progress panel takes over
					if (password) {
						this.phase = 'installing';
						this.accepted = false;
					}
					const r = await fetch(devpath('/api/deb/install'), {
						method: 'POST',
						headers: { 'Content-Type': 'application/json' },
						body: JSON.stringify({ path: this.path, password }),
					});
					if (!r.ok) {
						this.phase = 'ready';
						throw await api_error(r);
					}
					this.phase = 'installing';
					this.accepted = true;
					return r;
				},
				{ title: t('admin.install_title'), action: t('admin.install_ok') },
			);
			const reader = res.body!.getReader();
			const dec = new TextDecoder();
			for (;;) {
				const { value, done } = await reader.read();
				if (done) break;
				this.log += dec.decode(value, { stream: true });
				// apt's status lines: dependencies downloading, then dpkg's steps
				this.progress = install_progress(this.log, false);
			}
		} catch (e) {
			this.authorizing = false;
			if (e instanceof Cancelled) {
				this.phase = 'ready';
				return;
			}
			this.log += `\n${(e as Error).message}`;
		}
		this.authorizing = false;
		if (!/\[exit\] 0\s*$/.test(this.log)) return this.fail(this.last_line || t('installer.error_title'));
		this.progress = 1;
		// ZeroDesk updating itself restarts a few seconds after dpkg
		if (this.info?.package === 'zerodesk-cp0') return this.restart();
		notify('finder', this.title, t('installer.done', { name: this.title }));
		// the new app shows up in Applications and Launchpad
		revalidate('apps', data.apps).catch(() => {});
		window.dispatchEvent(new Event('zerodesk-apps-changed'));
		this.info = this.info && { ...this.info, installed: this.info.version };
		this.phase = 'ready';
	};

	private async restart() {
		this.phase = 'restarting';
		await new Promise((r) => setTimeout(r, 7000));
		for (let i = 0; i < 60; i++) {
			try {
				if ((await fetch(devpath('/api/session'), { cache: 'no-store' })).ok) return location.reload();
			} catch {
				/* not up yet */
			}
			await new Promise((r) => setTimeout(r, 1000));
		}
		location.reload();
	}
}
