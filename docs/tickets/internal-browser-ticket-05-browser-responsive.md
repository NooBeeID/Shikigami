---
id: internal-browser-ticket-05-browser-responsive
title: Browser responsive: preset device dan ukuran viewport
spec: docs/superpowers/specs/2026-12-16-internal-browser-design.md
status: implemented
wave: 4
depends_on: [internal-browser-ticket-02-browser-tab]
---
# Browser responsive: preset device dan ukuran viewport

## Tujuan

Pengembang yang melihat hasil kerja agent di tab browser internal perlu memeriksa tampilan pada ukuran layar mobile, tablet, dan laptop tanpa berpindah ke browser luar. Epic ini menambahkan toolbar responsif di tab browser: preset device, ukuran custom, rotate, zoom, dan gagang seret. Iframe diberi ukuran persis sehingga media query berbasis lebar bekerja benar, lalu diskalakan agar muat di kontainer. Preset dan ukuran terakhir disimpan di konfigurasi tab sehingga bertahan setelah restart.

## Hasil yang bisa dijalankan

Di atas tiket 02 (tab browser dengan address bar dan navigasi), setelah tiket ini selesai pengguna dapat:

1. Membuka tab browser (lewat `openBrowserTab(url)`), lalu melihat toolbar tambahan di bawah/di samping address bar: dropdown preset, input width, input height, tombol rotate, dan pilihan zoom Fit/50/75/100.
2. Memilih preset "iPhone SE": halaman tampil dalam bingkai 375x667, diskalakan agar muat di pane (zoom Fit), dengan media query lebar (mis. `@media (max-width: 600px)`) aktif sesuai ukuran 375.
3. Menekan rotate: lebar dan tinggi bertukar (667x375) dan flag `rotated` berubah.
4. Mengetik width/height manual: preset otomatis berpindah ke "Responsive".
5. Menyeret gagang di sisi kanan, bawah, dan sudut kanan-bawah bingkai untuk mengubah ukuran secara langsung.
6. Memilih "Laptop" atau "Responsive" tanpa ukuran khusus: perilaku tetap bisa dipakai normal.
7. Menutup lalu membuka ulang aplikasi: preset dan ukuran terakhir pulih untuk tab itu.
8. Mengubah zoom aplikasi (Ctrl +/-): bingkai tetap berukuran dan berskala benar, gagang seret tidak meleset dari kursor.
9. Mengarahkan kursor ke ikon info di toolbar dan melihat tooltip keterbatasan.

Build (`go build ./...` dan build frontend) harus lulus dan aplikasi harus berjalan. Bila modul responsive dilepas, BrowserTab tetap berfungsi (slot kosong).

## Batasan

In scope:
- Semua file di `frontend/src/modules/browser/responsive/`.
- Penyimpanan `browserConfig.viewport` lewat API tab dari tiket 02.
- Tooltip keterbatasan emulasi.
- Dua hook ekstensi yang sudah disediakan tiket 02: slot `toolbar-extra` dan `viewport-wrapper`.

Out of scope:
- Spoof User-Agent, emulasi touch, override `devicePixelRatio`, panel console (tiket browser-emulation). Epic ini hanya menyimpan nilai `dpr`/`ua` di preset sebagai data yang akan dipakai tiket 06.
- Perubahan Go, proxy, atau IPC. Tiket ini murni frontend.
- Emulasi media query hardware (`pointer`, `hover`, `resolution`), `<meta name="viewport">`, safe area, keyboard virtual.
- Mengubah `BrowserTab.svelte`, `layout/model.ts`, atau file di luar `responsive/`. Bila titik ekstensi belum ada, itu kekurangan tiket 02 dan dilaporkan, bukan ditambal di sini.

## Kontrak

### Dipakai (disediakan tiket 02)

- Slot `toolbar-extra` dan `viewport-wrapper` di `BrowserTab.svelte`. Modul responsive mendaftar lewat mekanisme yang disediakan tiket 02 (titik ekstensi/registrasi di `frontend/src/modules/browser/`); implementer membaca kode tiket 02 untuk bentuk persisnya dan memakai apa adanya. Slot `viewport-wrapper` membungkus iframe: komponen responsive menerima iframe sebagai children/slot dan bertanggung jawab atas ukuran dan skalanya.
- `tab.browserConfig` (objek opsional) dan fungsi pembaruan konfigurasi tab dari tiket 02 untuk menyimpan perubahan (tersimpan di layout).

### Disediakan

`browserConfig.viewport` (dibaca juga oleh epic emulation):

```ts
export type ViewportPresetId =
  | 'iphone-se' | 'iphone-15' | 'pixel' | 'ipad' | 'laptop' | 'responsive';

export type ViewportZoom = 'fit' | 50 | 75 | 100;

export interface ViewportConfig {
  preset: ViewportPresetId;
  width: number;     // piksel CSS, sudah memperhitungkan rotate
  height: number;
  rotated: boolean;
  zoom: ViewportZoom;
}
```

Di `presets.ts`:

```ts
export interface DevicePreset {
  id: ViewportPresetId;
  label: string;
  width: number;   // orientasi portrait
  height: number;
  dpr: number;
  userAgent?: string;  // dipakai tiket emulation
  touch: boolean;
}
export const PRESETS: DevicePreset[];
export const DEFAULT_VIEWPORT: ViewportConfig;
```

Nilai awal preset (portrait): iPhone SE 375x667 dpr 2; iPhone 15 393x852 dpr 3; Pixel 412x915 dpr 2.625; iPad 820x1180 dpr 2; Laptop 1280x800 dpr 1 (touch false); Responsive tanpa ukuran tetap (memakai nilai terakhir). Preset mobile/tablet memakai string UA yang sesuai.

Di `model.ts` (fungsi murni, tanpa Svelte/DOM):

```ts
export const MIN_SIZE = 200;
export const MAX_SIZE = 3840;
export function clampSize(n: number): number;
export function applyPreset(cfg: ViewportConfig, id: ViewportPresetId): ViewportConfig;
export function rotate(cfg: ViewportConfig): ViewportConfig;      // tukar w/h, toggle rotated
export function setSize(cfg: ViewportConfig, w: number, h: number): ViewportConfig; // preset -> 'responsive'
export function fitScale(vw: number, vh: number, cw: number, ch: number): number; // min(cw/vw, ch/vh, 1), minimum 0.1
export function effectiveScale(cfg: ViewportConfig, cw: number, ch: number): number;
export function normalizeViewport(raw: unknown): ViewportConfig; // hydrate aman dari layout lama/korup
```

`index.ts` mengekspor `ResponsiveToolbar`, `ViewportFrame`, dan fungsi registrasi (`registerResponsive()` atau bentuk yang cocok dengan titik ekstensi tiket 02).

## Fitur

### responsive-model: Model preset dan perhitungan zoom-to-fit

Deskripsi:
- `presets.ts`: daftar `PRESETS` dan `DEFAULT_VIEWPORT` (preset `responsive`, mis. 390x844, rotated false, zoom `fit`).
- `model.ts`: fungsi murni sesuai bagian Kontrak. `clampSize` membulatkan, membatasi ke `[MIN_SIZE, MAX_SIZE]`, dan menolak NaN (kembali ke MIN_SIZE). `rotate` menukar width/height dan membalik `rotated`. `applyPreset` pada preset tetap memakai ukuran preset (dan mempertahankan `rotated` dengan menukar ukuran bila perlu); pada `responsive` mempertahankan ukuran saat ini. `setSize` selalu menjadikan preset `responsive`. `fitScale` mengembalikan `min(cw/vw, ch/vh, 1)` (tidak pernah memperbesar), dengan batas bawah 0.1 dan penanganan kontainer berukuran 0 (kembalikan 1). `effectiveScale` mengembalikan angka tetap untuk zoom 50/75/100 (0.5/0.75/1) atau `fitScale` untuk `fit`.
- `normalizeViewport(raw)` menerima nilai tak terpercaya (undefined, layout lama tanpa `viewport`, field hilang, tipe salah) dan menghasilkan `ViewportConfig` valid.
- Penyimpanan: helper `saveViewport(tab/updater, cfg)` yang menulis `browserConfig.viewport` lewat API tab tiket 02 tanpa menghapus field `browserConfig` lain (`locked`, `profile`). Penulisan di-debounce saat seret agar tidak membanjiri persistensi layout.

Acceptance criteria:
- [ ] `presets.ts` memuat enam preset dengan id, label, width, height, dpr, touch yang benar.
- [ ] `rotate` dua kali mengembalikan konfigurasi awal.
- [ ] `setSize` memindahkan preset ke `responsive` dan meng-clamp nilai.
- [ ] `fitScale` tidak pernah > 1, tidak < 0.1, dan aman untuk kontainer 0x0.
- [ ] `normalizeViewport(undefined)` dan input korup menghasilkan `DEFAULT_VIEWPORT`.
- [ ] Penyimpanan mempertahankan field `browserConfig` lain.
- [ ] `model.ts` dan `presets.ts` tidak mengimpor Svelte atau menyentuh DOM.

ownedPaths:
- `frontend/src/modules/browser/responsive/presets.ts`
- `frontend/src/modules/browser/responsive/model.ts`

Fitur ini bisa dikerjakan paralel dengan `responsive-ui` selama tipe/signature pada bagian Kontrak dipatuhi; `responsive-ui` mengimpor dari file ini.

### responsive-ui: Toolbar dan viewport berskala

Deskripsi:
- `ResponsiveToolbar.svelte`: dropdown preset, input angka width dan height (commit saat blur/Enter, clamp lewat model), tombol rotate, kelompok tombol zoom Fit/50/75/100 (yang aktif disorot), dan ikon info dengan tooltip: "Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi." Semua perubahan memanggil fungsi model lalu menyimpan ke `browserConfig.viewport`. Memakai gaya/komponen UI yang sudah ada di aplikasi (ikuti toolbar tab lain).
- `ViewportFrame.svelte`: kontainer yang mengisi area konten tab. Di dalamnya, satu wrapper berukuran persis `width x height` (piksel CSS) berisi iframe, dengan `transform: scale(s)` dan `transform-origin: top left`; elemen pembungkus luar diberi ukuran `width*s x height*s` agar scroll/tata letak tepat, dan dipusatkan secara horizontal. Skala `s` dihitung dengan `effectiveScale` dari ukuran kontainer yang diamati lewat `ResizeObserver` (pakai `clientWidth/clientHeight`, bukan `window.innerWidth`). Iframe tetap satu elemen yang sama (jangan dibuat ulang saat ukuran berubah) supaya navigasi dan state halaman tidak hilang. Pada tab tanpa konfigurasi viewport (mode `responsive` penuh dan zoom `fit`) hasil harus wajar, bukan layar kosong.
- Gagang seret: tiga gagang (kanan, bawah, sudut kanan-bawah) di tepi bingkai. Memakai pointer events dengan `setPointerCapture`; selama seret, iframe diberi `pointer-events: none` agar event tidak tertelan iframe, dan dikembalikan saat selesai. Delta pointer dalam piksel layar dibagi skala efektif nyata untuk menjadi delta piksel CSS. Skala nyata diukur dari rasio `getBoundingClientRect().width / offsetWidth` elemen bingkai sehingga ikut memperhitungkan `scale()` dan zoom aplikasi (aplikasi memakai `document.documentElement.style.zoom` pada non-Mac, lihat `frontend/src/modules/zoom/index.ts`). Hasil seret di-clamp dan menjadikan preset `responsive`; simpan ke konfigurasi saat pointer dilepas (dan debounce selama seret).
- `index.ts`: ekspor komponen dan fungsi registrasi ke slot `toolbar-extra` dan `viewport-wrapper`.
- Pengujian manual yang diwajibkan: pada zoom aplikasi 100%, 150%, dan 75% bingkai tetap berukuran sesuai input, tidak terpotong, dan gagang seret mengikuti kursor tanpa selisih.
- Tidak mengganggu fokus keyboard, drag&drop pane, atau zoom aplikasi: listener dibatasi pada gagang, dan semuanya dibersihkan saat komponen dihancurkan.

Acceptance criteria:
- [ ] Dropdown memuat enam preset; memilih salah satu mengubah ukuran bingkai seketika.
- [ ] Input width/height meng-clamp nilai dan memindahkan preset ke Responsive.
- [ ] Rotate menukar ukuran dan state tersimpan.
- [ ] Zoom Fit memuat bingkai penuh di kontainer tanpa scroll dan menyesuaikan saat pane diubah ukurannya; 50/75/100 memberi skala tetap.
- [ ] Iframe berukuran persis `width x height` (diverifikasi dengan `window.innerWidth` di halaman uji sama dengan width), sehingga media query berbasis lebar bekerja.
- [ ] Gagang seret mengubah ukuran secara langsung dan benar pada skala zoom apa pun dan zoom aplikasi 75/100/150%; seret melewati iframe tidak macet.
- [ ] Tooltip keterbatasan muncul.
- [ ] Preset dan ukuran terakhir tersimpan di `browserConfig.viewport` dan pulih setelah restart.
- [ ] Mengubah ukuran tidak memuat ulang iframe.
- [ ] Tidak ada listener atau observer yang bocor saat tab ditutup.

ownedPaths:
- `frontend/src/modules/browser/responsive/ResponsiveToolbar.svelte`
- `frontend/src/modules/browser/responsive/ViewportFrame.svelte`
- `frontend/src/modules/browser/responsive/index.ts`

Fitur ini bisa dikerjakan paralel dengan `responsive-model` bila kontrak tipe dipatuhi; integrasi akhir (impor nyata) menunggu `responsive-model` selesai.

## Path yang dimiliki

- `frontend/src/modules/browser/responsive/` (hanya ini yang boleh disentuh, termasuk `presets.ts`, `model.ts`, `ResponsiveToolbar.svelte`, `ViewportFrame.svelte`, `index.ts`)

## Wiring

Langkah penutup tiket ini, dikerjakan setelah kedua fitur selesai:

1. Pastikan `responsive/index.ts` mendaftarkan `ResponsiveToolbar` ke slot `toolbar-extra` dan `ViewportFrame` ke slot `viewport-wrapper` lewat titik ekstensi yang disediakan tiket 02 (sudah ada di `BrowserTab.svelte` dan terdokumentasi di modul `browser`). Jika tiket 02 mengharuskan registrasi lewat impor di `frontend/src/modules/browser/index.ts`, itu satu-satunya penambahan minimal di luar `responsive/` yang diizinkan (satu baris impor/panggilan registrasi) dan harus disebut eksplisit dalam catatan commit. Jangan mengubah file bersama lain (`layout/model.ts`, `TerminalTab.svelte`, `settings/pages.ts`).
2. Verifikasi manual: jalankan aplikasi, buka tab browser ke dev server lokal, pilih preset, rotate, ubah zoom, seret gagang, ubah zoom aplikasi, tutup dan buka ulang aplikasi dan pastikan viewport pulih.
3. Pastikan tab yang dibuat sebelum tiket ini (tanpa `browserConfig.viewport`) tetap terbuka normal dengan viewport default.
4. Tiket ini tidak bergantung pada tiket lain selain tiket 02 (yang sudah selesai pada wave sebelumnya).

## Guard

- `go build ./...` lulus (tidak ada perubahan Go, hanya memastikan tidak rusak).
- Build frontend lulus (`npm run build` di `frontend/`, termasuk `svelte-check` bila dipakai proyek).
- Tanpa unit test; fungsi murni di `model.ts` didesain agar mudah diuji nanti.
