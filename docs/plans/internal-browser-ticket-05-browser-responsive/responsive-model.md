# Plan: Model preset dan perhitungan zoom-to-fit

## Metadata

- Tiket: `internal-browser-ticket-05-browser-responsive` (`docs/tickets/internal-browser-ticket-05-browser-responsive.md`)
- Fitur: `responsive-model`
- Overview (kontrak bersama, bagian 2.2 dan 2.3): `docs/plans/internal-browser-ticket-05-browser-responsive/overview.md`
- ownedPaths:
  - `frontend/src/modules/browser/responsive/presets.ts`
  - `frontend/src/modules/browser/responsive/model.ts`
- Depends on foundation: ya. Foundation (`00-foundation.md`) sudah membuat STUB kedua berkas ini (komentar `// STUB: ditimpa oleh responsive-model`). Plan ini MENIMPA seluruh isi stub dan menghapus komentar `STUB`.

## Tujuan

Menyediakan tipe, data preset device, dan fungsi murni (tanpa Svelte/DOM) untuk viewport responsif: clamp ukuran, penerapan preset, rotate, set ukuran manual, skala zoom-to-fit, normalisasi data tak terpercaya dari layout, serta helper penyimpanan `browserConfig.viewport` yang di-debounce tanpa menghapus field `browserConfig` lain. Dipakai oleh `responsive-ui` (impor dari `./presets` dan `./model`) dan epic emulation.

## Path yang dimiliki

HANYA dua berkas ini yang boleh disentuh:

- `frontend/src/modules/browser/responsive/presets.ts`
- `frontend/src/modules/browser/responsive/model.ts`

Jangan menyentuh `ResponsiveToolbar.svelte`, `ViewportFrame.svelte`, `responsive/index.ts`, `browser/index.ts`, `browser/extensions.ts`, `BrowserTab.svelte`, `layout/*`, `lib/stores/layout.ts`, atau file apa pun di luar dua berkas di atas. Kebutuhan perubahan di luar ownedPaths dicatat di hasil akhir, bukan diedit.

## Kontrak

Disediakan (persis overview 2.2 dan 2.3, signature tidak boleh berubah):

`presets.ts`:
- `type ViewportPresetId = 'iphone-se' | 'iphone-15' | 'pixel' | 'ipad' | 'laptop' | 'responsive'`
- `type ViewportZoom = 'fit' | 50 | 75 | 100`
- `interface ViewportConfig { preset; width; height; rotated; zoom }`
- `interface DevicePreset { id; label; width; height; dpr; userAgent?; touch }`
- `const PRESETS: DevicePreset[]` (6 entri, urutan: iphone-se, iphone-15, pixel, ipad, laptop, responsive)
- `const DEFAULT_VIEWPORT: ViewportConfig` = `{ preset:'responsive', width:390, height:844, rotated:false, zoom:'fit' }`

`model.ts`:
- `MIN_SIZE = 200`, `MAX_SIZE = 3840`
- `clampSize(n)`, `applyPreset(cfg, id)`, `rotate(cfg)`, `setSize(cfg, w, h)`, `fitScale(vw, vh, cw, ch)`, `effectiveScale(cfg, cw, ch)`, `normalizeViewport(raw: unknown)`
- `mergeViewport(current: BrowserConfig | undefined, cfg: ViewportConfig): BrowserConfig`
- `interface ViewportSaver { save(cfg): void; flush(): void; cancel(): void }`
- `createViewportSaver(write, getCurrent, delayMs = 200): ViewportSaver`

Dipakai: hanya tipe `BrowserConfig` dari `../../layout/model` (`import type`). `ViewportConfig` kompatibel dengan `BrowserConfig.viewport` (`{ preset: string; width: number; height: number; rotated: boolean; zoom: number | string }`); JANGAN mengubah `layout/model.ts`. Tanpa dependensi baru, tanpa unit test, komentar Indonesia, identifier Inggris, TypeScript ketat.

## Langkah

### 1. Timpa `presets.ts`

1. Hapus komentar `STUB`. Tanpa impor sama sekali (tidak ada Svelte/DOM).
2. Ekspor empat tipe sesuai bagian Kontrak.
3. `PRESETS` (nilai portrait):
   - `iphone-se`: label "iPhone SE", 375x667, dpr 2, touch true, UA iPhone (mis. `Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1`).
   - `iphone-15`: "iPhone 15", 393x852, dpr 3, touch true, UA iPhone serupa (iOS 17).
   - `pixel`: "Pixel", 412x915, dpr 2.625, touch true, UA Android (mis. `Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36`).
   - `ipad`: "iPad", 820x1180, dpr 2, touch true, UA iPad (`Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1`).
   - `laptop`: "Laptop", 1280x800, dpr 1, touch false, TANPA `userAgent`.
   - `responsive`: "Responsive", 390x844, dpr 1, touch false, tanpa `userAgent` (ukuran nominal; hanya default).
4. `DEFAULT_VIEWPORT` sesuai bagian Kontrak. Anotasi tipe `ViewportConfig`.
5. Ekspor juga helper kecil `findPreset(id: ViewportPresetId): DevicePreset | undefined` (opsional, murni; aman ditambahkan karena `export * from './presets'` di index). Bila ditambahkan, gunakan di `model.ts`.

### 2. Timpa `model.ts`

Hapus komentar `STUB`. Impor: `import { PRESETS, DEFAULT_VIEWPORT } from './presets'`, `import type { ViewportConfig, ViewportPresetId, ViewportZoom } from './presets'`, `import type { BrowserConfig } from '../../layout/model'`. Tanpa DOM; satu-satunya API runtime non-murni adalah `setTimeout`/`clearTimeout`.

1. Konstanta `MIN_SIZE = 200`, `MAX_SIZE = 3840` (diekspor).
2. `clampSize(n: number): number`: bila `typeof n !== 'number'` atau `!Number.isFinite(n)` kembalikan `MIN_SIZE`; selain itu `Math.min(MAX_SIZE, Math.max(MIN_SIZE, Math.round(n)))`.
3. `applyPreset(cfg, id)`:
   - Cari preset di `PRESETS`; bila tidak ketemu kembalikan salinan `{ ...cfg }`.
   - Bila `id === 'responsive'`: `{ ...cfg, preset: 'responsive' }` (ukuran saat ini dipertahankan).
   - Selain itu: ukuran portrait preset; bila `cfg.rotated` true tukar (`width = preset.height`, `height = preset.width`). Hasil `{ ...cfg, preset: id, width, height }` (rotated dan zoom dipertahankan). Ukuran dilewatkan `clampSize`.
4. `rotate(cfg)`: `{ ...cfg, width: cfg.height, height: cfg.width, rotated: !cfg.rotated }` (preset tidak berubah). Dua kali rotate mengembalikan konfigurasi awal.
5. `setSize(cfg, w, h)`: `{ ...cfg, preset: 'responsive', width: clampSize(w), height: clampSize(h) }` (rotated dan zoom dipertahankan).
6. `fitScale(vw, vh, cw, ch)`: bila salah satu argumen tidak finite atau `vw <= 0 || vh <= 0 || cw <= 0 || ch <= 0` kembalikan `1`; selain itu `Math.max(0.1, Math.min(cw / vw, ch / vh, 1))`.
7. `effectiveScale(cfg, cw, ch)`: bila `cfg.zoom === 'fit'` kembalikan `fitScale(cfg.width, cfg.height, cw, ch)`; selain itu `cfg.zoom / 100` (0.5/0.75/1).
8. `normalizeViewport(raw: unknown): ViewportConfig`:
   - Bila `raw` bukan objek non-null (atau array), kembalikan `{ ...DEFAULT_VIEWPORT }` (objek baru).
   - Baca sebagai `Record<string, unknown>`. `preset`: valid bila string dan ada di id `PRESETS`, else `DEFAULT_VIEWPORT.preset`. `width`/`height`: bila `typeof === 'number'` dan finite -> `clampSize`, else default. `rotated`: bila boolean pakai itu, else `DEFAULT_VIEWPORT.rotated`. `zoom`: helper lokal `parseZoom(v): ViewportZoom | undefined` yang menerima `'fit'`, angka 50/75/100, serta string numerik `'50'|'75'|'100'` (via `Number`), else `DEFAULT_VIEWPORT.zoom`.
   - Hasil selalu objek baru dengan lima field.
9. `mergeViewport(current, cfg): BrowserConfig`: `return { ...current, viewport: { ...cfg } }` (field lain seperti `locked`, `profile` utuh; `current` undefined aman).
10. `ViewportSaver` dan `createViewportSaver(write, getCurrent, delayMs = 200)`:
    - State closure: `pending: ViewportConfig | null`, `timer: ReturnType<typeof setTimeout> | null`.
    - `commit()`: bila `pending` null, return; ambil `cfg = pending`, set `pending = null`, lalu `write(mergeViewport(getCurrent(), cfg))`. `getCurrent()` dibaca SAAT menulis, bukan saat `save`.
    - `save(cfg)`: `pending = cfg`; bersihkan timer lama; `timer = setTimeout(() => { timer = null; commit(); }, delayMs)` (hanya nilai terakhir ditulis).
    - `flush()`: bersihkan timer; `commit()` (menulis segera bila ada tertunda, no-op bila tidak).
    - `cancel()`: bersihkan timer; `pending = null`.
    - Kembalikan `{ save, flush, cancel }`.

### 3. Verifikasi

- `cd frontend && npm run build` lulus. Jalankan `npm run check` (informatif): tidak boleh ada galat baru pada dua berkas ini.
- Periksa manual: tidak ada impor `svelte`, tidak ada `document`/`window` di kedua berkas; tidak ada komentar `STUB` tersisa; semua simbol Kontrak ter-ekspor dengan signature persis.
- Cek mental acceptance criteria: rotate dua kali = awal; setSize -> `responsive` + clamp; fitScale dalam [0.1, 1] dan 1 untuk kontainer 0x0 (`fitScale(vw, vh, 0, 0) === 1`); `normalizeViewport(undefined)` dan input korup -> setara `DEFAULT_VIEWPORT` namun objek baru; `mergeViewport` mempertahankan field lain.

## Perubahan

- Diubah (timpa isi stub): `frontend/src/modules/browser/responsive/presets.ts`
- Diubah (timpa isi stub): `frontend/src/modules/browser/responsive/model.ts`
- Tidak ada berkas lain dibuat atau diubah.

## Wiring

Tidak ada penyambungan oleh fitur ini. Yang diekspos:

- `presets.ts` dan `model.ts` diekspor ulang oleh `responsive/index.ts` (`export * from './presets'`, `export * from './model'`; sudah ada dari foundation/dimiliki `responsive-ui`), sehingga nama ekspor tidak boleh bentrok (jangan mengekspor simbol di luar daftar Kontrak selain `findPreset` bila ditambahkan).
- `responsive-ui` memakai `normalizeViewport`, `applyPreset`, `rotate`, `setSize`, `effectiveScale`, `createViewportSaver`; epic emulation membaca `PRESETS`/`ViewportConfig`.
- Langkah Wiring (agen terpisah) hanya memverifikasi tidak ada stub tersisa dan build lulus; tidak ada tindakan tambahan untuk berkas ini.

## Selesai bila

- Kedua berkas berisi implementasi penuh (bukan stub), komentar `STUB` hilang, semua simbol dan signature sesuai overview 2.2-2.3.
- `presets.ts` memuat enam preset dengan id, label, width, height, dpr, touch, UA yang benar; `DEFAULT_VIEWPORT` = 390x844 responsive fit.
- Kedua berkas tidak mengimpor Svelte dan tidak menyentuh DOM (hanya `import type` dari `../../layout/model` untuk `BrowserConfig`).
- Guard: `cd frontend && npm run build` sukses (dan `npm run check` tidak menambah galat pada dua berkas ini). Tanpa unit test.
- Tidak ada file di luar ownedPaths yang berubah.
