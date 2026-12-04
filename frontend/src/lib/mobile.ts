// Mode mobile: tata letak satu panel dengan navigasi bawah, hanya untuk UI web (browser).
// Aplikasi desktop tidak pernah masuk mode ini, jadi jendela desktop yang disempitkan
// tetap memakai tata letak desktop.
import { get, writable } from 'svelte/store';
import { isWeb } from './ipc';
import { setTerminalFontScale, BASE_FONT_SIZE } from '../modules/terminal/font-scale';

/** Lebar sempit (HP portrait) atau layar pendek berbasis sentuhan (HP landscape). */
export const MOBILE_QUERY = '(max-width: 768px), (max-height: 500px) and (pointer: coarse)';

export type MobileView = 'left' | 'center' | 'right';

export const isMobile = writable(false);
/** Panel yang sedang tampil di mode mobile: daftar sesi (left), terminal/konten (center), file (right). */
export const mobileView = writable<MobileView>('center');

/** Ctrl "lengket" dari bar tombol: berlaku untuk satu karakter berikutnya dari keyboard. */
export const ctrlSticky = writable(false);

/** Keyboard virtual sedang terbuka: UI masuk mode fokus (bar atas dan navigasi disembunyikan). */
export const kbdOpen = writable(false);

const SCALE_KEY = 'shikigami.mobile.termScale';
export const TERM_SCALE_MIN = 50;
export const TERM_SCALE_MAX = 180;
const clampScale = (n: number) => Math.min(TERM_SCALE_MAX, Math.max(TERM_SCALE_MIN, Math.round(n / 5) * 5));

function loadScale(): number {
  try {
    const n = Number(localStorage.getItem(SCALE_KEY));
    return n ? clampScale(n) : 100;
  } catch {
    return 100;
  }
}
/** Ukuran font terminal (persen dari ukuran dasar) khusus mode mobile. */
export const termScale = writable(100);

export function setTermScale(percent: number): void {
  const v = clampScale(percent);
  termScale.set(v);
  setTerminalFontScale(v);
  try { localStorage.setItem(SCALE_KEY, String(v)); } catch { /* penyimpanan dimatikan */ }
}
export function zoomTerm(step: number): void {
  setTermScale(get(termScale) + step);
}

/** Terminal yang sedang tampil (bukan yang tersembunyi di tab/panel lain). */
function visibleXterm(): HTMLElement | null {
  const ae = document.activeElement?.closest?.('.xterm') as HTMLElement | null;
  if (ae) return ae;
  for (const el of document.querySelectorAll<HTMLElement>('.xterm')) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== 'hidden' && el.offsetParent) return el;
  }
  return null;
}

/**
 * Pilih font terbesar yang masih memuat `cols` kolom di lebar terminal saat ini, supaya TUI
 * (mis. Claude) yang dirancang untuk 80 kolom tidak terpotong atau membungkus. Mengembalikan
 * persen skala yang dipakai; di portrait HP hasilnya kecil, di landscape lebih besar.
 */
export function fitTermCols(cols = 80): number {
  const el = visibleXterm();
  if (!el) return get(termScale);
  const host = el.parentElement ?? el;
  const avail = host.clientWidth - 16; // scrollbar dan padding
  const ctx = document.createElement('canvas').getContext('2d');
  if (!ctx) return get(termScale);
  const family = getComputedStyle(el.querySelector('.xterm-rows') ?? el).fontFamily;
  for (let pct = TERM_SCALE_MAX; pct >= TERM_SCALE_MIN; pct -= 5) {
    ctx.font = `${Math.round((BASE_FONT_SIZE * pct) / 100)}px ${family}`;
    if (Math.floor(avail / ctx.measureText('W').width) >= cols) {
      setTermScale(pct);
      return pct;
    }
  }
  setTermScale(TERM_SCALE_MIN);
  return TERM_SCALE_MIN;
}

/** Cubit dua jari di atas terminal untuk memperbesar/memperkecil font. */
function initPinch(): void {
  let startDist = 0;
  let startScale = 100;
  const dist = (t: TouchList) => Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY);
  const onXterm = (e: TouchEvent) => (e.target as Element | null)?.closest?.('.xterm') != null;
  document.addEventListener('touchstart', (e) => {
    if (e.touches.length === 2 && onXterm(e)) { startDist = dist(e.touches); startScale = get(termScale); }
    else startDist = 0;
  }, { passive: true });
  document.addEventListener('touchmove', (e) => {
    if (!startDist || e.touches.length !== 2) return;
    e.preventDefault();
    const next = clampScale(startScale * (dist(e.touches) / startDist));
    if (next !== get(termScale)) setTermScale(next);
  }, { passive: false });
  document.addEventListener('touchend', () => { startDist = 0; }, { passive: true });
}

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

  let baseW = 0;
  let baseH = 0;
  const syncViewport = () => {
    // Saat keyboard virtual terbuka, visual viewport mengecil. #app mengikutinya supaya
    // bar tombol terminal tetap di atas keyboard dan input tidak tertutup.
    const h = vv ? vv.height : window.innerHeight;
    const t = vv ? vv.offsetTop : 0;
    root.style.setProperty('--vvh', `${Math.round(h)}px`);
    root.style.setProperty('--vvt', `${Math.round(t)}px`);
    // Keyboard terbuka bila visual viewport jauh lebih pendek dari layar dan ada kolom input yang fokus.
    const ae = document.activeElement as HTMLElement | null;
    const typing = !!ae && (ae.tagName === 'TEXTAREA' || ae.tagName === 'INPUT' || ae.isContentEditable);
    const w = vv ? vv.width : window.innerWidth;
    // Tinggi terbesar yang pernah terlihat pada lebar ini = layar tanpa keyboard (diatur ulang saat rotasi).
    if (Math.abs(w - baseW) > 1) { baseW = w; baseH = h; } else baseH = Math.max(baseH, h);
    const open = typing && h < baseH * 0.75;
    root.classList.toggle('kbd', open && mq.matches);
    kbdOpen.set(open && mq.matches);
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
  document.addEventListener('focusin', () => { if (mq.matches) syncViewport(); });
  document.addEventListener('focusout', () => setTimeout(() => { if (mq.matches) syncViewport(); }, 50));
  termScale.set(loadScale());
  setTerminalFontScale(get(termScale));
  initPinch();
  apply();
}
