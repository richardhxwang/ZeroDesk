import { api, post } from '🍎/lib/api.ts';
import { t } from '🍎/state/i18n.svelte.ts';

// Voice Memos' recording state: the Zero's microphone records through the
// agent (/api/rec/*) into ~/Recordings; while it records, the window polls
// the status (elapsed time, live levels) to draw the recording view.

export type Status = { recording: boolean; paused?: boolean; elapsed?: number; levels?: number[]; path?: string; error?: string };

/** 00:11.90 — the big timer */
export function fmt_cs(s: number) {
	const cs = Math.floor(Math.max(0, s) * 100);
	const m = Math.floor(cs / 6000);
	const sec = Math.floor((cs % 6000) / 100);
	return `${String(m).padStart(2, '0')}:${String(sec).padStart(2, '0')}.${String(cs % 100).padStart(2, '0')}`;
}

/** One per Voice Memos window; dispose() when the window component goes. */
export class Recording {
	status = $state<Status>({ recording: false });
	/** the window's one error line (recording, renaming, …) */
	error = $state('');
	/** when the last status arrived, to smooth the live waveform between polls */
	status_at = 0;

	#poll: ReturnType<typeof setInterval> | undefined;
	// Replies that arrive once the window is gone must not load, select or poll.
	// During the close animation the window is still here (a reopen then brings
	// this same component back), so only dispose (onDestroy) ends it.
	#alive = true;
	live = () => this.#alive;

	/** (Re)start polling the recording status; never after the window has closed (callers await first). */
	start_poll() {
		clearInterval(this.#poll);
		if (this.live()) this.#poll = setInterval(() => this.refresh_status(), 120);
	}

	async refresh_status() {
		try {
			this.status = await api<Status>('/api/rec/status');
			this.status_at = performance.now();
			if (this.status.error) {
				this.error = this.status.error === 'microphone unavailable' ? t('rec.mic_busy') : this.status.error;
				clearInterval(this.#poll);
			}
		} catch {
			/* keep last state */
		}
	}

	/** `before` runs first (the player pauses) */
	async start(before: () => void) {
		this.error = '';
		try {
			before();
			await post('/api/rec/start', {});
			await this.refresh_status();
			this.start_poll();
		} catch (e) {
			this.error = (e as Error).message;
		}
	}

	async set_paused(paused: boolean) {
		try {
			await post('/api/rec/pause', { paused });
			await this.refresh_status();
		} catch (e) {
			this.error = (e as Error).message;
		}
	}

	/** `after` gets the new recording's path; its failures show like the stop's own */
	async stop(after: (path: string) => Promise<void>) {
		clearInterval(this.#poll);
		try {
			const r = await post<{ path: string }>('/api/rec/stop', {});
			this.status = { recording: false };
			await after(r.path);
		} catch (e) {
			this.error = (e as Error).message;
		}
	}

	dispose() {
		this.#alive = false;
		clearInterval(this.#poll);
	}
}
