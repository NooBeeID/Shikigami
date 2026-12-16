# Plan: Toolbar dan viewport berskala

## Metadata

- Tiket: `internal-browser-ticket-05-browser-responsive` (`docs/tickets/internal-browser-ticket-05-browser-responsive.md`)
- Fitur: `responsive-ui` (Toolbar dan viewport berskala)
- Overview bersama: `docs/plans/internal-browser-ticket-05-browser-responsive/overview.md` (baca bagian 1, 2.1-2.6; jangan diubah)
- ownedPaths:
  - `frontend/src/modules/browser/responsive/ResponsiveToolbar.svelte`
  - `frontend/src/modules/browser/responsive/ViewportFrame.svelte`
  - `frontend/src/modules/browser/responsive/index.ts`
- Depends on foundation: YA. Foundation (`00-foundation.md`) sudah membuat `browser/extensions.ts`, edit minimal `BrowserTab.svelte`, dan STUB ketiga berkas di atas plus `presets.ts`/`model.ts`. Fitur ini MENIMPA seluruh isi stub milik sendiri (hapus komentar `STUB`). `presets.ts`/`model.ts` dikerjakan agen lain (`responsive-model`) secara paralel; di sini hanya diimpor.

## Tujuan

Membuat UI responsif pada tab browser: toolbar tambahan (dropdown preset, input width/height, rotate, zoom Fit/50/75/100, ikon info dengan tooltip keterbatasan) dan bingkai viewport berskala (iframe berukuran persis `width x height`, `transform: scale`, dipusatkan, tiga gagang seret). Seluruh perubahan disimpan ke `tab.browserConfig.viewport` lewat `layout.updateTab`, dan iframe tidak boleh dibuat ulang saat ukuran berubah. Memenuhi semua acceptance criteria fitur `responsive-ui` pada tiket.

## Path yang dimiliki

HANYA tiga berkas ini yang boleh dibuat/diubah:

- `frontend/src/modules/browser/responsive/ResponsiveToolbar.svelte`
- `frontend/src/modules/browser/responsive/ViewportFrame.svelte`
- `frontend/src/modules/browser/responsive/index.ts`

Dilarang menyentuh: `presets.ts`, `model.ts` (milik `responsive-model`), `browser/index.ts` (wiring), `browser/extensions.ts`, `BrowserTab.svelte`, `NavBar.svelte`, `layout/*`, `lib/stores/layout.ts`, `persist/*`, `client.ts`, `main.ts`, `internal/`, `cmd/`, `modules/settings/`, `modules/terminal/`, `browser/emulation/`, `browser/detect/`. Kebutuhan perubahan di luar ownedPaths dicatat di hasil akhir, bukan diedit.

## Kontrak

Dipakai (persis seperti overview, jangan ubah signature; boleh sementara berupa stub saat dikerjakan, nilai nyata datang dari `responsive-model`):

- Dari `./presets`: `PRESETS: DevicePreset[]` (urutan iphone-se, iphone-15, pixel, ipad, laptop, responsive; field `id`, `label`, `width`, `height`, ...), `DEFAULT_VIEWPORT`, tipe `ViewportConfig`, `ViewportPresetId`, `ViewportZoom`.
- Dari `./model`: `clampSize(n)`, `applyPreset(cfg, id)`, `rotate(cfg)`, `setSize(cfg, w, h)`, `fitScale(vw, vh, cw, ch)`, `effectiveScale(cfg, cw, ch)`, `normalizeViewport(raw)`, `createViewportSaver(write, getCurrent, delayMs?)` mengembalikan `ViewportSaver { save(cfg); flush(); cancel() }`, `MIN_SIZE`, `MAX_SIZE`. (`mergeViewport` dipakai internal oleh saver; tidak perlu dipanggil di UI.)
- Dari `../extensions` (hanya di `index.ts`): `registerToolbarExtra(c: ToolbarExtraComponent): () => void`, `registerViewportWrapper(c: ViewportWrapperComponent): () => void`, tipe `ToolbarExtraComponent`, `ViewportWrapperComponent`, `BrowserExtensionProps`.
- Dari `../../../lib/stores/layout`: `layout` (`layout.updateTab(paneId, tabId, { browserConfig })`; `browserConfig` MENGGANTIKAN utuh, sehingga merge ditangani saver via `getCurrent`).
- Dari `../../layout/model`: tipe `Tab` (`import type`).

Disediakan:

- `ResponsiveToolbar.svelte`: props `{ pane: Tab; paneId: string }` (kompatibel dengan `ToolbarExtraComponent`).
- `ViewportFrame.svelte`: props `{ pane: Tab; paneId: string; children: Snippet }` (kompatibel dengan `ViewportWrapperComponent`).
- `index.ts`:
  ```ts
  export { default as ResponsiveToolbar } from './ResponsiveToolbar.svelte';
  export { default as ViewportFrame } from './ViewportFrame.svelte';
  export * from './presets';
  export * from './model';
  export function registerResponsive(): void;   // idempoten
  ```
- Tooltip teks persis: `Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi.`

Konvensi: Svelte 5 (runes, `$props`, snippet), TypeScript ketat, teks UI/komentar Indonesia, identifier Inggris, tanpa dependensi baru, tanpa unit test. Gaya memakai variabel CSS `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent` dengan fallback (mis. `var(--border, #333)`), ikon SVG inline kecil.

## Langkah

### 1. `ResponsiveToolbar.svelte`

Timpa stub. Isi:

- `<script lang="ts">`:
  - Impor: `onDestroy, untrack` dari `svelte`; `type { Tab }` dari `../../layout/model`; `{ layout }` dari `../../../lib/stores/layout`; `{ PRESETS, type ViewportConfig, type ViewportPresetId, type ViewportZoom }` dari `./presets`; `{ applyPreset, rotate, setSize, normalizeViewport, createViewportSaver, MIN_SIZE, MAX_SIZE }` dari `./model`.
  - `let { pane, paneId }: { pane: Tab; paneId: string } = $props();`
  - `const tabId = untrack(() => pane.id);`
  - `const cfg = $derived(normalizeViewport(pane.browserConfig?.viewport));`
  - Saver: `const saver = createViewportSaver((bc) => layout.updateTab(paneId, tabId, { browserConfig: bc }), () => pane.browserConfig);` (closure membaca `pane` terbaru; `paneId` boleh dibaca langsung karena tidak berubah selama komponen hidup).
  - `function commit(next: ViewportConfig) { saver.save(next); saver.flush(); }` (semua aksi toolbar bersifat diskrit, jadi langsung ditulis).
  - Handler:
    - `onPreset(e: Event)`: baca `(e.currentTarget as HTMLSelectElement).value as ViewportPresetId` -> `commit(applyPreset(cfg, id))`.
    - `onRotate()`: `commit(rotate(cfg))`.
    - `onZoom(z: ViewportZoom)`: `commit({ ...cfg, zoom: z })`.
    - `commitSize(el: HTMLInputElement, axis: 'w' | 'h')`: `const n = Number(el.value)`; hitung `next = setSize(cfg, axis === 'w' ? n : cfg.width, axis === 'h' ? n : cfg.height)` (NaN ditangani `clampSize` di model); `commit(next)`; lalu paksa tampilan sinkron: `el.value = String(axis === 'w' ? next.width : next.height)` (perlu agar input yang diisi sampah/di luar batas kembali ke nilai valid walau state tidak berubah).
    - `onSizeKey(e: KeyboardEvent, axis)`: Enter -> `commitSize(...)` lalu `blur()`; Escape -> kembalikan `el.value` ke nilai cfg dan `blur()`. Hentikan propagasi (`e.stopPropagation()`) agar tidak mengganggu pintasan aplikasi.
  - `onDestroy(() => saver.flush());` (tidak ada listener global lain).
  - Konstanta `ZOOMS: { value: ViewportZoom; label: string }[] = [{ value:'fit', label:'Fit' }, { value:50, label:'50%' }, { value:75, label:'75%' }, { value:100, label:'100%' }]`.
  - Konstanta `TOOLTIP = 'Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi.'`.
- Markup (satu baris flex `.rt`, `role="toolbar"`, `aria-label="Viewport responsif"`):
  1. `<select class="rt-select" value={cfg.preset} onchange={onPreset} aria-label="Preset device">` dengan `{#each PRESETS as p (p.id)}<option value={p.id}>{p.label}</option>{/each}`.
  2. `<input type="number" class="rt-num" min={MIN_SIZE} max={MAX_SIZE} step="1" value={cfg.width} aria-label="Lebar viewport" onblur={(e) => commitSize(e.currentTarget, 'w')} onkeydown={(e) => onSizeKey(e, 'w')} />`, teks `x` (aria-hidden), lalu input tinggi serupa (`'h'`, `value={cfg.height}`). Hapus spinner bawaan lewat CSS bila mengganggu (opsional).
  3. Tombol rotate `<button class="rt-btn" onclick={onRotate} title="Putar (rotate)" aria-label="Putar viewport" aria-pressed={cfg.rotated}>` dengan SVG inline kecil (panah melingkar, 14px, `stroke="currentColor"`). Beri kelas `active` saat `cfg.rotated`.
  4. Kelompok zoom `<div class="rt-group" role="group" aria-label="Zoom">` berisi tombol per `ZOOMS` (`class:active={cfg.zoom === z.value}`, `aria-pressed`, `onclick={() => onZoom(z.value)}`).
  5. Ikon info: `<span class="rt-info" tabindex="0" role="img" aria-label={TOOLTIP} title={TOOLTIP}>` berisi SVG info 14px dan `<span class="rt-tip" role="tooltip">{TOOLTIP}</span>` yang tampil via CSS saat `:hover`/`:focus` (posisi `absolute`, di bawah ikon, `z-index` tinggi, `white-space: normal; width: 240px`, latar `var(--bg-elev, #222)`, border `var(--border, #333)`). Bila toolbar bisa terpotong `overflow`, ikon boleh bergantung pada atribut `title` sebagai cadangan (sudah ada).
- `<style>`: `.rt { display:flex; align-items:center; gap:6px; padding:0 6px; font-size:12px; color: var(--fg,#ddd); }`; kontrol tinggi seragam ~24px, border `var(--border,#333)`, latar `var(--bg,#111)`, hover `var(--bg-hover,#2a2a2a)`, `.active` memakai `var(--accent,#4a9eff)` (latar atau border); `.rt-num { width: 56px; }`. Ikuti tampilan tombol di `NavBar.svelte` (baca sekilas untuk konsistensi, jangan diedit).
- Tidak ada `window`/`document` listener. Fokus keyboard tidak dicuri (tidak ada autofocus).

### 2. `ViewportFrame.svelte`

Timpa stub. Isi:

- `<script lang="ts">`:
  - Impor: `onMount, onDestroy, untrack` dari `svelte`; `type { Snippet }` dari `svelte`; `type { Tab }`; `layout`; `type { ViewportConfig }` dari `./presets`; `{ clampSize, setSize, normalizeViewport, effectiveScale, createViewportSaver }` dari `./model`.
  - `let { pane, paneId, children }: { pane: Tab; paneId: string; children: Snippet } = $props();`
  - `const tabId = untrack(() => pane.id);`
  - State: `let cw = $state(0); let ch = $state(0);` (ukuran kontainer), `let containerEl: HTMLDivElement | undefined = $state();`, `let innerEl: HTMLDivElement | undefined = $state();`, `let live = $state<ViewportConfig | null>(null);` (ukuran sementara selama seret), `let frozenScale = $state<number | null>(null);` (skala dibekukan selama seret), `let dragging = $state(false);`.
  - Derived: `const stored = $derived(normalizeViewport(pane.browserConfig?.viewport));` `const cfg = $derived(live ?? stored);` `const scale = $derived(frozenScale ?? effectiveScale(cfg, cw, ch));` `const outerW = $derived(cfg.width * scale);` `const outerH = $derived(cfg.height * scale);`
  - Saver sama seperti toolbar: `createViewportSaver((bc) => layout.updateTab(paneId, tabId, { browserConfig: bc }), () => pane.browserConfig)`; delay default 200 ms.
  - ResizeObserver: di `onMount`, `const ro = new ResizeObserver(() => { if (containerEl) { cw = containerEl.clientWidth; ch = containerEl.clientHeight; } }); ro.observe(containerEl); cw/ch awal dibaca sekali`; simpan `ro` untuk `onDestroy` (`ro.disconnect()`). Gunakan `clientWidth/clientHeight`, BUKAN `window.innerWidth`.
  - Seret (satu fungsi generik untuk tiga gagang), tipe `type Axis = 'x' | 'y' | 'xy'`:
    ```ts
    let drag: { axis: Axis; id: number; el: HTMLElement; x0: number; y0: number; w0: number; h0: number; k: number } | null = null;
    function onHandleDown(e: PointerEvent, axis: Axis)
    function onHandleMove(e: PointerEvent)
    function onHandleUp(e: PointerEvent)
    ```
    - `onHandleDown`: abaikan bila `e.button !== 0` atau `!innerEl`; `e.preventDefault()`; `const el = e.currentTarget as HTMLElement; el.setPointerCapture(e.pointerId);` Hitung skala NYATA: `const rect = innerEl.getBoundingClientRect(); const k = innerEl.offsetWidth > 0 && rect.width > 0 ? rect.width / innerEl.offsetWidth : (scale || 1);` (mencakup `scale()` dan zoom aplikasi `document.documentElement.style.zoom`). Simpan `drag = { axis, id: e.pointerId, el, x0: e.clientX, y0: e.clientY, w0: cfg.width, h0: cfg.height, k }`; `frozenScale = scale;` (bekukan agar bingkai tidak berubah skala di bawah kursor selama seret mode Fit); `live = cfg`; `dragging = true`.
    - `onHandleMove`: bila `!drag || e.pointerId !== drag.id` return; `const dw = (e.clientX - drag.x0) / drag.k; const dh = (e.clientY - drag.y0) / drag.k;` `const w = drag.axis === 'y' ? drag.w0 : drag.w0 + dw; const h = drag.axis === 'x' ? drag.h0 : drag.h0 + dh;` `live = setSize(stored, w, h)` (di-clamp oleh model dan preset menjadi `responsive`; basis `stored` agar `zoom`/`rotated` dipertahankan; simpan `live` lalu `saver.save(live)` untuk debounce).
    - `onHandleUp` (juga dipasang pada `onpointercancel` dan `onlostpointercapture`): bila `!drag` return; lepas capture dengan `try { drag.el.releasePointerCapture(drag.id) } catch {}`; `drag = null`; `dragging = false`; `frozenScale = null`; `saver.flush()`; lalu `live = null` SETELAH flush (nilai tersimpan sudah menjadi sumber `stored`, sehingga tidak berkedip; karena `layout.updateTab` sinkron, aman). Idempoten: panggilan kedua (mis. `lostpointercapture` setelah `pointerup`) tidak melakukan apa-apa karena `drag` sudah null.
  - `onDestroy(() => { ro?.disconnect(); saver.flush(); drag = null; })`. Tidak ada listener window/document; semua event dipasang langsung pada elemen gagang lewat atribut Svelte sehingga otomatis terlepas.
- Markup (struktur DOM HARUS stabil; `{@render children()}` TEPAT SATU kali, tidak berada di dalam `{#if}`/`{#key}`/`{#each}`):
  ```svelte
  <div class="vf" class:dragging bind:this={containerEl}>
    <div class="sizer" style:width="{outerW}px" style:height="{outerH}px">
      <div class="inner" bind:this={innerEl}
           style:width="{cfg.width}px" style:height="{cfg.height}px"
           style:transform="scale({scale})">
        {@render children()}
      </div>
      <div class="handle h-right"  role="separator" aria-orientation="vertical"   aria-label="Ubah lebar"  onpointerdown={(e) => onHandleDown(e, 'x')}  onpointermove={onHandleMove} onpointerup={onHandleUp} onpointercancel={onHandleUp} onlostpointercapture={onHandleUp}></div>
      <div class="handle h-bottom" role="separator" aria-orientation="horizontal" aria-label="Ubah tinggi"  onpointerdown={(e) => onHandleDown(e, 'y')}  ... ></div>
      <div class="handle h-corner" role="separator" aria-label="Ubah lebar dan tinggi" onpointerdown={(e) => onHandleDown(e, 'xy')} ... ></div>
    </div>
  </div>
  ```
  (tuliskan handler lengkap pada ketiga gagang; elemen non-interaktif dengan `role="separator"` cukup untuk menekan peringatan a11y, tambahkan `<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->` bila `npm run check` mengeluh.)
- `<style>`:
  - `.vf { position:absolute; inset:0; overflow:auto; background: var(--bg-elev, #1a1a1a); }`
  - `.sizer { position:relative; margin:0 auto; flex:none; }` (pembungkus luar berukuran `w*s x h*s`; dipusatkan horizontal lewat `margin: 0 auto`).
  - `.inner { transform-origin: top left; position:absolute; top:0; left:0; }` dan `.inner :global(iframe) { width:100%; height:100%; }` TIDAK perlu karena `.frame` di `BrowserTab` sudah `100% x 100%`; jangan menimpa CSS iframe selain `pointer-events`.
  - `.dragging :global(iframe) { pointer-events: none; }` (iframe tidak menelan event selama seret; otomatis kembali saat kelas `dragging` dilepas; jangan mengubah `pointer-events` ancestor lain, karena drag pane memakai `body.pane-dragging`).
  - `.handle { position:absolute; touch-action:none; z-index:2; }`; `.h-right { top:0; right:-5px; width:10px; height:100%; cursor:ew-resize; }`; `.h-bottom { left:0; bottom:-5px; height:10px; width:100%; cursor:ns-resize; }`; `.h-corner { right:-6px; bottom:-6px; width:14px; height:14px; cursor:nwse-resize; z-index:3; }`; hover/aktif memberi warna `var(--accent,#4a9eff)` tipis (opacity). Karena gagang menjorok 5px keluar `.sizer`, beri `.vf { padding: 0 8px 8px 8px; box-sizing: border-box; }` agar gagang tidak terpotong `overflow`. Hati-hati: padding mengubah `clientWidth`; hitung `cw/ch` dari `clientWidth - padding` (kurangi 16 dan 8) atau, lebih sederhana, pindahkan padding ke wrapper `.sizer` margin; pilih satu cara dan pastikan mode Fit tidak memunculkan scrollbar (acceptance: Fit muat tanpa scroll).
  - `.vf` memakai `overflow:auto` sehingga bingkai lebih besar dari kontainer (zoom 100% dan ukuran besar) bisa digulir.
- Catatan perilaku: tab tanpa `browserConfig.viewport` -> `normalizeViewport` -> `DEFAULT_VIEWPORT` (bingkai 390x844 diskalakan fit); wajar. Iframe tidak dibuat ulang karena `children` berada di posisi DOM tetap dan hanya style yang berubah.

### 3. `index.ts`

Timpa stub:

```ts
import ResponsiveToolbar from './ResponsiveToolbar.svelte';
import ViewportFrame from './ViewportFrame.svelte';
import { registerToolbarExtra, registerViewportWrapper } from '../extensions';

export { ResponsiveToolbar, ViewportFrame };
export * from './presets';
export * from './model';

let unregister: (() => void) | null = null;

/** Mendaftarkan toolbar dan viewport wrapper ke BrowserTab. Idempoten. Dipanggil oleh langkah Wiring, bukan di sini. */
export function registerResponsive(): void {
  if (unregister) return;
  const offToolbar = registerToolbarExtra(ResponsiveToolbar);
  const offFrame = registerViewportWrapper(ViewportFrame);
  unregister = () => { offToolbar(); offFrame(); };
}
```

(Jika svelte-check menolak tipe komponen pada `registerToolbarExtra`, cast `as unknown as ToolbarExtraComponent` / `ViewportWrapperComponent` dengan `import type` dari `../extensions`; jangan mengubah `extensions.ts`.) Jangan memanggil `registerResponsive()` dari mana pun dan jangan mengekspor `unregister`.

### 4. Verifikasi

- `cd frontend && npm run build` harus lulus. Bila `responsive-model` belum selesai, build memakai stub Foundation (signature sama) dan tetap harus lulus.
- `cd frontend && npm run check` (informatif): tidak boleh ada galat baru pada tiga berkas milik fitur ini.
- Pastikan tidak ada komentar `STUB` tersisa di tiga berkas.
- Telaah mandiri terhadap acceptance: `{@render children()}` tepat satu kali tanpa pembungkus kondisional; semua observer/timer dibersihkan di `onDestroy`; pointer capture dilepas pada `pointerup`/`pointercancel`/`lostpointercapture`; skala seret memakai `getBoundingClientRect().width / offsetWidth`.
- Verifikasi manual (dicatat sebagai `deferredManual` bila aplikasi tidak bisa dijalankan): preset, rotate, input manual -> preset Responsive, zoom Fit/50/75/100, seret gagang pada zoom aplikasi 75/100/150% tanpa selisih kursor, seret melewati iframe tidak macet, `window.innerWidth` di halaman uji sama dengan width, ukuran berubah tanpa reload iframe, tooltip tampil, state pulih setelah restart.

## Perubahan

Diubah (menimpa stub Foundation):
- `frontend/src/modules/browser/responsive/ResponsiveToolbar.svelte`
- `frontend/src/modules/browser/responsive/ViewportFrame.svelte`
- `frontend/src/modules/browser/responsive/index.ts`

Tidak ada berkas lain yang dibuat atau diubah.

## Wiring

Yang diekspos untuk langkah Wiring (JANGAN disambungkan di fitur ini):

- `registerResponsive()` dari `frontend/src/modules/browser/responsive/index.ts` (idempoten). Wiring menambah di `frontend/src/modules/browser/index.ts` satu baris `import { registerResponsive } from './responsive';` dan panggilan `registerResponsive();`.
- `ResponsiveToolbar` (tipe `ToolbarExtraComponent`) dan `ViewportFrame` (tipe `ViewportWrapperComponent`) sebagai ekspor bernama.
- Re-export `presets` dan `model` untuk epic emulation (`browserConfig.viewport` dibaca dari `ViewportConfig`).
- Bila ada kebutuhan perubahan di luar ownedPaths (mis. penyesuaian `BrowserTab.svelte`), tulis di catatan hasil untuk diselesaikan Wiring.

## Selesai bila

- Ketiga berkas ditulis sesuai plan, tanpa komentar `STUB`, hanya path milik fitur ini yang berubah.
- Guard: `cd frontend && npm run build` sukses (path fitur ini ikut terbangun); `npm run check` tidak menambah galat baru pada ketiga berkas.
- Kontrak terpenuhi: props `{pane, paneId}` (+`children` untuk frame), `registerResponsive()` idempoten, tooltip bertulisan persis, `{@render children()}` hanya satu kali pada posisi DOM stabil, iframe `pointer-events:none` hanya selama seret, skala seret dari `getBoundingClientRect().width / offsetWidth`, penyimpanan lewat `createViewportSaver` (debounce saat seret, `flush` saat lepas), pembersihan observer/timer di `onDestroy`.
- Tanpa unit test; tanpa dependensi baru.
