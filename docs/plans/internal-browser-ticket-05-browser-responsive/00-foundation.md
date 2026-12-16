# Foundation: responsive-foundation

Overview: `docs/plans/internal-browser-ticket-05-browser-responsive/overview.md` (baca bagian 1, 2, 4). Dikerjakan SEBELUM fitur paralel. Tanpa unit test; guard: `cd frontend && npm run build`.

Tujuan: menyediakan titik ekstensi yang ternyata belum ada (registry komponen) dan stub berkas milik fitur agar `responsive-model` dan `responsive-ui` bisa dibangun paralel.

## Langkah

### 1. `frontend/src/modules/browser/extensions.ts` (baru)

Implementasikan kontrak overview 2.1 dengan `writable` dari `svelte/store`:

- State `{ toolbarExtra: null, viewportWrapper: null }`.
- `browserExtensions` = `{ subscribe }` (readonly).
- `registerToolbarExtra(c)` / `registerViewportWrapper(c)`: set komponen, kembalikan fungsi unregister yang hanya mengosongkan bila nilai saat ini masih `c`.
- Tipe persis seperti overview (`BrowserExtensionProps`, `ToolbarExtraComponent`, `ViewportWrapperComponent`, `BrowserExtensions`).

### 2. Edit minimal `frontend/src/modules/browser/BrowserTab.svelte`

Hanya tambahan, jangan mengubah logika yang ada:

- Impor `browserExtensions` dari `./extensions`.
- Tambahkan snippet lokal:
  ```svelte
  {#snippet registeredToolbar()}
    {#if $browserExtensions.toolbarExtra}{@const C = $browserExtensions.toolbarExtra}<C {pane} {paneId} />{/if}
  {/snippet}
  ```
- `NavBar` `extra={toolbarExtra ?? ($browserExtensions.toolbarExtra ? registeredToolbar : undefined)}`.
- Di `.viewport`: urutan prioritas `viewportWrapper` (prop) -> `$browserExtensions.viewportWrapper` (render `<W {pane} {paneId}>{@render frame()}</W>` dengan `{@const W = ...}`) -> `{@render frame()}` langsung.
- Jangan mengubah CSS `.viewport`/`.frame`, `{#key reloadKey}`, atau props. Jangan menambah `pointer-events` pada iframe.

### 3. Stub berkas milik fitur di `frontend/src/modules/browser/responsive/`

Setiap stub diberi komentar `// STUB: ditimpa oleh <slug>` dan signature persis overview 2.2-2.4:

- `presets.ts`: tipe `ViewportPresetId`, `ViewportZoom`, `ViewportConfig`, `DevicePreset`; `PRESETS` berisi enam entri nilai awal sesuai overview 2.2 (boleh sudah lengkap); `DEFAULT_VIEWPORT`.
- `model.ts`: `MIN_SIZE`, `MAX_SIZE`, `clampSize`, `applyPreset`, `rotate`, `setSize`, `fitScale`, `effectiveScale`, `normalizeViewport`, `mergeViewport`, `ViewportSaver`, `createViewportSaver`. Badan sederhana yang mengompilasi (mis. kembalikan `cfg`/`DEFAULT_VIEWPORT`/`1`). Impor `BrowserConfig` dengan `import type` dari `../../layout/model`.
- `ResponsiveToolbar.svelte`: `$props()` `{ pane: Tab; paneId: string }`, markup kosong (`<span></span>`).
- `ViewportFrame.svelte`: `$props()` `{ pane: Tab; paneId: string; children: Snippet }`, merender `{@render children()}`.
- `index.ts`: ekspor `ResponsiveToolbar`, `ViewportFrame`, `export * from './presets'`, `export * from './model'`, dan `registerResponsive()` yang memanggil `registerToolbarExtra`/`registerViewportWrapper` dari `../extensions` (idempoten: simpan flag modul). Jangan dipanggil dari mana pun (panggilan ada di Wiring).

### 4. Verifikasi

- `cd frontend && npm run build` lulus. `npm run check` tidak menambah galat baru pada file di atas.
- Tanpa registrasi, `BrowserTab` berperilaku persis seperti sebelumnya (stub tidak dipanggil).
- Jangan menyentuh `browser/index.ts` (Wiring), `layout/*`, `NavBar.svelte`, `client.ts`, `internal/`, `cmd/`.
- Commit dengan catatan eksplisit: "menambah registry ekstensi browser (`extensions.ts`) dan edit minimal BrowserTab karena titik ekstensi tiket 02 belum terhubung ke host pane".
