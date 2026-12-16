import { writable, type Writable } from 'svelte/store';

// Host yang akan diisi ke input saat halaman Browser dibuka (dari openBrowserSettings / pesan allow-host).
export const pendingHost: Writable<string | null> = writable(null);
