<script lang="ts">
  import { layout } from '../../lib/stores/layout';
  import { activeTab, findLeaf, leaves } from '../layout/model';
  import { writeSession } from '../terminal/terminal-client';
  import { pasteToSession } from '../terminal/paste';
  import { ctrlSticky, mobileView, kbdOpen, termScale, zoomTerm, fitTermCols, TERM_SCALE_MIN, TERM_SCALE_MAX } from '../../lib/mobile';

  // Sesi terminal pada pane yang sedang fokus; bar hanya tampil bila ada.
  const sessionId = $derived.by(() => {
    const doc = $layout;
    const leaf = (doc.focusId ? findLeaf(doc, doc.focusId) : null) ?? leaves(doc)[0];
    if (!leaf) return null;
    const t = activeTab(leaf);
    return t.kind === 'terminal' && t.sessionId ? t.sessionId : null;
  });
  const show = $derived($mobileView === 'center' && !!sessionId);

  function send(data: string) {
    if (sessionId) void writeSession(sessionId, data).catch(() => {});
  }

  const SEQ = { esc: '\x1b', tab: '\t', up: '\x1b[A', down: '\x1b[B', right: '\x1b[C', left: '\x1b[D', ctrlc: '\x03' };

  // Tahan tombol panah untuk mengulang (seperti keyboard fisik).
  function hold(node: HTMLElement, seq: string) {
    let delay: ReturnType<typeof setTimeout> | undefined;
    let rep: ReturnType<typeof setInterval> | undefined;
    const stop = () => {
      if (delay) clearTimeout(delay);
      if (rep) clearInterval(rep);
      delay = rep = undefined;
    };
    const down = (e: PointerEvent) => {
      e.preventDefault(); // jangan curi fokus dari terminal (keyboard virtual tetap terbuka)
      send(seq);
      stop();
      delay = setTimeout(() => { rep = setInterval(() => send(seq), 70); }, 380);
    };
    node.addEventListener('pointerdown', down);
    for (const ev of ['pointerup', 'pointerleave', 'pointercancel']) node.addEventListener(ev, stop);
    return {
      destroy() {
        stop();
        node.removeEventListener('pointerdown', down);
        for (const ev of ['pointerup', 'pointerleave', 'pointercancel']) node.removeEventListener(ev, stop);
      },
    };
  }

  function keepFocus(e: PointerEvent) {
    e.preventDefault();
  }

  async function paste() {
    if (!sessionId) return;
    try {
      const t = await navigator.clipboard.readText();
      if (t) pasteToSession(sessionId, t);
    } catch {
      /* izin clipboard ditolak atau tidak tersedia: abaikan */
    }
  }

  function hideKeyboard() {
    (document.activeElement as HTMLElement | null)?.blur();
  }
</script>

{#if show}
  <div class="keys" role="toolbar" aria-label="Tombol terminal" onpointerdown={keepFocus}>
    <button type="button" class="k hide" class:big={$kbdOpen} aria-label="Sembunyikan keyboard" onclick={hideKeyboard}>
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="20" height="11" rx="2" /><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M7 13h10M8 20l4-3 4 3" /></svg>
      {#if $kbdOpen}<span class="bl">Tutup</span>{/if}
    </button>
    <button type="button" class="k" aria-label="Perkecil font terminal" disabled={$termScale <= TERM_SCALE_MIN} onclick={() => zoomTerm(-10)}><span>A<small>−</small></span></button>
    <button type="button" class="k" aria-label="Perbesar font terminal" disabled={$termScale >= TERM_SCALE_MAX} onclick={() => zoomTerm(10)}><span>A<small>+</small></span></button>
    <button type="button" class="k" aria-label="Pas 80 kolom" title="Pas 80 kolom" onclick={() => fitTermCols(80)}>80</button>
    <button type="button" class="k" onclick={() => send(SEQ.esc)}>Esc</button>
    <button type="button" class="k" onclick={() => send(SEQ.tab)}>Tab</button>
    <button type="button" class="k toggle" class:on={$ctrlSticky} aria-pressed={$ctrlSticky} onclick={() => ctrlSticky.update((v) => !v)}>Ctrl</button>
    <button type="button" class="k" aria-label="Panah kiri" use:hold={SEQ.left}>←</button>
    <button type="button" class="k" aria-label="Panah bawah" use:hold={SEQ.down}>↓</button>
    <button type="button" class="k" aria-label="Panah atas" use:hold={SEQ.up}>↑</button>
    <button type="button" class="k" aria-label="Panah kanan" use:hold={SEQ.right}>→</button>
    <button type="button" class="k" onclick={() => send('|')}>|</button>
    <button type="button" class="k" onclick={() => send('~')}>~</button>
    <button type="button" class="k" onclick={() => send('/')}>/</button>
    <button type="button" class="k" onclick={() => send('-')}>-</button>
    <button type="button" class="k warn" aria-label="Ctrl+C (batalkan)" onclick={() => send(SEQ.ctrlc)}>^C</button>
    <button type="button" class="k" onclick={paste}>Tempel</button>
  </div>
{/if}

<style>
  .keys {
    display: flex; gap: 6px; padding: 6px 8px; overflow-x: auto; overflow-y: hidden;
    background: var(--bg-elev); border-top: 1px solid var(--border);
    scrollbar-width: none; -webkit-overflow-scrolling: touch; touch-action: pan-x;
  }
  .keys::-webkit-scrollbar { display: none; }
  .k {
    flex: none; min-width: 44px; height: 40px; padding: 0 12px; display: grid; place-items: center;
    border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--fg);
    font-size: 15px; font-family: var(--mono, ui-monospace, monospace); -webkit-tap-highlight-color: transparent;
    user-select: none; -webkit-user-select: none; touch-action: manipulation;
  }
  .k:active { background: var(--bg-hover); }
  .k.toggle.on { background: var(--accent); border-color: var(--accent); color: #fff; }
  .k.warn { color: var(--danger); }
  .k:disabled { opacity: 0.35; }
  .k.hide { display: flex; gap: 6px; align-items: center; justify-content: center; }
  .k.hide.big { min-width: 96px; background: var(--accent); border-color: var(--accent); color: #fff; font-family: inherit; font-weight: 600; }
  .bl { font-size: 14px; }
  .k small { font-size: 11px; margin-left: 1px; }
</style>
