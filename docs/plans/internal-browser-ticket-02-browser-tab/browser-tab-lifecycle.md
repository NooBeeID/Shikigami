# Plan: Dedupe, persistensi layout, penangguhan iframe, buka di browser sistem

## Metadata

- Tiket: `internal-browser-ticket-02-browser-tab` (`docs/tickets/internal-browser-ticket-02-browser-tab.md`)
- Fitur (slug): `browser-tab-lifecycle`
- Overview (kontrak bersama, bagian 2): `docs/plans/internal-browser-ticket-02-browser-tab/overview.md`
- ownedPaths:
  - `frontend/src/modules/browser/tabs.ts`
  - `frontend/src/modules/browser/lifecycle.ts`
  - `frontend/src/modules/browser/BrowserTab.svelte`
- Depends on foundation: ya (`00-foundation.md`). Foundation sudah menyediakan `BrowserConfig`, `Tab.browserConfig`, `updateTab` (model + `layout.updateTab`), hydrate `browserConfig`, dan STUB `history.ts`, `messages.ts`, `NavBar.svelte`, `tabs.ts`, `lifecycle.ts`. `tabs.ts` dan `lifecycle.ts` di repo saat ini berisi stub: TIMPA seluruh isinya.
- Lingkup: frontend saja, tanpa unit test, tanpa dependensi baru. Teks UI dan komentar Indonesia; identifier Inggris.

## Tujuan

1. `tabs.ts`: `normalizeUrl` (mengembalikan `string | null`), `dedupeKey`, `findBrowserTab` (lintas pane), `openBrowserTab` dengan dedupe dan toast galat.
2. `lifecycle.ts`: sesi proxy runtime per tab (`ensureSession`, `releaseSession` idempoten, `sessionFor`), `shouldSuspend`, `openExternal`.
3. `BrowserTab.svelte` (pemilik tunggal): merakit `NavBar`, `historyFor`, `subscribeNav`, `ensureSession`/`releaseSession`, persistensi `url`/`title` lewat `layout.updateTab` (debounce ringan), kunci tab (merge ke `browserConfig`), penangguhan iframe (~150 ms, kecuali terkunci; dimuat ulang saat terlihat), timeout muat 30 s, keadaan kosong/galat, pelepasan sesi + `dropHistory` saat destroy. Slot `toolbarExtra` dan `viewportWrapper` tetap utuh.

Acceptance criteria tiket yang menjadi tanggung jawab fitur ini: bagian "browser-tab-lifecycle" pada tiket (normalisasi, dedupe, toast galat, restart tanpa `sessionId` lama, penangguhan, kunci, `browser.close` tepat sekali, buka di browser sistem, zoom/fokus/drag tidak berubah, keadaan kosong).

## Path yang dimiliki

HANYA tiga berkas ini yang boleh disentuh:
- `frontend/src/modules/browser/tabs.ts`
- `frontend/src/modules/browser/lifecycle.ts`
- `frontend/src/modules/browser/BrowserTab.svelte`

DILARANG menyentuh: `history.ts`, `messages.ts`, `NavBar.svelte` (fitur `browser-history-nav`), `index.ts` (wiring), `client.ts`, `layout/model.ts`, `lib/stores/layout.ts`, `persist/*`, `main.ts`, `modules/terminal/` (termasuk `links.ts`: perilakunya disalin, bukan diimpor), `modules/settings/`, `internal/`, `cmd/`, `browser/responsive|emulation|detect/`. Jangan memodifikasi `overview.md`. Bila butuh perubahan di berkas lain, catat di hasil akhir (diselesaikan langkah Wiring), jangan edit.

## Kontrak

Rujukan: overview bagian 2. Berikut yang dipakai/disediakan secara konkret.

### Disediakan (signature persis seperti overview 2.5, 2.6, 2.7)

`tabs.ts`:
```ts
export function normalizeUrl(input: string): string | null
export function dedupeKey(url: string): string | null
export function findBrowserTab(url: string): { paneId: string; tabId: string } | null
export function openBrowserTab(url: string, opts?: { workspaceId?: string; projectId?: string }): string | null
```
`lifecycle.ts`:
```ts
export function ensureSession(tab: Tab): Promise<{ sessionId: string; proxyUrl: string }>
export function releaseSession(tabId: string): Promise<void>
export function sessionFor(tabId: string): Readable<{ sessionId: string; proxyUrl: string } | null>
export function shouldSuspend(visible: boolean, locked: boolean): boolean
export function openExternal(url: string): void
```
`BrowserTab.svelte`: props tetap `{ pane: Tab; paneId: string; visible: boolean; toolbarExtra?: Snippet; viewportWrapper?: Snippet<[Snippet]> }`.

### Dipakai

- Dari Foundation: `Tab`, `Leaf`, `BrowserConfig`, `findTab` dari `../layout/model`; `layout` dari `../../lib/stores/layout` (`layout.updateTab(paneId, tabId, patch)`, `layout.openPane(leaf): string`, `layout.activateTab(paneId, tabId)`, `layout.setFocus(paneId)`; `layout` adalah `Readable<LayoutDoc>` sehingga `get(layout)` dari `svelte/store` memberi doc).
- Dari `./client` (JANGAN diubah, dan JANGAN impor `normalizeUrl` lamanya): `openBrowser(url): Promise<{sessionId, proxyUrl}>`, `closeBrowser(sessionId): Promise<void>`, `hostOf(url): string`.
- Toast: `showToast(text, 'error')` dari `../openfolder/toast-store`.
- Dari `browser-history-nav` (saat ini stub, akan ditimpa; pakai persis signature overview 2.2 s.d. 2.4):
  - `./history`: `historyFor(tabId)` (store + `push/replace/back/forward/reset`), `dropHistory(tabId)`, `canBack(h)`, `canForward(h)`, `current(h)`.
  - `./messages`: `subscribeNav({ getSessionId, getProxyOrigin, getSource?, onNav })` -> unsubscribe.
  - `./NavBar.svelte`: props `{ tabId, url, loading, error, canBack, canForward, locked, onBack, onForward, onReload, onStop, onNavigate, onOpenExternal, onToggleLock, onRetry, extra? }`. NavBar mengimpor `normalizeUrl` dari `./tabs`; karena itu `tabs.ts` TIDAK BOLEH mengimpor `NavBar`, `lifecycle`, `history`, atau `messages`.
- Aturan impor: `lifecycle.ts` boleh mengimpor `./tabs` dan `./client`; `tabs.ts` hanya mengimpor `./client`, layout, toast.

## Langkah

### Langkah 1: `tabs.ts` (timpa seluruh isi stub)

Impor: `get` dari `svelte/store`; `layout` dari `../../lib/stores/layout`; `findTab` dari `../layout/model`; `showToast` dari `../openfolder/toast-store`; `hostOf` dari `./client`.

1. `normalizeUrl(input: string): string | null`
   - `s = input.trim()`; kosong atau mengandung spasi/kontrol (`/\s/`) -> `null`.
   - Bila `/^[a-z][a-z0-9+.-]*:\/\//i` cocok: `new URL(s)` dalam try/catch; hanya protokol `http:`/`https:` lolos (selain itu `null`, mis. `file:///x`, `ftp://`); hostname kosong -> `null`; kembalikan `u.href`.
   - Selain itu bila `/^[a-z][a-z0-9+.-]*:/i` cocok (tampak seperti scheme) dan sisa setelah `:` BUKAN port angka (`!/^\d+(\/|\?|#|$)/.test(rest)`) -> `null` (menolak `javascript:`, `data:`, `mailto:`, dst). `localhost:5173` dan `example.com:8080` lolos karena sisa berupa angka.
   - Tentukan scheme default: ambil bagian host (`s` sampai `/`, `?`, atau `#` pertama; buang `userinfo@` bila ada). Pecah hostname dan port (hostname IPv6 `[::1]` dibungkus kurung; port = `:\d+` di akhir setelah `]` atau setelah hostname biasa). `http://` bila hostname (huruf kecil) ada di `{'localhost','127.0.0.1','[::1]'}` ATAU ada port angka; selain itu `https://`.
   - `new URL(scheme + s)` dalam try/catch; gagal atau hostname kosong -> `null`; kembalikan `u.href`.
   - Hasil: `localhost:5173` -> `http://localhost:5173/`; `example.com` -> `https://example.com/`; `javascript:alert(1)`, `file:///x`, `''` -> `null`.
2. `dedupeKey(url: string): string | null`: `n = normalizeUrl(url)`; `null` -> `null`; `u = new URL(n)`; kunci = `u.origin + (u.pathname === '/' ? '' : u.pathname) + u.search` (tanpa fragment; `/` penutup dibuang hanya bila path kosong; path non-kosong dibiarkan apa adanya sehingga `/a` dan `/a/` berbeda).
3. `findBrowserTab(url)`: `k = dedupeKey(url)`; `null` -> `null`. `hit = findTab(get(layout), (t) => t.kind === 'browser' && !!t.url && dedupeKey(t.url) === k)`; kembalikan `hit ? { paneId: hit.pane.id, tabId: hit.tab.id } : null`. Pembanding memakai `tab.url` terkini (bukan URL awal).
4. `openBrowserTab(url, opts?)`:
   - `n = normalizeUrl(url)`; `null` -> `showToast('URL tidak valid: ' + url, 'error')`, `return null` (tidak ada tab dibuat).
   - `hit = findBrowserTab(n)`; ada -> `layout.activateTab(hit.paneId, hit.tabId)`; `layout.setFocus(hit.paneId)`; `return hit.paneId`.
   - Tidak ada -> `return layout.openPane({ kind: 'browser', url: n, title: hostOf(n) || 'Browser', workspaceId: opts?.workspaceId, projectId: opts?.projectId })`. Baca `NewLeaf` di `layout/model.ts` untuk memastikan nama field `workspaceId`/`projectId`; bila tipe tidak menerimanya, kirim hanya field yang ada (jangan ubah `model.ts`). Jangan mengirim `undefined` yang mengubah perilaku `makeLeaf`; sertakan field hanya bila terisi.

### Langkah 2: `lifecycle.ts` (timpa seluruh isi stub)

Impor: `writable`, `type Readable` dari `svelte/store`; `type Tab` dari `../layout/model`; `openBrowser`, `closeBrowser` dari `./client`; `normalizeUrl`, `dedupeKey` dari `./tabs`.

Keadaan modul (kunci `tab.id`; TIDAK pernah ditulis ke layout):
```ts
interface RuntimeSession { sessionId: string; proxyUrl: string }
interface Entry extends RuntimeSession { url: string }       // url yang membentuk proxyUrl
const entries = new Map<string, Entry>();
const stores = new Map<string, Writable<RuntimeSession | null>>();
const pending = new Map<string, { key: string; promise: Promise<RuntimeSession> }>();
const gens = new Map<string, number>();                      // dinaikkan oleh releaseSession
```
Helper internal `storeOf(tabId)` (get-or-create `writable(null)`), `publish(tabId, entry | null)` (set `entries` + store; store tidak dihapus dari Map, nilainya `null` setelah release).

1. `sessionFor(tabId)`: `return { subscribe: storeOf(tabId).subscribe }` (Readable).
2. `shouldSuspend(visible, locked)`: `return !visible && !locked;`
3. `openExternal(url)`: salinan perilaku `openUrl` di `modules/terminal/links.ts` (JANGAN impor modul itu):
   ```ts
   const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime;
   if (rt?.BrowserOpenURL) rt.BrowserOpenURL(url); else window.open(url, '_blank', 'noopener');
   ```
4. `ensureSession(tab)`:
   - `url = tab.url ? normalizeUrl(tab.url) : null`; `null` -> `throw new Error('URL tidak valid.')`. Selalu abaikan `tab.sessionId`.
   - `key = dedupeKey(url)!`. Bila `pending.get(tab.id)` ada dan `key` sama -> kembalikan promise-nya (pemanggilan bersamaan berbagi satu promise). Bila ada pending dengan key berbeda -> tunggu dulu (`await prev.promise.catch(() => {})`) lalu lanjut (serial).
   - Inti `openFor(tabId, url, key)`:
     - `gen = gens.get(tabId) ?? 0`; `cur = entries.get(tabId)`.
     - Bila `cur` ada dan `dedupeKey(cur.url) === key` -> kembalikan `cur` (pakai ulang; cookie sesi tetap).
     - Bila `cur` ada dan origin sama (`new URL(cur.url).origin === new URL(url).origin`): turunkan `proxyUrl` baru dengan mengganti path: `base = cur.proxyUrl`; `suffix = new URL(cur.url).pathname + new URL(cur.url).search`; bila `base.endsWith(suffix)` -> `proxyUrl = base.slice(0, base.length - suffix.length) + new URL(url).pathname + new URL(url).search + new URL(url).hash`; `publish(tabId, { sessionId: cur.sessionId, proxyUrl, url })`; kembalikan. Bila `endsWith` gagal, jatuh ke langkah berikut (browser.open baru).
     - Selain itu: `s = await openBrowser(url)`. Bila `(gens.get(tabId) ?? 0) !== gen` (tab dilepas saat menunggu) -> `void closeBrowser(s.sessionId).catch(() => {})` lalu `throw new Error('Sesi dibatalkan.')`. Sebaliknya: `old = entries.get(tabId)`; `publish(tabId, { ...s, url })`; bila `old` -> `void closeBrowser(old.sessionId).catch(() => {})` (tutup SETELAH yang baru terbuka agar proxy tidak berhenti di antaranya); kembalikan `{ sessionId: s.sessionId, proxyUrl: s.proxyUrl }`.
   - Daftarkan promise di `pending`, dan hapus entri `pending` di `finally` hanya bila masih promise yang sama. Kembalikan hanya `{ sessionId, proxyUrl }` (tanpa `url`).
5. `releaseSession(tabId)` (idempoten; `browser.close` tepat sekali per sesi): `gens.set(tabId, (gens.get(tabId) ?? 0) + 1)`; `pending.delete(tabId)`; `e = entries.get(tabId)`; `publish(tabId, null)`; bila `e` -> `await closeBrowser(e.sessionId).catch(() => {})`. Pemanggilan kedua tidak menemukan entri dan tidak memanggil apa pun. Sesi yang masih dalam proses `browser.open` ditutup oleh `openFor` sendiri (cek `gen`).

### Langkah 3: `BrowserTab.svelte` (tulis ulang; pertahankan struktur DOM/gaya dasar yang ada)

Baca dulu berkas yang ada: pertahankan props, snippet `frame`, wrapper `.browser-tab[hidden]`, `.viewport`, atribut iframe (`sandbox`, `referrerpolicy`, `title`, kelas `frame`). HAPUS: address bar/tombol Go buatan sendiri (diganti `NavBar`), blok galat sendiri (galat ditampilkan `NavBar`), handler `message` inline, impor `normalizeUrl`/`openBrowser`/`closeBrowser` dari `./client`, pemakaian `layout.renameTab`. Komponen TIDAK PERNAH membaca `pane.sessionId`.

**3.1 Impor dan state**
```ts
import { onMount, onDestroy, untrack } from 'svelte';
import type { Snippet } from 'svelte';
import { get } from 'svelte/store';
import { findTab, type Tab } from '../layout/model';
import { layout } from '../../lib/stores/layout';
import { hostOf } from './client';
import { normalizeUrl } from './tabs';
import { ensureSession, releaseSession, shouldSuspend, openExternal } from './lifecycle';
import { historyFor, dropHistory, canBack, canForward, current } from './history';
import { subscribeNav } from './messages';
import NavBar from './NavBar.svelte';
```
- `const tabId = untrack(() => pane.id);` (id tab stabil selama komponen hidup); `const hist = historyFor(tabId);` (dipakai sebagai `$hist`).
- `let currentUrl = $state(untrack(() => (pane.url ? normalizeUrl(pane.url) : null) ?? ''))` (URL asli halaman terkini; `''` = keadaan kosong).
- `let session = $state<{ sessionId: string; proxyUrl: string } | null>(null)`, `let src = $state('')` (src iframe; `''` = belum ada, `'about:blank'` = ditangguhkan/dihentikan), `let loading = $state(false)`, `let error = $state<string | null>(null)`, `let suspended = $state(false)`, `let reloadKey = $state(0)`, `let iframeEl = $state<HTMLIFrameElement | null>(null)`, `let rootEl: HTMLDivElement`.
- `const locked = $derived(pane.browserConfig?.locked === true)`.
- Variabel non-reaktif: `seq = 0` (token pembatalan muat), `destroyed = false`, `loadTimer`, `suspendTimer`, `persistTimer`, `pendingPersist: { url: string; title: string } | null`.

**3.2 Muat (`load`)** — satu pintu untuk semua pemuatan:
```ts
async function load(url: string): Promise<void>
```
- `const my = ++seq; clearLoadTimer(); loading = true; error = null; suspended = false;`
- `try { const s = await ensureSession({ ...pane, url }); if (my !== seq || destroyed) return; session = s; currentUrl = url; src = s.proxyUrl; reloadKey++; startLoadTimer(my); } catch (e) { if (my === seq && !destroyed) { loading = false; error = messageOf(e); } }`.
- `ensureSession({ ...pane, url })` dipakai agar `ensureSession` menerima URL tujuan; `tab.sessionId` tetap diabaikan olehnya. `reloadKey++` memaksa iframe dibuat ulang (dipakai untuk Reload/Coba lagi dengan `src` yang sama dan untuk resume).
- `messageOf(e)`: `e instanceof Error ? e.message : String(e)`, kosong -> `'Gagal membuka URL.'`.
- Timeout muat: `startLoadTimer(my)`: `loadTimer = setTimeout(() => { if (my === seq && loading) { loading = false; error = 'Halaman tidak merespons dalam 30 detik.'; } }, 30_000)`. `clearLoadTimer()` dipanggil saat iframe `load`, pesan nav, stop, suspend, destroy, dan awal `load`.

**3.3 Keadaan awal (`onMount`)**
- Bila `currentUrl === ''` (url kosong/tidak valid dari layout lama): keadaan kosong. Tidak ada galat tak tertangani; tampilkan hint di viewport dan fokuskan input address bar setelah `await tick()`: `if (visible) rootEl?.querySelector<HTMLInputElement>('input')?.focus()` (NavBar tidak punya prop fokus; ini satu-satunya akses DOM, di dalam `rootEl` sendiri).
- Selain itu: bila `h = get(hist)` kosong (`current(h) === null`) -> `hist.push({ url: currentUrl, title: pane.title ?? '' })` (jangan `reset` bila sudah ada riwayat, mis. pemasangan ulang). Lalu: bila `shouldSuspend(visible, locked)` -> mulai dalam keadaan ditangguhkan TANPA membuat sesi (`suspended = true; src = 'about:blank'`; sesi dibuat saat pertama terlihat; ini menghindari memuat banyak tab tak terlihat setelah hydrate). Selain itu `void load(currentUrl)`.
- Pasang `unsubNav = subscribeNav({ getSessionId: () => session?.sessionId, getProxyOrigin: () => { try { return session ? new URL(session.proxyUrl).origin : undefined } catch { return undefined } }, getSource: () => iframeEl?.contentWindow, onNav })` di `onMount` SEKALI (getter malas, tidak perlu efek).
- `onNav({ url, title })`: `clearLoadTimer(); loading = false; error = null; currentUrl = url; hist.push({ url, title });` (push mengabaikan URL sama dengan entri aktif sehingga Back/Forward yang memuat ulang iframe tidak menggandakan entri); lalu `persistNav(url, title)`.
- Bagian lain komponen JANGAN memanggil `onBrowserMessage` (milik tiket 6).

**3.4 Persistensi layout (debounce ringan)**
- `persistNav(url, title)`: simpan `pendingPersist = { url, title: (title || '').trim().slice(0, 120) || hostOf(url) }`; reset `persistTimer = setTimeout(flushPersist, 300)`.
- `flushPersist()`: bila `pendingPersist`: `layout.updateTab(paneId, tabId, { url, title })` (kunci patch hanya `url` dan `title`; `browserConfig` TIDAK dikirim agar `viewport`/`profile` tidak tersentuh); kosongkan `pendingPersist` dan timer. `updateTab` mengembalikan doc sama bila nilai tidak berubah, jadi aman. `paneId` dibaca saat dipanggil (reaktif terhadap perpindahan pane).

**3.5 Handler NavBar**
- `onNavigate(url)` (sudah dinormalisasi oleh NavBar): `hist.push({ url, title: '' }); persistNav(url, ''); void load(url);` (title kosong -> fallback host di `persistNav`; title asli menyusul lewat `onNav`).
- `onBack()`: `if (!canBack(get(hist))) return; hist.back(); const e = current(get(hist)); if (e) { persistNav(e.url, e.title); void load(e.url); }`. `onForward()` serupa dengan `hist.forward()`.
- `onReload()`: `if (currentUrl) void load(currentUrl);` (iframe dibuat ulang dengan `src` untuk URL terkini). `onRetry()`: sama dengan `onReload`.
- `onStop()`: `++seq` (batalkan `ensureSession` yang tertunda); `clearLoadTimer(); loading = false;` lalu `try { iframeEl?.contentWindow?.stop(); } catch { src = 'about:blank'; }` (lintas origin menolak -> kosongkan `src`; pengguna menekan Reload untuk memuat lagi).
- `onOpenExternal()`: `if (currentUrl) openExternal(currentUrl);` (URL asli, BUKAN `proxyUrl`).
- `onToggleLock()`: `layout.updateTab(paneId, tabId, { browserConfig: { ...pane.browserConfig, locked: !locked } });` (merge; `viewport`/`profile` tidak ditimpa).
- Event `load` iframe: `onload={() => { if (src === 'about:blank') return; clearLoadTimer(); loading = false; }}`. (Galat jaringan/proxy dalam iframe ditampilkan sebagai halaman galat proxy; yang ditangani di sini: `browser.open` gagal dan timeout.)

**3.6 Penangguhan iframe**
- `$effect` yang bergantung pada `visible` dan `locked`; baca state lain di dalam `untrack`:
  - Bila `shouldSuspend(visible, locked)`: `suspendTimer ??= setTimeout(() => { suspendTimer = undefined; if (destroyed || !shouldSuspend(visible, locked)) return; seq++; clearLoadTimer(); loading = false; suspended = true; src = 'about:blank'; }, 150)`. `sessionId` proxy TIDAK ditutup (cookie tab tetap).
  - Selain itu: batalkan `suspendTimer` (visibilitas berubah cepat -> tanpa reload ganda/kilatan); bila `suspended && currentUrl` -> `void load(currentUrl)` (memuat ulang ke URL terkini; `load` mengosongkan `suspended`). Bila `currentUrl === ''` tetap keadaan kosong.
  - Return cleanup efek: batalkan `suspendTimer`.
- Tab terkunci (`locked === true`) tidak pernah masuk cabang suspend, jadi `src` tidak dikosongkan dan halaman tetap hidup. Bila tab ditangguhkan lalu dikunci saat tidak terlihat, cabang kedua memuatnya kembali (perilaku wajar).
- Jangan menambah mekanisme drag/zoom/fokus: tidak ada `stopPropagation`, tidak ada `tabindex` tambahan, JANGAN menimpa `pointer-events` pada iframe atau ancestor-nya (aturan `body.pane-dragging .pane-host { pointer-events: none }` dari `LayoutArea.svelte` harus tetap berlaku). Pertahankan `hidden={!visible}` pada akar.

**3.7 Markup**
```svelte
<div class="browser-tab" hidden={!visible} bind:this={rootEl}>
  <NavBar {tabId} url={currentUrl} {loading} {error}
    canBack={canBack($hist)} canForward={canForward($hist)} {locked}
    {onBack} {onForward} {onReload} {onStop} {onNavigate}
    {onOpenExternal} {onToggleLock} {onRetry} extra={toolbarExtra} />
  <div class="viewport">
    {#if viewportWrapper}{@render viewportWrapper(frame)}{:else}{@render frame()}{/if}
  </div>
</div>
```
- Snippet `frame`: `{#if src}{#key reloadKey}<iframe bind:this={iframeEl} class="frame" title="Browser" {src} sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals" referrerpolicy="no-referrer" onload={onFrameLoad}></iframe>{/key}{:else if loading}<div class="hint">Memuat...</div>{:else if !currentUrl}<div class="hint">Masukkan URL pada address bar lalu tekan Enter.</div>{/if}`. Bila `suspended` dan `src === 'about:blank'`, iframe tetap dirender (kosong) sehingga `src` non-aktif memang `about:blank`.
- Gaya: pertahankan `.browser-tab`, `.browser-tab[hidden]`, `.viewport`, `.frame`, `.hint`; hapus gaya `.toolbar`, `.address`, `.go`, `.error` yang tidak lagi dipakai (toolbar/galat kini milik NavBar).

**3.8 Destroy**
```ts
onDestroy(() => {
  destroyed = true; seq++;
  clearLoadTimer(); clearTimeout(suspendTimer);
  flushPersist(); clearTimeout(persistTimer);
  unsubNav?.();
  // Tunda satu tick: pindah pane/drag bisa memasang ulang tab; hanya lepas sesi bila tab benar-benar hilang dari layout.
  setTimeout(() => {
    if (findTab(get(layout), (t) => t.id === tabId)) return;
    void releaseSession(tabId);
    dropHistory(tabId);
  }, 0);
});
```
Pindah tab/pane lewat drag tidak memanggil `browser.close` (tab masih ada di layout); menutup tab memanggil `releaseSession` -> `browser.close` tepat sekali.

### Langkah 4: Verifikasi mandiri

- Dari root repo: `go build ./...` lulus (tidak ada perubahan Go).
- `cd frontend && npm run build` lulus.
- `cd frontend && npm run check` (informatif): tidak boleh menambah galat pada tiga berkas milik fitur ini. Bila galat muncul karena stub `NavBar`/`history`/`messages` belum memiliki signature final, sesuaikan pemakaian ke signature overview 2.2 s.d. 2.4, bukan sebaliknya.
- `grep -n "STUB" frontend/src/modules/browser/tabs.ts frontend/src/modules/browser/lifecycle.ts` tidak boleh menemukan apa pun.
- Pastikan `git status` hanya menunjukkan perubahan pada tiga ownedPaths.

## Perubahan

Diubah (menimpa stub foundation atau tulis ulang):
- `frontend/src/modules/browser/tabs.ts`: ditimpa penuh (normalizeUrl, dedupeKey, findBrowserTab, openBrowserTab).
- `frontend/src/modules/browser/lifecycle.ts`: ditimpa penuh (ensureSession, releaseSession, sessionFor, shouldSuspend, openExternal).
- `frontend/src/modules/browser/BrowserTab.svelte`: ditulis ulang (merakit NavBar/history/messages/lifecycle, penangguhan, persistensi, timeout).

Tidak ada berkas baru; tidak ada berkas lain yang disentuh.

## Wiring

Yang diekspos untuk langkah Wiring (JANGAN disambungkan oleh fitur ini):
- `tabs.ts`: `openBrowserTab`, `findBrowserTab`, `normalizeUrl` (baru; nilai `string | null`) untuk diekspor dari `modules/browser/index.ts` dengan alias karena `index.ts` kini mengimpor `normalizeUrl` lama dari `./client`. Aksi palette `browser.open-url` di `index.ts` diganti memakai `openBrowserTab(raw)`.
- `lifecycle.ts`: dipakai internal oleh `BrowserTab.svelte`; tidak perlu ekspor di `index.ts`.
- `BrowserTab.svelte`: sudah terdaftar lewat `registerPaneKind('browser', ...)` dari tiket 1; props tidak berubah, jadi `index.ts` tidak perlu diubah untuk komponen ini.
- Hal yang perlu diperiksa Wiring: props `NavBar` yang dipakai `BrowserTab.svelte` cocok dengan NavBar final; `subscribeNav` (termasuk `getSource`) dan `historyFor` sesuai signature final; `extra` menerima `toolbarExtra`; slot `viewportWrapper` masih membungkus iframe; tidak ada stub tersisa di `tabs.ts` dan `lifecycle.ts`.
- Tidak ada wrapper pane `browser` di `persist/register.ts` (semua logika di dalam `BrowserTab.svelte`).

## Selesai bila

- `tabs.ts`: `normalizeUrl('localhost:5173')` -> `http://localhost:5173/`, `normalizeUrl('example.com')` -> `https://example.com/`, `javascript:alert(1)`, `file:///x`, `''` -> `null`; `dedupeKey` mengabaikan fragment dan `/` penutup pada path kosong; `openBrowserTab` mengaktifkan+memfokuskan tab yang ada (lintas pane) atau membuat tab baru, dan pada URL tidak valid menampilkan toast galat serta mengembalikan `null`.
- `lifecycle.ts`: `ensureSession` selalu `browser.open` (tanpa memakai `tab.sessionId`), berbagi promise untuk panggilan bersamaan, memakai ulang sesi runtime untuk URL/origin sama; `releaseSession` idempoten dan `browser.close` tepat sekali; `shouldSuspend` = `!visible && !locked`; `openExternal` menyalin perilaku `openUrl` terminal tanpa mengimpornya.
- `BrowserTab.svelte`: merakit NavBar/history/messages; URL dan title tersimpan ke layout via `updateTab` (debounce, tanpa menyentuh `browserConfig`); kunci tab merge ke `browserConfig`; iframe non-aktif `about:blank` setelah ~150 ms kecuali terkunci dan dimuat ulang saat terlihat; timeout muat 30 s menampilkan galat dengan Coba lagi; url kosong/rusak menampilkan keadaan kosong tanpa galat tak tertangani; destroy melepas sesi + `dropHistory` hanya bila tab hilang dari layout; slot `toolbarExtra`/`viewportWrapper` utuh; tidak ada `stopPropagation`/`tabindex`/`pointer-events` yang merusak pintasan atau drag.
- Hanya tiga ownedPaths yang berubah; tidak ada dependensi baru; tidak ada unit test.
- Guard: `go build ./...` lulus; `cd frontend && npm run build` lulus (path fitur ini ter-build); `npm run check` tidak menambah galat pada tiga berkas ini. Verifikasi manual (palette `openBrowserTab`, restart, pindah tab, kunci, buka di browser sistem) dikerjakan pada langkah Wiring.
