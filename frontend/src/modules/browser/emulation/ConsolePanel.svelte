<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { get } from 'svelte/store';
  import type { Tab } from '../../layout/model';
  import { onBrowserMessage } from '../messages';
  import { sessionFor } from '../lifecycle';
  import { consoleFor } from './consoleStore';

  let { pane }: { pane: Tab; paneId: string } = $props();

  const tabId = untrack(() => pane.id);
  const store = consoleFor(tabId);
  const sess = sessionFor(tabId);
  const entries = store.entries;
  const open = store.open;

  type Level = 'log' | 'warn' | 'error';
  let levels = $state<Record<Level, boolean>>({ log: true, warn: true, error: true });
  const visible = $derived($entries.filter((x) => levels[x.level]));

  function isLevel(v: unknown): v is Level {
    return v === 'log' || v === 'warn' || v === 'error';
  }

  function handleMessage(m: { sessionId: string; type: string; data: unknown }) {
    if (m.type !== 'console' && m.type !== 'error') return;
    if (m.sessionId !== get(sess)?.sessionId) return;
    if (typeof m.data !== 'object' || m.data === null) return;
    const d = m.data as Record<string, unknown>;
    let level: Level;
    let text: string;
    if (m.type === 'console') {
      if (!isLevel(d.level) || !Array.isArray(d.args)) return;
      const args = d.args.slice(0, 20);
      if (!args.every((a) => typeof a === 'string')) return;
      level = d.level;
      text = (args as string[]).map((a) => a.slice(0, 2000)).join(' ');
    } else {
      const message = typeof d.message === 'string' ? d.message.slice(0, 2000) : '';
      const stack = typeof d.stack === 'string' ? d.stack.slice(0, 4000) : '';
      level = 'error';
      text = message + (stack ? '\n' + stack : '');
    }
    store.push({ level, text, ts: Date.now() });
  }

  let off: (() => void) | undefined = onBrowserMessage(handleMessage);
  onDestroy(() => off?.());

  function toggle(l: Level) {
    levels[l] = !levels[l];
  }

  function fmt(ts: number): string {
    const d = new Date(ts);
    const p = (n: number) => String(n).padStart(2, '0');
    return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  }
</script>

{#if $open}
  <div class="panel" role="log" aria-label="Console">
    <div class="head">
      {#each ['log', 'warn', 'error'] as const as l (l)}
        <button class="f {l}" aria-pressed={levels[l]} onclick={() => toggle(l)}>
          {l === 'log' ? 'Log' : l === 'warn' ? 'Warn' : 'Error'}
        </button>
      {/each}
      <button class="f clear" onclick={() => store.clear()}>Bersihkan</button>
    </div>
    <div class="list">
      {#each visible as e, i (e.ts + ':' + i)}
        <div class="row {e.level}"><span class="t">{fmt(e.ts)}</span><span class="x">{e.text}</span></div>
      {:else}
        <div class="empty">Belum ada log.</div>
      {/each}
    </div>
  </div>
{/if}

<style>
  .panel {
    flex: 0 0 auto;
    height: 180px;
    display: flex;
    flex-direction: column;
    border-top: 1px solid var(--border, #333);
    background: var(--bg, #1a1a1a);
    color: var(--fg, #ddd);
    font-size: 12px;
  }
  .head {
    display: flex;
    gap: 6px;
    padding: 4px 6px;
    border-bottom: 1px solid var(--border, #333);
  }
  .f {
    height: 20px;
    padding: 0 8px;
    font-size: 11px;
    border: 1px solid var(--border, #333);
    background: var(--bg-elev, #222);
    color: var(--fg-muted, #999);
    border-radius: 4px;
    cursor: pointer;
  }
  .f[aria-pressed='true'] { color: var(--fg, #ddd); background: var(--bg-hover, #2a2a2a); }
  .f.warn[aria-pressed='true'] { color: #e5c07b; }
  .f.error[aria-pressed='true'] { color: #e06c75; }
  .f.clear { margin-left: auto; }
  .list { flex: 1; overflow: auto; font-family: ui-monospace, monospace; }
  .row { display: flex; gap: 8px; padding: 2px 8px; border-bottom: 1px solid var(--border, #2a2a2a); }
  .t { color: var(--fg-muted, #888); flex: 0 0 auto; }
  .x { white-space: pre-wrap; word-break: break-word; }
  .row.warn .x { color: #e5c07b; }
  .row.error .x { color: #e06c75; }
  .empty { padding: 8px; color: var(--fg-muted, #888); }
</style>
