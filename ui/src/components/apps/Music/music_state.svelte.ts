import { devpath } from '🍎/lib/base.ts';
import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
import { data } from '🍎/state/app_preload.ts';
import { post } from '🍎/lib/api.ts';
import { upload_files, type Track } from './library.ts';

// One Music window's library and player. The audio element belongs to the
// window: created with it, silenced by destroy() when it closes. Audio streams
// from the Zero's ~/Music and plays on the computer.

export class MusicState {
	// last known library paints at once; a refresh follows (lib/swr)
	tracks = $state<Track[]>(cached<Track[]>('music') ?? []);
	loading = $state(!this.tracks.length);
	view = $state<'songs' | 'recent'>('songs');
	query = $state('');
	selected = $state<string | null>(null);
	upload_pct = $state<number | null>(null);

	readonly audio = new Audio();
	current = $state<Track | null>(null);
	playing = $state(false);
	position = $state(0);
	duration = $state(0);
	volume = $state(0.8);
	scrubbing = $state(false);
	shuffle = $state(false);
	repeat = $state<'off' | 'all' | 'one'>('off');

	shown = $derived.by(() => {
		const q = this.query.trim().toLowerCase();
		const list = q ? this.tracks.filter((x) => x.title.toLowerCase().includes(q)) : this.tracks;
		return this.view === 'recent' ? [...list].sort((a, b) => b.modified - a.modified).slice(0, 50) : list;
	});

	constructor() {
		const audio = this.audio;
		audio.preload = 'metadata';
		audio.volume = 0.8;
		audio.addEventListener('play', () => (this.playing = true));
		audio.addEventListener('pause', () => (this.playing = false));
		audio.addEventListener('ended', () => this.step(1, true));
		audio.addEventListener('loadedmetadata', () => {
			this.duration = audio.duration;
			if (this.current && !this.current.duration) {
				const p = this.current.path;
				this.tracks = this.tracks.map((x) => (x.path === p ? { ...x, duration: audio.duration } : x));
			}
		});
		audio.addEventListener('timeupdate', () => {
			if (!this.scrubbing) this.position = audio.currentTime;
		});
	}

	load = async () => {
		this.loading = !this.tracks.length;
		try {
			this.tracks = (await revalidate('music', data.music)) as Track[];
		} finally {
			this.loading = false;
		}
	};

	play = (track: Track) => {
		if (this.current?.path !== track.path) {
			this.current = track;
			this.audio.src = devpath(`/api/fs/get?path=${encodeURIComponent(track.path)}`);
		}
		this.audio.play().catch(() => (this.playing = false));
	};

	toggle = () => {
		if (!this.current) {
			const first = this.shown.find((x) => x.path === this.selected) ?? this.shown[0];
			if (first) this.play(first);
			return;
		}
		if (this.audio.paused) this.audio.play();
		else this.audio.pause();
	};

	step = (dir: 1 | -1, from_end = false) => {
		const audio = this.audio;
		const current = this.current;
		const shown = this.shown;
		if (!current) return;
		if (dir === -1 && audio.currentTime > 3) return void (audio.currentTime = 0);
		if (from_end && this.repeat === 'one') {
			audio.currentTime = 0;
			return void audio.play();
		}
		let next: Track | undefined;
		if (this.shuffle && shown.length > 1) {
			const others = shown.filter((x) => x.path !== current.path);
			next = others[Math.floor(Math.random() * others.length)];
		} else {
			const i = shown.findIndex((x) => x.path === current.path);
			next = shown[i + dir] ?? (this.repeat === 'all' ? shown[dir === 1 ? 0 : shown.length - 1] : undefined);
		}
		if (next) {
			this.selected = next.path;
			this.play(next);
		} else {
			audio.pause();
			audio.currentTime = 0;
		}
	};

	seek_input = (e: Event) => {
		this.position = +(e.currentTarget as HTMLInputElement).value;
	};

	seek_commit = () => {
		this.audio.currentTime = this.position;
		this.scrubbing = false;
	};

	move_to_trash = async (track: Track) => {
		await post('/api/fs/op', { op: 'trash', path: track.path });
		window.dispatchEvent(new Event('zerodesk-trash-changed'));
		if (this.current?.path === track.path) {
			this.audio.pause();
			this.current = null;
		}
		this.tracks = this.tracks.filter((x) => x.path !== track.path);
	};

	add = (files: File[]) => {
		if (!files.length) return;
		upload_files('~/Music', files, (p) => (this.upload_pct = p)).finally(() => {
			this.upload_pct = null;
			this.load();
		});
	};

	pick_files = () => {
		const input = document.createElement('input');
		input.type = 'file';
		input.multiple = true;
		input.accept = 'audio/*';
		input.onchange = () => this.add([...(input.files ?? [])]);
		input.click();
	};

	destroy() {
		this.audio.pause();
		this.audio.src = '';
	}
}
