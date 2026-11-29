import { auto_destroy_effect_root } from './auto-destroy-effect-root.svelte.ts';

type Primitive = string | null | symbol | boolean | number | undefined | bigint;

const is_primitive = (val: any): val is Primitive => {
	return val !== Object(val) || val === null;
};

// A window of another device runs in an opaque-origin sandbox with no
// storage at all (PeerApp.svelte): there the values live in memory only.
function read(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}

function write(key: string, value: string) {
	try {
		localStorage.setItem(key, value);
	} catch {
		/* no storage here, or full: memory only */
	}
}

export function persisted<T>(key: string, initial: T) {
	const existing = read(key);

	const primitive = is_primitive(initial);
	let parsed_value: any = initial;
	try {
		if (existing) parsed_value = JSON.parse(existing);
	} catch {
		/* not ours: start from the defaults */
	}
	if (existing && !primitive && parsed_value && typeof parsed_value === 'object') {
		parsed_value = { ...initial, ...parsed_value };
	}

	let state = $state<T extends Primitive ? { value: T } : T>(
		primitive ? { value: parsed_value } : parsed_value,
	);

	auto_destroy_effect_root(() => {
		$effect(() => {
			// @ts-ignore
			write(key, JSON.stringify(primitive ? state.value : state));
		});
	});

	return state;
}
