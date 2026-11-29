import { mount } from 'svelte';
import Desktop from './components/Desktop/Desktop.svelte';
import Embed from './components/Desktop/Embed.svelte';
import { EMBED } from './lib/base.ts';
import './css/global.css';

// a home-screen web app on iOS (see --zd-safe-top in global.css)
if ((navigator as Navigator & { standalone?: boolean }).standalone) document.documentElement.classList.add('ios-app');

// ?embed=<window id>: just that window, inside another device's desktop
const app = mount(EMBED ? Embed : Desktop, {
	target: document.getElementById('root')!,
});

export default app;
