import './mobile.css';
import { initMobile } from '../../lib/mobile';

// Deteksi mode mobile sedini mungkin agar tidak ada kilatan tata letak desktop.
initMobile();

export { default as MobileNav } from './MobileNav.svelte';
export { default as MobileKeys } from './MobileKeys.svelte';
