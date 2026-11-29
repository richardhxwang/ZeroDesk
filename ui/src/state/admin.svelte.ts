import { ApiError } from '🍎/lib/api.ts';

// Administrator actions ask for the device user's password, like the
// CardputerZero Store and macOS. The password is sent once with the action
// and never stored (agent/privileged.go).
export type AdminPrompt = {
	/** the dialog title, e.g. "ZeroDesk is trying to install new software." */
	title?: string;
	/** the confirm button, e.g. "Install Software" */
	action?: string;
	/** on a phone the sheet shows the app it is about (iOS install sheet) */
	app?: { name: string; icon?: string };
	/** the phone sheet's title and button, when they differ from the Mac's */
	source?: string;
	short?: string;
};

export const admin = $state({
	open: false,
	wrong: false,
	prompt: {} as AdminPrompt,
	resolve: null as ((password: string | null) => void) | null,
});

// One panel at a time. Actions that ask for the password while it is open
// (Update All hands several over at once) wait for it: one asking the same
// thing shares its answer, another gets its own panel after it.
type Ask = { prompt: AdminPrompt; wrong: boolean; waiting: ((password: string | null) => void)[] };
const asks: Ask[] = [];

const same_ask = (a: AdminPrompt, b: AdminPrompt) => a.title === b.title && a.action === b.action && a.source === b.source && a.short === b.short;

function show() {
	const next = asks[0];
	if (!next) return;
	admin.wrong = next.wrong;
	admin.prompt = next.prompt;
	admin.resolve = answer_all;
	admin.open = true;
}

function ask(wrong: boolean, prompt: AdminPrompt): Promise<string | null> {
	return new Promise((resolve) => {
		const join = asks.find((a) => same_ask(a.prompt, prompt));
		if (join) {
			join.waiting.push(resolve);
			// about several apps now: the panel names none of them
			if (join.prompt.app && join.prompt.app.name !== prompt.app?.name) join.prompt = { ...join.prompt, app: undefined };
			join.wrong ||= wrong;
			if (join === asks[0]) {
				admin.prompt = join.prompt;
				admin.wrong = join.wrong;
			}
			return;
		}
		asks.push({ prompt, wrong, waiting: [resolve] });
		if (asks.length === 1) show();
	});
}

function answer_all(password: string | null) {
	const done = asks.shift();
	for (const r of done?.waiting ?? []) r(password);
	// the next panel after this one has closed (the sheet clears its field on opening)
	if (asks.length) setTimeout(show, 0);
}

export function answer(password: string | null) {
	const r = admin.resolve;
	admin.open = false;
	admin.resolve = null;
	r?.(password);
}

export class Cancelled extends Error {}

/** Run fn; when the device asks for the password, ask the user and try again. */
export async function as_admin<T>(fn: (password?: string) => Promise<T>, prompt: AdminPrompt = {}): Promise<T> {
	let password: string | undefined;
	for (let attempt = 0; ; attempt++) {
		try {
			return await fn(password);
		} catch (e) {
			if (!(e instanceof ApiError && e.need_password) || attempt >= 3) throw e;
			const p = await ask(attempt > 0, prompt);
			if (p === null) throw new Cancelled('cancelled');
			password = p;
		}
	}
}
