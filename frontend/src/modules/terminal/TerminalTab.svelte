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
  import { registerTerminalPaste } from './paste';
  import { registerTerminalLinks } from './links';
  import { applyStickyMods } from '../../lib/mobile';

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

  onMount(() => {
    const id = sessionId;
    visibleNow = visible;
    const term = new Terminal({
      theme: { background: '#1e1e1e', foreground: '#d4d4d4', cursor: '#d4d4d4' },
      cursorBlink: true,
      fontFamily: 'Menlo, Monaco, "Cascadia Mono", Consolas, "Courier New", monospace',
      fontSize: fontSize !== undefined ? zoomedFontSize(fontSize) : currentTerminalFontSize(),
      scrollback,
      allowProposedApi: false,
    });
    // Gaya Windows Terminal: Ctrl+C menyalin bila ada seleksi (kalau tidak, SIGINT),
    // Ctrl+Shift+C selalu menyalin, Ctrl+V / Ctrl+Shift+V menempel lewat event paste browser.
    // Mac: ⌘C/⌘V sudah ditangani native di desktop; di web ⌘C disalin lewat copyText (fallback HTTP).
    const copySelection = () => {
      const sel = term.getSelection();
      if (sel) void copyText(sel);
    };
    term.attachCustomKeyEventHandler((e) => {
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
    const unregisterFont = registerTerminalInstance(term, () => {
      if (!visibleNow || !opened) return;
      safeFit();
      sendResize();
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
      if (visibleNow && opened) {
        safeFit();
        sendResize();
      }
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

<div class="term-host" bind:this={host}></div>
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
  .term-host {
    width: calc(100% * var(--ui-zoom, 1));
    height: calc(100% * var(--ui-zoom, 1));
    zoom: calc(1 / var(--ui-zoom, 1));
    min-height: 0;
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
