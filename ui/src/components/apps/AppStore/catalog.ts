import { preferences } from '🍎/state/preferences.svelte.ts';
import type { StoreApp } from '🍎/state/appstore.svelte.ts';

// What the App Store shows about a catalogue entry in the user's language:
// localized texts and category names, icons and tints, permission labels.

// the Store's localized summary and description (its locale keys: zh-CN, ja)
const store_locale = () => ({ zh: 'zh-CN', ja: 'ja' } as Record<string, string>)[preferences.lang];
const loc = (a: StoreApp) => {
	const l = store_locale();
	return l ? a.locales?.[l] : undefined;
};
export const title = (a: StoreApp) => loc(a)?.title || a.title;
export const summary = (a: StoreApp) => loc(a)?.summary || a.summary;
export const description = (a: StoreApp) => loc(a)?.description || a.description;

export const CATS: Record<string, [string, string, string]> = {
	'System Tools': ['系统工具', 'gear_alt', '#8e8e93'],
	'Radio & Comms': ['无线电与通信', 'antenna_radiowaves_left_right', '#ff9f0a'],
	Media: ['媒体', 'play_rectangle', '#ff375f'],
	'Hardware & IoT': ['硬件与物联网', 'cube_box', '#30b0c7'],
	Games: ['游戏', 'gamecontroller', '#bf5af2'],
	Lifestyle: ['生活', 'heart', '#ff453a'],
	Security: ['安全', 'lock_shield', '#32d74b'],
	Development: ['开发', 'hammer', '#64d2ff'],
	'Creative & Office': ['创作与办公', 'paintbrush', '#ffd60a'],
	AI: ['人工智能', 'sparkles', '#5e5ce6'],
	Education: ['教育', 'book', '#ac8e68'],
	Emulators: ['模拟器', 'square_stack_3d_up', '#ff6482'],
	Other: ['其他', 'ellipsis_circle', '#98989d'],
};
const CATS_JA: Record<string, string> = {
	'System Tools': 'システムツール',
	'Radio & Comms': '無線と通信',
	Media: 'メディア',
	'Hardware & IoT': 'ハードウェアと IoT',
	Games: 'ゲーム',
	Lifestyle: 'ライフスタイル',
	Security: 'セキュリティ',
	Development: '開発',
	'Creative & Office': 'クリエイティブとオフィス',
	AI: 'AI',
	Education: '教育',
	Emulators: 'エミュレータ',
	Other: 'その他',
};
// Flathub's main categories (agent/flathub.go): English, Chinese, Japanese names, icon, tint
const FH_CATS: Record<string, [string, string, string, string, string]> = {
	audiovideo: ['Audio & Video', '影音', 'オーディオとビデオ', 'play_rectangle', '#ff375f'],
	development: ['Developer Tools', '开发工具', '開発ツール', 'hammer', '#64d2ff'],
	education: ['Education', '教育', '教育', 'book', '#ac8e68'],
	game: ['Games', '游戏', 'ゲーム', 'gamecontroller', '#bf5af2'],
	graphics: ['Graphics & Photography', '图形与摄影', 'グラフィックと写真', 'paintbrush', '#ffd60a'],
	healthfitness: ['Health & Fitness', '健康与健身', 'ヘルスケアとフィットネス', 'heart', '#ff453a'],
	network: ['Networking', '网络', 'ネットワーク', 'globe', '#30b0c7'],
	office: ['Productivity', '效率', '仕事効率化', 'doc_text', '#ff9f0a'],
	science: ['Science', '科学', '科学', 'cube', '#32d74b'],
	system: ['System', '系统', 'システム', 'gear_alt', '#8e8e93'],
	utility: ['Utilities', '实用工具', 'ユーティリティ', 'wrench', '#98989d'],
};
export const FLATHUB_CATS = Object.keys(FH_CATS);
export const cat_icon = (c: string): [string, string] => (FH_CATS[c] ? [FH_CATS[c][3], FH_CATS[c][4]] : [CATS[c]?.[1] ?? 'app', CATS[c]?.[2] ?? '#8e8e93']);

export const cat_name = (c: string) => {
	const f = FH_CATS[c];
	if (f) return preferences.lang === 'zh' ? f[1] : preferences.lang === 'ja' ? f[2] : f[0];
	return preferences.lang === 'zh' ? (CATS[c]?.[0] ?? c) : preferences.lang === 'ja' ? (CATS_JA[c] ?? c) : c;
};

export const PERMS: Record<string, string> = {
	network: 'store.perm_network',
	camera: 'store.perm_camera',
	microphone: 'store.perm_microphone',
	imu: 'store.perm_imu',
	additional_hardware: 'store.perm_hardware',
	background_service: 'store.perm_background',
	external_display: 'store.perm_display',
};

// like the Mac App Store, an app is browsed under its primary (first) category
export const primary = (a: StoreApp) => a.categories[0] ?? 'Other';
