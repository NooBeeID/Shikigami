# 00-foundation: tab-foundation

Tiket: `docs/tickets/internal-browser-ticket-02-browser-tab.md`
Overview: `docs/plans/internal-browser-ticket-02-browser-tab/overview.md` (kontrak di bagian 2).

Tujuan: menyediakan tipe/fungsi layout bersama dan stub berkas milik fitur, supaya `browser-history-nav` dan `browser-tab-lifecycle` bisa dikerjakan paralel dan masing-masing lulus `npm run build`. Hanya perubahan aditif; perilaku tab lain tidak boleh berubah. Tanpa unit test.

## Langkah

### 1. `frontend/src/modules/layout/model.ts`
Baca file dulu. Tambahkan:
- `export interface BrowserConfig { viewport?: { preset: string; width: number; height: number; rotated: boolean; zoom: number | string }; locked?: boolean; profile?: Record<string, unknown> }`.
- `browserConfig?: BrowserConfig` pada `Tab` dan `NewLeaf`.
- Di `makeLeaf`: `if (nl.browserConfig !== undefined) leaf.browserConfig = nl.browserConfig;`.
- `export type TabPatch = Partial<Pick<Tab, 'url' | 'title' | 'browserConfig'>>;`
- `export function updateTab(doc, paneId, tabId, patch: TabPatch): LayoutDoc`: cari leaf/tab (`findLeaf`); bila tidak ada, kembalikan `doc`. Hitung tab baru dengan hanya menerapkan kunci `url`/`title` (string) dan `browserConfig` (objek) yang ada di `patch` dan nilainya berbeda dari yang sekarang (banding `JSON.stringify` untuk `browserConfig`); bila tidak ada perubahan kembalikan `doc` yang sama; selain itu `mapLeaf(doc, paneId, l => ({...l, tabs: l.tabs.map(...)}))` seperti `renameTab`. Jangan mengubah `renameTab`/`sameContent`.

### 2. `frontend/src/lib/stores/layout.ts`
Tambah ke interface `LayoutStore`: `updateTab(paneId: string, tabId: string, patch: M.TabPatch): void;` (impor tipe `TabPatch` dari model bila perlu) dan implementasi `updateTab: (paneId, tabId, patch) => update((d) => M.updateTab(d, paneId, tabId, patch)),`. Jangan mengubah yang lain.

### 3. `frontend/src/modules/persist/hydrate.ts`
Di `hydrateTab`, setelah loop `STR_KEYS`, tambahkan blok hanya untuk `tab.kind === 'browser'`:
- `delete tab.sessionId;`
- bila `isObj(raw.browserConfig)` dan `JSON.parse(JSON.stringify(raw.browserConfig))` berhasil (try/catch), `tab.browserConfig = <salinan>`; selain itu tidak diset.
Kind lain tidak diubah.

### 4. Stub berkas fitur (di `frontend/src/modules/browser/`)
Tulis stub minimal yang BENAR secara tipe dan sesuai signature overview bagian 2; tiap berkas diawali komentar `// STUB foundation: akan ditimpa oleh <slug fitur>`.
- `history.ts` (milik browser-history-nav): semua tipe/fungsi bagian 2.2. Implementasi sederhana boleh (fungsi murni), `historyFor` memakai `writable` + `Map`, `dropHistory` menghapus dari Map.
- `messages.ts` (browser-history-nav): `NavMessage`, `subscribeNav` (mengembalikan fungsi no-op), `onBrowserMessage` (no-op unsubscribe).
- `NavBar.svelte` (browser-history-nav): menerima semua props bagian 2.4 via `$props()`, merender `<div class="navbar">{@render extra?.()}</div>` saja.
- `tabs.ts` (browser-tab-lifecycle): `normalizeUrl`, `dedupeKey`, `findBrowserTab`, `openBrowserTab` sesuai bagian 2.5; implementasi minimal yang benar boleh (stub boleh `return null`).
- `lifecycle.ts` (browser-tab-lifecycle): `ensureSession`, `releaseSession`, `sessionFor`, `shouldSuspend`, `openExternal` sesuai bagian 2.6; `ensureSession` boleh langsung memanggil `openBrowser(tab.url ?? '')`, `releaseSession` memanggil `closeBrowser`.
Jangan menyentuh `BrowserTab.svelte`, `index.ts`, `client.ts`.

### 5. Verifikasi
- `go build ./...`
- `cd frontend && npm run build` lulus. (Opsional informatif: `npm run check`.)
- Commit tidak diperlukan oleh plan ini; ikuti alur implement-feature.

## Syarat selesai
Semua simbol bagian 2.1 s.d. 2.6 overview ada dengan signature tepat; build lulus; `grep -rn "updateTab" frontend/src` menunjukkan model + store; tab non-browser tidak berubah perilaku.
