# Overview: internal-browser-ticket-05-browser-responsive

Tiket: `docs/tickets/internal-browser-ticket-05-browser-responsive.md`
Spec: `docs/superpowers/specs/2026-12-16-internal-browser-design.md`

Dokumen ini adalah desain BERSAMA. Plan per fitur hanya membaca overview ini dan tiket.

## 1. Ringkasan epic dan urutan eksekusi

Epic ini murni FRONTEND (tanpa perubahan Go/IPC). Menambah toolbar responsif (preset device, width/height, rotate, zoom Fit/50/75/100, tooltip keterbatasan) dan bingkai viewport berskala dengan gagang seret pada tab browser. Preset dan ukuran disimpan di `tab.browserConfig.viewport` (lewat `layout.updateTab` dari tiket 02) sehingga bertahan setelah restart.

Urutan eksekusi:

1. Foundation `responsive-foundation` (plan: `00-foundation.md`): mekanisme ekstensi di modul browser, stub berkas `responsive/`. Harus selesai dengan `npm run build` lulus.
2. Fitur paralel: `responsive-model` dan `responsive-ui`.
3. Wiring (satu agen): satu baris impor + panggilan `registerResponsive()` di `browser/index.ts`, verifikasi, build guard.

### Keadaan kode yang ada (diverifikasi) dan KEKURANGAN tiket 02

- Tiket 02 sudah merge. `BrowserTab.svelte` menerima props `{pane, paneId, visible, toolbarExtra?: Snippet, viewportWrapper?: Snippet<[Snippet]>}`; `toolbarExtra` diteruskan ke `NavBar` sebagai `extra`; `viewportWrapper(frame)` membungkus iframe di dalam `<div class="viewport">` (`flex:1; position:relative`); iframe `.frame` berukuran `100% x 100%`, dibuat di dalam `{#key reloadKey}`.
- KEKURANGAN: tidak ada mekanisme registrasi. Komponen pane di-mount oleh `layout/panes/hosts.ts` hanya dengan props `{component, pane, paneId, visible}`, sehingga snippet `toolbarExtra`/`viewportWrapper` tidak pernah terisi dari luar. Tanpa penambal, modul responsive tidak bisa tersambung. Keputusan epic ini: Foundation menambah berkas baru `frontend/src/modules/browser/extensions.ts` (registry kecil berisi KOMPONEN Svelte) dan mengedit `BrowserTab.svelte` secara minimal agar memakai registry itu sebagai fallback bila props snippet tidak diberikan. Ini penyimpangan sadar dari "jangan ubah BrowserTab" di tiket karena titik ekstensi memang belum lengkap; harus disebut eksplisit di catatan commit. Props snippet lama tetap didukung.
- `layout/model.ts` sudah memuat `BrowserConfig.viewport?: { preset: string; width: number; height: number; rotated: boolean; zoom: number | string }`, `Tab.browserConfig`, `TabPatch`, `updateTab`. `layout.updateTab(paneId, tabId, patch)` ada di store `lib/stores/layout.ts`; `browserConfig` di patch MENGGANTIKAN utuh objek lama (pemanggil merge: `{ ...tab.browserConfig, viewport }`). Hydrate `browserConfig` sudah ada. `ViewportConfig` kompatibel dengan tipe `viewport` itu; JANGAN mengubah `layout/model.ts`.
- Props `pane` reaktif (hosts.ts memanggil `update(pane, paneId, visible)`), jadi komponen responsive membaca `pane.browserConfig?.viewport` secara reaktif.
- Zoom aplikasi: non-Mac memakai `document.documentElement.style.zoom` (CSS zoom standar; `getBoundingClientRect`/`clientX` satu ruang koordinat). Drag pane: `body.pane-dragging .pane-host { pointer-events: none }` di `LayoutArea.svelte`; jangan menimpa `pointer-events` iframe/ancestor-nya kecuali sementara saat seret gagang sendiri (dikembalikan ke nilai sebelumnya).
- Gaya: variabel CSS `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent` dengan fallback (lihat `NavBar.svelte`/`BrowserTab.svelte`); ikon SVG inline kecil (tanpa pustaka ikon).

## 2. Kontrak bersama

Semua di `frontend/src/modules/browser/` kecuali dinyatakan lain. Svelte 5 (runes, `$props`, snippet), TypeScript ketat. Teks UI dan komentar Indonesia; identifier Inggris. Tanpa dependensi baru, tanpa unit test.

### 2.1 `extensions.ts` (dibuat Foundation; BUKAN milik fitur)

```ts
import type { Component, Snippet } from 'svelte';
import type { Readable } from 'svelte/store';
import type { Tab } from '../layout/model';

export interface BrowserExtensionProps { pane: Tab; paneId: string }
export type ToolbarExtraComponent = Component<BrowserExtensionProps>;
export type ViewportWrapperComponent = Component<BrowserExtensionProps & { children: Snippet }>;
export interface BrowserExtensions {
  toolbarExtra: ToolbarExtraComponent | null;
  viewportWrapper: ViewportWrapperComponent | null;
}
export const browserExtensions: Readable<BrowserExtensions>;
export function registerToolbarExtra(c: ToolbarExtraComponent): () => void;      // mengembalikan unregister
export function registerViewportWrapper(c: ViewportWrapperComponent): () => void;
```

`BrowserTab.svelte` (edit minimal oleh Foundation): bila prop `toolbarExtra` tidak ada dan `$browserExtensions.toolbarExtra` ada, `NavBar.extra` diisi snippet lokal yang merender `<C {pane} {paneId} />`; bila prop `viewportWrapper` tidak ada dan `viewportWrapper` terdaftar, frame dibungkus `<W {pane} {paneId}>{@render frame()}</W>` (iframe dilewatkan sebagai `children`). Tanpa registrasi: perilaku sama seperti sekarang (slot kosong).

### 2.2 Tipe dan data (`responsive/presets.ts`, milik responsive-model)

Persis seperti tiket:

```ts
export type ViewportPresetId = 'iphone-se' | 'iphone-15' | 'pixel' | 'ipad' | 'laptop' | 'responsive';
export type ViewportZoom = 'fit' | 50 | 75 | 100;
export interface ViewportConfig { preset: ViewportPresetId; width: number; height: number; rotated: boolean; zoom: ViewportZoom }
export interface DevicePreset { id: ViewportPresetId; label: string; width: number; height: number; dpr: number; userAgent?: string; touch: boolean }
export const PRESETS: DevicePreset[];            // 6 entri, urutan: iphone-se, iphone-15, pixel, ipad, laptop, responsive
export const DEFAULT_VIEWPORT: ViewportConfig;   // { preset:'responsive', width:390, height:844, rotated:false, zoom:'fit' }
```

Tipe `ViewportPresetId`, `ViewportZoom`, `ViewportConfig` didefinisikan dan diekspor dari `presets.ts` (model.ts mengimpornya `import type`). Nilai awal: iPhone SE 375x667 dpr 2 touch true; iPhone 15 393x852 dpr 3 touch true; Pixel 412x915 dpr 2.625 touch true; iPad 820x1180 dpr 2 touch true; Laptop 1280x800 dpr 1 touch false (tanpa UA); Responsive 390x844 dpr 1 touch false (ukuran nominal, dipakai `applyPreset` hanya sebagai default). Preset mobile/tablet memakai string UA yang sesuai. Label: "iPhone SE", "iPhone 15", "Pixel", "iPad", "Laptop", "Responsive".

### 2.3 Fungsi murni (`responsive/model.ts`, milik responsive-model)

Tanpa Svelte/DOM. Signature persis tiket:

```ts
export const MIN_SIZE = 200;
export const MAX_SIZE = 3840;
export function clampSize(n: number): number;
export function applyPreset(cfg: ViewportConfig, id: ViewportPresetId): ViewportConfig;
export function rotate(cfg: ViewportConfig): ViewportConfig;
export function setSize(cfg: ViewportConfig, w: number, h: number): ViewportConfig;
export function fitScale(vw: number, vh: number, cw: number, ch: number): number;
export function effectiveScale(cfg: ViewportConfig, cw: number, ch: number): number;
export function normalizeViewport(raw: unknown): ViewportConfig;
```

Tambahan kontrak penyimpanan (juga di `model.ts`, tanpa DOM; hanya `setTimeout`):

```ts
import type { BrowserConfig } from '../../layout/model';   // import type saja
export function mergeViewport(current: BrowserConfig | undefined, cfg: ViewportConfig): BrowserConfig;   // { ...current, viewport: cfg }, field lain (locked, profile) utuh
export interface ViewportSaver { save(cfg: ViewportConfig): void; flush(): void; cancel(): void }
export function createViewportSaver(
  write: (browserConfig: BrowserConfig) => void,       // pemanggil: (bc) => layout.updateTab(paneId, tabId, { browserConfig: bc })
  getCurrent: () => BrowserConfig | undefined,         // browserConfig terbaru (dibaca saat menulis, bukan saat save)
  delayMs?: number,                                    // default 200
): ViewportSaver;
```

`save` men-debounce (hanya nilai terakhir ditulis); `flush` menulis segera bila ada yang tertunda; `cancel` membuang. Penulisan memakai `mergeViewport(getCurrent(), cfg)`.

Perilaku penting: `applyPreset` pada preset tetap memakai ukuran portrait preset, lalu bila `cfg.rotated` true menukar w/h (rotated dipertahankan); pada `responsive` ukuran saat ini dipertahankan. Hasil selalu mempertahankan `zoom`. `setSize` meng-clamp keduanya, `preset: 'responsive'`, `rotated` dipertahankan. `normalizeViewport` memvalidasi preset id, zoom (`'fit'|50|75|100`, juga menerima string numerik), angka terbatas lalu di-clamp, `rotated` boolean; field hilang diisi dari `DEFAULT_VIEWPORT`; tipe tak terduga -> `DEFAULT_VIEWPORT` (objek baru, bukan referensi bersama).

### 2.4 Komponen (milik responsive-ui)

Keduanya menerima props sesuai registry (2.1):

- `ResponsiveToolbar.svelte`: props `{ pane: Tab; paneId: string }`. Membaca `normalizeViewport(pane.browserConfig?.viewport)`; setiap aksi menghitung cfg baru lewat fungsi model lalu menyimpan lewat `createViewportSaver` (aksi diskrit seperti pilih preset/rotate/zoom langsung `save` + `flush`).
- `ViewportFrame.svelte`: props `{ pane: Tab; paneId: string; children: Snippet }`. Merender `{@render children()}` TEPAT SATU kali pada posisi DOM stabil (tanpa `{#key}`/`{#if}` yang membungkusnya) agar iframe tidak dibuat ulang. Selama seret memegang state lokal `live` (ukuran sementara) dan menyimpannya dengan debounce; saat tidak seret mengikuti `pane.browserConfig.viewport`.
- Sinkronisasi toolbar/frame: tidak ada store bersama baru; sumber kebenaran adalah `pane.browserConfig.viewport` di layout (toolbar membaca dari situ; selama seret toolbar boleh tertinggal sampai debounce menulis).

`index.ts` (responsive-ui): 

```ts
export { default as ResponsiveToolbar } from './ResponsiveToolbar.svelte';
export { default as ViewportFrame } from './ViewportFrame.svelte';
export function registerResponsive(): void;   // registerToolbarExtra(ResponsiveToolbar) + registerViewportWrapper(ViewportFrame); idempoten
```

Juga me-re-export tipe/fungsi publik untuk epic emulation: `export * from './presets'`, `export * from './model'`.

### 2.5 Tata letak ViewportFrame

Kontainer (mengisi `.viewport`): `position:absolute; inset:0; overflow:auto` dan diamati `ResizeObserver` (`clientWidth/clientHeight`). Di dalamnya pembungkus luar `width = w*s; height = h*s; margin: 0 auto` (dipusatkan horizontal), lalu wrapper dalam `width:w px; height:h px; transform: scale(s); transform-origin: top left`, berisi `children` (iframe `.frame` mengisi 100%). Tiga gagang (`right`, `bottom`, `corner`) berada pada pembungkus luar (tepi bingkai). Skala nyata saat seret: `getBoundingClientRect().width / offsetWidth` dari wrapper dalam (memperhitungkan `scale()` dan zoom aplikasi); delta CSS = delta pointer / skala nyata. Tab tanpa `browserConfig.viewport` memakai `DEFAULT_VIEWPORT` (bingkai 390x844 diskalakan fit; wajar, bukan layar kosong).

### 2.6 Konvensi

- File fitur hanya mengimpor dari `./presets`, `./model`, `../extensions` (tipe), `../../layout/model` (tipe), `../../../lib/stores/layout` (`layout`) sesuai kebutuhan.
- Bersihkan semua listener/observer/timer di `onDestroy`/cleanup `$effect`; pointer capture dilepas saat `pointerup`/`pointercancel`/`lostpointercapture`.
- Tooltip teks persis: "Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi."

## 3. Daftar fitur

### responsive-model
- Scope: `presets.ts` (tipe, `PRESETS`, `DEFAULT_VIEWPORT`) dan `model.ts` (fungsi murni 2.3 + `mergeViewport`/`createViewportSaver`). Menjamin semua acceptance criteria fitur ini pada tiket. Tanpa Svelte/DOM.
- ownedPaths: `frontend/src/modules/browser/responsive/presets.ts`, `frontend/src/modules/browser/responsive/model.ts`.

### responsive-ui
- Scope: `ResponsiveToolbar.svelte`, `ViewportFrame.svelte` (ukuran persis, skala, ResizeObserver, gagang seret pointer capture, iframe `pointer-events:none` saat seret), `index.ts` (ekspor + `registerResponsive`). Mengimpor dari `presets.ts`/`model.ts` sesuai 2.2-2.3. Menjamin semua acceptance criteria fitur ini pada tiket.
- ownedPaths: `frontend/src/modules/browser/responsive/ResponsiveToolbar.svelte`, `frontend/src/modules/browser/responsive/ViewportFrame.svelte`, `frontend/src/modules/browser/responsive/index.ts`.

## 4. Foundation

Ada (`hasFoundation=true`): `responsive-foundation`. Plan: `00-foundation.md`. Mencakup:
- `frontend/src/modules/browser/extensions.ts` (kontrak 2.1) dan edit minimal `BrowserTab.svelte` agar memakai registry sebagai fallback.
- STUB berkas milik fitur dengan signature tepat (agar kedua fitur bisa saling impor dan build): `responsive/presets.ts`, `responsive/model.ts`, `responsive/ResponsiveToolbar.svelte`, `responsive/ViewportFrame.svelte`, `responsive/index.ts`. Fitur pemilik MENIMPA seluruh isi stub.

Syarat selesai: `cd frontend && npm run build` lulus; seluruh simbol bagian 2 tersedia.

## 5. Wiring checklist

Dikerjakan satu agen setelah kedua fitur selesai:

1. Tidak ada stub tersisa di `responsive/` (tidak ada komentar `STUB`); `index.ts` final mengekspor `ResponsiveToolbar`, `ViewportFrame`, `registerResponsive`.
2. `frontend/src/modules/browser/index.ts`: tambah `import { registerResponsive } from './responsive';` dan panggil `registerResponsive();` (satu-satunya perubahan di luar `responsive/` selain Foundation; sebut eksplisit di catatan commit). Jangan mengubah `registerPaneKind`/aksi palette.
3. Konsistensi: `ResponsiveToolbar`/`ViewportFrame` bertipe sesuai `ToolbarExtraComponent`/`ViewportWrapperComponent`; `BrowserTab.svelte` merender toolbar lewat `NavBar.extra` dan membungkus iframe lewat wrapper; iframe tidak dibuat ulang saat ukuran berubah.
4. Tidak ada edit pada `layout/model.ts`, `lib/stores/layout.ts`, `persist/*`, `NavBar.svelte`, `client.ts`, `main.ts`, `modules/terminal/`, `modules/settings/`, `internal/`, `cmd/`.
5. Jalankan build guard (bagian 6). Verifikasi manual tiket (preset, rotate, input manual, zoom, gagang seret pada zoom aplikasi 75/100/150%, persistensi setelah restart, tab lama tanpa `viewport` tetap normal, tooltip) dicatat sebagai `deferredManual` bila app tidak dapat dijalankan.

## 6. Build guard

Satu-satunya guard, tanpa unit test:
- `go build ./...` (root repo; tanpa perubahan Go, harus tetap lulus).
- `cd frontend && npm run build`; lalu `npm run check` (svelte-check) informatif: tidak boleh menambah galat baru pada file milik epic ini.

## 7. Aturan paralel

- Tiap agen hanya menyentuh ownedPaths fiturnya (bagian 3). Jangan menyentuh path fitur lain maupun file bersama/wiring (`browser/index.ts`, `browser/extensions.ts`, `BrowserTab.svelte`, `NavBar.svelte`, `layout/*`, `lib/stores/layout.ts`, `persist/*`, `client.ts`, `main.ts`).
- Pakai simbol bersama persis seperti bagian 2; jangan mengubah signature. Kebutuhan perubahan di luar ownedPaths ditulis di catatan hasil (diselesaikan Wiring), bukan diedit.
- Dilarang untuk semua: `internal/`, `cmd/`, `frontend/src/modules/settings/`, `frontend/src/modules/terminal/`, `frontend/src/modules/browser/emulation/`, `frontend/src/modules/browser/detect/`.
- Tanpa dependensi baru, tanpa unit test. Pastikan `cd frontend && npm run build` lulus setelah pekerjaan sendiri.
