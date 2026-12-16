<script lang="ts">
  import { onMount } from 'svelte';
  import { isMac } from '../../lib/platform';
  import { isWeb } from '../../lib/ipc';
  import { copyText, readClipboardText } from '../../lib/clipboard';
  import { showToast } from '../openfolder/toast-store';
  import { Terminal } from '@xterm/xterm';
  import { FitAddon } from '@xterm/addon-fit';
  import '@xterm/xterm/css/xterm.css';
  import {
    attachSession,
    base64ToBytes,
    resizeSession,
    subscribeExit,
    subscribeOutput,
    writeSession,
    type OutputEvent,
  } from './terminal-client';
  import { currentTerminalFontSize, registerTerminalInstance, zoomedFontSize } from './font-scale';
  import { registerTerminalPaste, savePastedFile, pastedFiles, formatDroppedPaths } from './paste';
  import { registerTerminalLinks } from './links';
  import { applyStickyMods } from '../../lib/mobile';
  import { get } from 'svelte/store';
  import { LineTracker } from '../vault/line-tracker';
  import { vaultEntries, startVault } from '../vault/store';
  import TerminalVaultMenu from '../vault/TerminalVaultMenu.svelte';
  import type { VaultEntry } from '../vault/client';
  import PromptBar from './PromptBar.svelte';
  import OpenInBrowser from './OpenInBrowser.svelte';
  import { isPromptBarOpen, normalizePromptText, setPromptBarOpen } from './prompt-bar-state';
  import { hint, matchMod } from '../../lib/platform';

  let { sessionId, scrollback = 2000, visible = true, fontSize, onTitle }:
    { sessionId: string; scrollback?: number; visible?: boolean; fontSize?: number; onTitle?: (t: string) => void } = $props();

  const MAX_QUEUE_BYTES = 8 * 1024 * 1024;
  let visibleNow = visible;
  let applyVisible: (v: boolean) => void = () => {};
  let setFontSize: (n: number) => void = () => {};

  $effect(() => { applyVisible(visible); });
  $effect(() => { if (fontSize !== undefined) setFontSize(fontSize); });

  let host: HTMLDivElement;
  let attachError = $state('');
  let menu = $state<{ x: number; y: number; hasSel: boolean } | null>(null);
  let doCopy: () => void = () => {};
  let doPaste: () => void = () => {};

  // Autocomplete @Vault/ & @Kekkai/ saat mengetik di terminal (overlay; lihat vault/line-tracker.ts).
  startVault();
  let vaultMenu = $state<{ items: VaultEntry[]; index: number; prefix: string } | null>(null);
  let pickVault: (name: string) => void = () => {};
  let disposeToggle: () => void = () => {};

  // Prompt bar opsional (default tersembunyi). Saat terbuka, overlay perkiraan dimatikan.
  let barOpen = $state(false); // diisi dari isPromptBarOpen(id) di onMount
  let barText = $state('');
  let barEnded = $state(false);
  let wrapEl: HTMLDivElement | undefined = $state();
  let sendFromBar: (text: string) => Promise<void> = async () => {};
  let focusTerm: () => void = () => {};

  function setBar(v: boolean) {
    barOpen = v;
    setPromptBarOpen(sessionId, v);
    if (v) vaultMenu = null;
    else focusTerm();
  }

  onMount(() => {
    const id = sessionId;
    barOpen = isPromptBarOpen(id);
    visibleNow = visible;
    const term = new Terminal({
      theme: { background: '#1e1e1e', foreground: '#d4d4d4', cursor: '#d4d4d4' },
      cursorBlink: true,
      fontFamily: 'Menlo, Monaco, "Cascadia Mono", Consolas, "Courier New", monospace',
      fontSize: fontSize !== undefined ? zoomedFontSize(fontSize) : currentTerminalFontSize(),
      scrollback,
      allowProposedApi: false,
    });
    const vaultTracker = new LineTracker();
    const refreshVaultMenu = () => {
      const q = barOpen ? null : vaultTracker.query();
      if (!q) { vaultMenu = null; return; }
      const list = get(vaultEntries).filter((e) => e.name.startsWith(q.query));
      // satu-satunya kecocokan yang sudah persis diketik: tak perlu menu (Enter tetap mengirim)
      if (list.length === 0 || (list.length === 1 && list[0].name === q.query)) { vaultMenu = null; return; }
      const prev = vaultMenu && vaultMenu.prefix === q.query ? vaultMenu.index : 0;
      vaultMenu = { items: list, index: Math.min(prev, list.length - 1), prefix: q.query };
    };
    pickVault = (name) => {
      const m = vaultMenu;
      if (!m || ended) return;
      const rest = name.slice(m.prefix.length) + ' '; // hanya sisa nama: teks literal, bukan nilai
      vaultTracker.feed(rest);
      vaultMenu = null;
      writeSession(id, rest).catch(() => {});
      term.focus();
    };
    // true = tombol sudah dipakai menu (jangan kirim ke terminal)
    const vaultKey = (e: KeyboardEvent): boolean => {
      const m = barOpen ? null : vaultMenu;
      if (!m || e.type !== 'keydown' || e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return false;
      if (e.key === 'ArrowDown') vaultMenu = { ...m, index: (m.index + 1) % m.items.length };
      else if (e.key === 'ArrowUp') vaultMenu = { ...m, index: (m.index - 1 + m.items.length) % m.items.length };
      else if (e.key === 'Enter' || e.key === 'Tab') pickVault(m.items[m.index].name);
      else if (e.key === 'Escape') vaultMenu = null;
      else return false;
      e.preventDefault();
      return true;
    };
    focusTerm = () => term.focus();
    // Kirim teks bar ke PTY secara literal. Multi-baris lewat term.paste (bracketed paste bila
    // program memintanya), lalu Enter; satu baris ditulis langsung.
    sendFromBar = async (raw) => {
      const text = normalizePromptText(raw);
      if (!text || ended) return;
      vaultTracker.reset();
      if (text.includes('\n')) {
        term.paste(text);
        await new Promise((r) => setTimeout(r, 120)); // beri waktu TUI memproses paste sebelum Enter
      } else {
        await writeSession(id, text);
        await new Promise((r) => setTimeout(r, 30));
      }
      await writeSession(id, '\r');
    };
    // Toggle bar: hanya bila fokus ada di terminal ini (xterm atau bar); tidak menyentuh tombol lain.
    const onToggleKey = (e: KeyboardEvent) => {
      if (!matchMod(e, 'KeyL') || !wrapEl?.contains(document.activeElement)) return;
      e.preventDefault();
      e.stopPropagation();
      if (!e.repeat) setBar(!barOpen);
    };
    window.addEventListener('keydown', onToggleKey, true);
    disposeToggle = () => window.removeEventListener('keydown', onToggleKey, true);
    // Gaya Windows Terminal: Ctrl+C menyalin bila ada seleksi (kalau tidak, SIGINT),
    // Ctrl+Shift+C selalu menyalin, Ctrl+V / Ctrl+Shift+V menempel lewat event paste browser.
    // Mac: ⌘C/⌘V sudah ditangani native di desktop; di web ⌘C disalin lewat copyText (fallback HTTP).
    const copySelection = () => {
      const sel = term.getSelection();
      if (sel) void copyText(sel);
    };
    term.attachCustomKeyEventHandler((e) => {
      if (vaultKey(e)) return false; // menu/overlay @Vault/ memakai tombolnya dulu
      if (e.type !== 'keydown' || e.altKey) return true;
      const k = e.key.toLowerCase();
      if (isMac) {
        if (isWeb && e.metaKey && !e.ctrlKey && k === 'c' && term.hasSelection()) {
          e.preventDefault();
          copySelection();
          return false;
        }
        return true;
      }
      if (!e.ctrlKey || e.metaKey) return true;
      if (k === 'c' && (e.shiftKey || term.hasSelection())) {
        e.preventDefault();
        copySelection();
        return false;
      }
      if (k === 'v') return false; // biarkan browser memicu paste; xterm yang menanganinya
      return true;
    });
    doCopy = copySelection;
    doPaste = async () => {
      const t = await readClipboardText();
      if (t === null) {
        showToast(`Tempel tidak diizinkan di sini, pakai ${isMac ? '⌘V' : 'Ctrl+V'}`);
        return;
      }
      if (t && !ended) term.paste(t);
    };
    // Web: salin otomatis saat seleksi selesai (mouseup = gestur pengguna, perlu untuk execCommand).
    const onMouseUp = () => {
      if (isWeb && term.hasSelection()) copySelection();
    };
    // Web: menu klik kanan Salin/Tempel (menu browser tidak tahu seleksi xterm).
    const onContext = (e: MouseEvent) => {
      if (!isWeb) return;
      e.preventDefault();
      menu = { x: e.clientX, y: e.clientY, hasSel: term.hasSelection() };
    };
    // Tempel gambar/file (mis. screenshot di clipboard): simpan ke berkas sementara lalu ketik
    // path-nya, supaya agent (Claude Code) bisa membacanya. Teks biasa tetap lewat xterm.
    const onPasteFiles = (e: ClipboardEvent) => {
      const files = pastedFiles(e);
      if (files.length === 0) return;
      e.preventDefault();
      e.stopPropagation();
      if (ended) return;
      void (async () => {
        try {
          const paths = await Promise.all(files.map((f) => savePastedFile(f)));
          if (!ended) term.paste(formatDroppedPaths(paths));
        } catch (err) {
          showToast('Gagal menempel file: ' + (err instanceof Error ? err.message : String(err)), 'error');
        }
      })();
    };
    host.addEventListener('paste', onPasteFiles, true);
    host.addEventListener('mouseup', onMouseUp);
    host.addEventListener('contextmenu', onContext);
    const fit = new FitAddon();
    term.loadAddon(fit);
    let opened = false;
    const safeFit = () => {
      if (!opened) return;
      try { fit.fit(); } catch { /* host tersembunyi */ }
    };
    // Buka xterm hanya saat host sudah terpasang di DOM dan terlihat.
    const tryOpen = () => {
      if (opened || !host.isConnected || !visibleNow) return;
      const cs = getComputedStyle(host);
      const val = (n: string, fb: string) => cs.getPropertyValue(n).trim() || fb;
      const bg = val('--term-bg', '#1e1e1e');
      host.style.background = bg;
      term.options.theme = { background: bg, foreground: val('--term-fg', '#d4d4d4'), cursor: val('--term-cursor', '#d4d4d4') };
      term.open(host);
      opened = true;
      safeFit();
    };
    tryOpen();
    // Ubah font/zoom: ukuran sel xterm baru terukur ulang di frame berikutnya, jadi fit
    // sinkron memakai metrik lama (kolom/baris salah, panel tampak rusak). Pakai refitSettled.
    const unregisterFont = registerTerminalInstance(term, () => {
      if (!visibleNow || !opened) return;
      refitSettled();
    });

    // Antrian tulis saat tersembunyi.
    type Chunk = { data: Uint8Array | string; replay: boolean };
    let queue: Chunk[] = [];
    let queueBytes = 0;
    const sizeOf = (c: Uint8Array | string) => (typeof c === 'string' ? c.length : c.byteLength);
    // Scrollback yang diputar ulang memuat query terminal lama (CPR, DA, DECRQM).
    // Jawaban xterm untuk query itu tidak boleh dikirim ke program sebagai input,
    // karena program sudah tidak menunggunya (Codex jadi menerima ketikan nyasar).
    let replaying = 0;
    function writeChunk(c: Chunk) {
      if (!c.replay) { term.write(c.data); return; }
      replaying++;
      term.write(c.data, () => { replaying--; });
    }
    function emit(data: Uint8Array | string, replay = false) {
      const c: Chunk = { data, replay };
      if (visibleNow) { writeChunk(c); return; }
      queue.push(c);
      queueBytes += sizeOf(data);
      while (queueBytes > MAX_QUEUE_BYTES && queue.length > 1) {
        queueBytes -= sizeOf(queue.shift()!.data);
      }
    }

    let ended = false;
    let attachOffset: number | null = null;
    const pending: OutputEvent[] = [];
    let disposed = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    function markEnded() {
      if (ended) return;
      ended = true;
      barEnded = true;
      emit('\r\n[sesi berakhir]\r\n');
      term.options.disableStdin = true;
    }

    // Subscribe sebelum attach.
    const unsubOut = subscribeOutput(id, (ev) => {
      if (attachOffset === null) pending.push(ev);
      else if (ev.offset > attachOffset) emit(base64ToBytes(ev.data));
    });
    const unsubExit = subscribeExit(id, () => markEnded());

    // Kirim ukuran hanya bila berubah (force = setelah attach, PTY mungkin masih 80x24).
    let sentCols = 0;
    let sentRows = 0;
    const sendResize = (force = false) => {
      if (!force && term.cols === sentCols && term.rows === sentRows) return;
      // Host tersembunyi/runtuh (tab pindah, layout berubah) membuat fit() menghasilkan
      // ukuran mini. Mengirimnya ke PTY memaksa TUI (mis. Claude Code) menggambar ulang
      // seluruh percakapan pada lebar sempit, berulang tiap perubahan ukuran.
      if (term.cols < 10 || term.rows < 3 || host.clientWidth < 40 || host.clientHeight < 40) return;
      sentCols = term.cols;
      sentRows = term.rows;
      resizeSession(id, term.cols, term.rows).catch(() => {});
    };

    (async () => {
      try {
        const res = await attachSession(id);
        if (disposed) return;
        // Putar ulang scrollback pada ukuran PTY asal (ConPTY memakai posisi kursor
        // absolut), lalu fit ke ukuran panel; resize menyusun ulang tampilan.
        if (res.cols && res.rows && opened) {
          try { term.resize(res.cols, res.rows); } catch { /* abaikan */ }
        }
        emit(res.scrollback, true);
        attachOffset = res.offset;
        for (const ev of pending) {
          if (ev.offset > res.offset) emit(base64ToBytes(ev.data));
        }
        pending.length = 0;
        if (res.session.status === 'exited') markEnded();
        safeFit();
        sendResize(true);
      } catch (e) {
        if (disposed) return;
        const msg = 'Gagal terhubung ke sesi: ' + (e instanceof Error ? e.message : String(e));
        attachError = msg;
        emit('\r\n' + msg + '\r\n');
      }
    })();

    // Program (mis. Claude Code setelah /rename) mengubah judul lewat OSC 0/2.
    term.onTitleChange((t) => onTitle?.(t));
    const linkProvider = registerTerminalLinks(term, id);

    const unregisterPaste = registerTerminalPaste(id, (text) => {
      if (!ended) term.paste(text);
    });

    term.onData((d) => {
      if (ended || replaying > 0) return;
      vaultTracker.feed(d);
      refreshVaultMenu();
      writeSession(id, applyStickyMods(d)).catch(() => {});
    });

    applyVisible = (v) => {
      if (v === visibleNow) return;
      if (!v) {
        visibleNow = false;
        clearTimeout(timer);
        return;
      }
      visibleNow = true;
      tryOpen();
      for (const c of queue) writeChunk(c);
      queue = [];
      queueBytes = 0;
      safeFit();
      sendResize();
      try { term.refresh(0, term.rows - 1); } catch { /* belum terbuka */ }
    };
    setFontSize = (n) => {
      term.options.fontSize = zoomedFontSize(n);
      if (visibleNow && opened) refitSettled();
    };

    // fit() memakai ukuran sel xterm yang ter-cache; xterm mengukur ulang sel
    // lewat event DPR terpisah (mis. zoom native webview). Fit ulang setelah
    // ukuran sel mengendap, baru kirim ukuran ke PTY.
    const refitSettled = () => {
      if (!visibleNow) return;
      tryOpen();
      safeFit();
      clearTimeout(timer);
      // Zoom native (pageZoom) mengubah DPR; xterm mengukur ulang sel secara
      // asinkron. Tunggu dua frame + jeda agar fit() memakai ukuran sel baru.
      timer = setTimeout(() => {
        requestAnimationFrame(() => requestAnimationFrame(() => {
          if (!visibleNow || disposed) return;
          safeFit();
          sendResize();
          try { term.refresh(0, term.rows - 1); } catch { /* belum terbuka */ }
        }));
      }, 150);
    };
    const ro = new ResizeObserver(refitSettled);
    ro.observe(host);

    let dprMq: MediaQueryList | undefined;
    const onDprChange = () => { refitSettled(); watchDpr(); };
    const watchDpr = () => {
      dprMq?.removeEventListener('change', onDprChange);
      dprMq = window.matchMedia(`(resolution: ${window.devicePixelRatio}dppx)`);
      dprMq.addEventListener('change', onDprChange, { once: true });
    };
    watchDpr();

    return () => {
      disposed = true;
      disposeToggle();
      host.removeEventListener('paste', onPasteFiles, true);
      host.removeEventListener('mouseup', onMouseUp);
      host.removeEventListener('contextmenu', onContext);
      doCopy = () => {};
      doPaste = () => {};
      linkProvider.dispose();
      unregisterPaste();
      unsubOut();
      unsubExit();
      unregisterFont();
      ro.disconnect();
      dprMq?.removeEventListener('change', onDprChange);
      clearTimeout(timer);
      queue = [];
      applyVisible = () => {};
      setFontSize = () => {};
      term.dispose();
    };
  });
</script>

<div class="term-wrap" bind:this={wrapEl}>
  <div class="term-slot"><div class="term-host" bind:this={host}></div></div>
  <button type="button" class="bar-toggle" class:on={barOpen} aria-pressed={barOpen}
          title={`Prompt bar (${hint('⌘L', 'Ctrl+Shift+L')})`} aria-label="Prompt bar" onclick={() => setBar(!barOpen)}>⌨</button>
  {#if barOpen}
    <PromptBar bind:value={barText} disabled={barEnded} onsend={(t) => sendFromBar(t)} onclose={() => setBar(false)} />
  {/if}
  {#if vaultMenu}<TerminalVaultMenu items={vaultMenu.items} index={vaultMenu.index} prefix={vaultMenu.prefix} onpick={(n) => pickVault(n)} />{/if}
  <OpenInBrowser {sessionId} active={visible} />
</div>
<svelte:window onpointerdown={() => (menu = null)} onkeydown={(e) => { if (e.key === 'Escape') menu = null; }} onblur={() => (menu = null)} />
{#if menu}
  <div class="term-menu" role="menu" style="left:{menu.x}px;top:{menu.y}px" onpointerdown={(e) => e.stopPropagation()}>
    <button type="button" role="menuitem" disabled={!menu.hasSel} onclick={() => { doCopy(); menu = null; }}>Salin</button>
    <button type="button" role="menuitem" onclick={() => { doPaste(); menu = null; }}>Tempel</button>
  </div>
{/if}
{#if attachError}<div class="term-error">{attachError}</div>{/if}

<style>
  /* Windows memakai CSS zoom di <html>; counter-zoom agar koordinat mouse xterm konsisten
     dengan ukuran selnya. Ukuran host dikalikan --ui-zoom supaya tetap memenuhi pane. */
  /* Grid dua baris: terminal (1fr) + prompt bar (auto). Host tetap memakai trik counter-zoom di bawah. */
  .term-wrap { position: relative; width: 100%; height: 100%; min-height: 0; display: grid; grid-template-rows: minmax(0, 1fr) auto; }
  .bar-toggle { position: absolute; top: 6px; right: 14px; z-index: 35; width: 24px; height: 22px; padding: 0; font-size: 13px; line-height: 1;
    color: #d4d4d4; background: rgba(40, 40, 46, 0.6); border: 1px solid rgba(120, 120, 130, 0.5); border-radius: 4px; cursor: pointer; opacity: 0.45; }
  .bar-toggle:hover, .bar-toggle.on, .bar-toggle:focus-visible { opacity: 1; }
  .bar-toggle.on { background: var(--accent, #5b94ff); border-color: var(--accent, #5b94ff); color: #fff; }
  /* Host diisi lewat inset (bukan width/height persen dikali --ui-zoom): cara itu bergantung pada
     semantik CSS zoom WebView2 dan menyisakan ruang kosong (host cuma seluas pane x zoom) saat zoom != 100%.
     Inset 0 selalu memenuhi slot; zoom 1/--ui-zoom meniadakan zoom <html> agar koordinat xterm konsisten. */
  .term-slot { position: relative; min-width: 0; min-height: 0; overflow: hidden; }
  .term-host {
    position: absolute;
    inset: 0;
    zoom: calc(1 / var(--ui-zoom, 1));
  }
  .term-host :global(.xterm) { padding: 8px 10px; height: 100%; }
  .term-menu {
    position: fixed; z-index: 9000; min-width: 120px; padding: 4px;
    background: var(--bg-elev, #222); border: 1px solid var(--border, #444); border-radius: 6px;
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.35); color: var(--fg, #ddd); font-size: 14px;
    display: flex; flex-direction: column;
  }
  .term-menu button { background: none; border: 0; color: inherit; font: inherit; text-align: left; padding: 6px 10px; border-radius: 4px; cursor: pointer; }
  .term-menu button:hover:not(:disabled) { background: var(--bg-hover, #333); }
  .term-menu button:disabled { opacity: 0.45; cursor: default; }
  .term-error { font-size: 0.8rem; color: #c33; padding: 0.25rem 0.5rem; }
</style>
