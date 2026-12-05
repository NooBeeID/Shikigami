<script lang="ts">
  import { historyClear, historyList, type HistoryEntry } from './client';

  let { connectionId, refreshKey = 0, onpick, format }: { connectionId: string; refreshKey?: number; onpick: (e: HistoryEntry) => void; format?: (text: string) => string } = $props();

  let open = $state(false);
  let entries = $state<HistoryEntry[]>([]);

  async function load() {
    try {
      entries = await historyList(connectionId);
    } catch {
      entries = [];
    }
  }

  $effect(() => {
    void refreshKey;
    void connectionId;
    if (open) void load();
  });

  async function toggle() {
    open = !open;
    if (open) await load();
  }
  async function clear() {
    await historyClear(connectionId).catch(() => {});
    entries = [];
  }
  const when = (ms: number) => new Date(ms).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' });
</script>

<span class="hm">
  <button type="button" onclick={toggle} aria-expanded={open}>Riwayat</button>
  {#if open}
    <div class="pop" role="menu">
      {#if entries.length === 0}
        <div class="e">Belum ada riwayat.</div>
      {:else}
        <div class="list">
          {#each entries as e (e.at + e.text)}
            <button type="button" class="it" role="menuitem" onclick={() => { onpick(e); open = false; }} title={e.text}>
              <span class="t">{(format ? format(e.text) : e.text).replace(/\s+/g, ' ').slice(0, 140)}</span>
              <span class="m" class:bad={!e.ok}>{when(e.at)} · {e.ok ? `${e.durationMs} ms` : 'gagal'}</span>
            </button>
          {/each}
        </div>
        <button type="button" class="clr" onclick={clear}>Hapus riwayat</button>
      {/if}
    </div>
  {/if}
</span>

<style>
  .hm { position: relative; display: inline-block; }
  .pop { position: absolute; right: 0; top: calc(100% + 4px); z-index: 30; width: min(460px, 86vw); background: var(--bg-elev); border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 8px 24px rgba(0, 0, 0, 0.3); padding: 4px; }
  .list { max-height: 300px; overflow: auto; display: flex; flex-direction: column; gap: 1px; }
  .it { display: flex; flex-direction: column; align-items: flex-start; gap: 1px; border: 0; background: transparent; text-align: left; padding: 4px 8px; border-radius: 5px; width: 100%; }
  .it:hover:not(:disabled) { background: var(--bg-hover); }
  .t { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%; }
  .m { font-size: 10.5px; color: var(--fg-muted); }
  .m.bad { color: var(--danger); }
  .e { padding: 8px; font-size: 12px; color: var(--fg-muted); }
  .clr { margin: 4px 4px 2px; padding: 1px 8px; font-size: 11.5px; }
</style>
