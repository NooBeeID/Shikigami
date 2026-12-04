// Mode mobile: tata letak satu panel dengan navigasi bawah, hanya untuk UI web (browser).
// Aplikasi desktop tidak pernah masuk mode ini, jadi jendela desktop yang disempitkan
// tetap memakai tata letak desktop.
import { get, writable } from 'svelte/store';
import { isWeb } from './ipc';

/** Lebar sempit (HP portrait) atau layar pendek berbasis sentuhan (HP landscape). */
export const MOBILE_QUERY = '(max-width: 768px), (max-height: 500px) and (pointer: coarse)';

export type MobileView = 'left' | 'center' | 'right';

export const isMobile = writable(false);
/** Panel yang sedang tampil di mode mobile: daftar sesi (left), terminal/konten (center), file (right). */
export const mobileView = writable<MobileView>('center');

/** Ctrl "lengket" dari bar tombol: berlaku untuk satu karakter berikutnya dari keyboard. */
export const ctrlSticky = writable(false);

export function showView(v: MobileView): void {
  mobileView.set(v);
}

/**
 * Terapkan Ctrl lengket pada data input terminal. Hanya satu karakter huruf/simbol kontrol
 * yang diubah (a–z, [ \ ] ^ _ @); sisanya lewat apa adanya. Sekali pakai.
 */
export function applyStickyMods(d: string): string {
  if (!get(ctrlSticky)) return d;
  if (d.length !== 1) return d; // escape sequence (panah, dll.) tidak diubah
  const c = d.toLowerCase().charCodeAt(0);
  let out = d;
  if (c >= 0x61 && c <= 0x7a) out = String.fromCharCode(c - 0x60);
  else if (d === '@') out = '\x00';
  else if (d === '[') out = '\x1b';
  else if (d === '\\') out = '\x1c';
  else if (d === ']') out = '\x1d';
  else if (d === '^') out = '\x1e';
  else if (d === '_') out = '\x1f';
  else return d; // karakter lain tidak punya padanan Ctrl; biarkan Ctrl lengket tetap aktif
  ctrlSticky.set(false);
  return out;
}

let started = false;

/**
 * Pasang deteksi mode mobile dan penyesuaian viewport (keyboard virtual). Dipanggil sekali;
 * tidak melakukan apa pun di luar mode web.
 */
export function initMobile(): void {
  if (started || !isWeb || typeof window === 'undefined') return;
  started = true;
  const root = document.documentElement;
  const mq = window.matchMedia(MOBILE_QUERY);
  const vv = window.visualViewport;

  const syncViewport = () => {
    // Saat keyboard virtual terbuka, visual viewport mengecil. #app mengikutinya supaya
    // bar tombol terminal tetap di atas keyboard dan input tidak tertutup.
    const h = vv ? vv.height : window.innerHeight;
    const t = vv ? vv.offsetTop : 0;
    root.style.setProperty('--vvh', `${Math.round(h)}px`);
    root.style.setProperty('--vvt', `${Math.round(t)}px`);
    if (t !== 0) window.scrollTo(0, 0);
  };

  const apply = () => {
    isMobile.set(mq.matches);
    root.classList.toggle('mobile', mq.matches);
    if (mq.matches) syncViewport();
  };
  mq.addEventListener('change', apply);
  vv?.addEventListener('resize', () => { if (mq.matches) syncViewport(); });
  vv?.addEventListener('scroll', () => { if (mq.matches) syncViewport(); });
  window.addEventListener('orientationchange', () => setTimeout(apply, 150));
  apply();
}
