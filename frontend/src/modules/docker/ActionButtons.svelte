<script lang="ts">
  import { runAction, parseDockerError, isRunningState, type Action } from './client';
  import { refreshContainers } from './store';

  let {
    id, status, name = '', compact = false, onerror, ondone,
  }: {
    id: string; status: string; name?: string; compact?: boolean;
    onerror?: (msg: string) => void; ondone?: () => void;
  } = $props();

  let busy = $state<Action | ''>('');
  let confirming = $state<Action | ''>('');

  let running = $derived(isRunningState(status));

  async function exec(a: Action) {
    confirming = '';
    busy = a;
    try {
      await runAction(a, id);
      onerror?.('');
    } catch (e) {
      onerror?.(parseDockerError(e).message);
    } finally {
      busy = '';
      void refreshContainers();
      ondone?.();
    }
  }

  // Start langsung; stop/restart minta konfirmasi dulu.
  function ask(a: Action) {
    if (a === 'start') void exec(a);
    else confirming = confirming === a ? '' : a;
  }
</script>

<span class="dk-acts" class:compact>
  {#if confirming}
    <span class="ask" role="alertdialog" aria-label="Konfirmasi">
      <span class="q">{confirming === 'stop' ? 'Hentikan' : 'Restart'}{name ? ' ' + name : ''}?</span>
      <button type="button" class="danger" onclick={() => void exec(confirming as Action)}>Ya</button>
      <button type="button" onclick={() => (confirming = '')}>Batal</button>
    </span>
  {:else}
    {#if !running}
      <button type="button" disabled={busy !== ''} title="Start" aria-label="Start" onclick={() => ask('start')}>{busy === 'start' ? '…' : '▶'}{#if !compact}<span>Start</span>{/if}</button>
    {/if}
    {#if running}
      <button type="button" disabled={busy !== ''} title="Stop" aria-label="Stop" onclick={() => ask('stop')}>{busy === 'stop' ? '…' : '■'}{#if !compact}<span>Stop</span>{/if}</button>
      <button type="button" disabled={busy !== ''} title="Restart" aria-label="Restart" onclick={() => ask('restart')}>{busy === 'restart' ? '…' : '↻'}{#if !compact}<span>Restart</span>{/if}</button>
    {/if}
  {/if}
</span>

<style>
  .dk-acts { display: inline-flex; align-items: center; gap: 4px; flex-wrap: wrap; }
  button {
    background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333);
    border-radius: 4px; padding: 2px 8px; font-size: 12.5px; cursor: pointer; line-height: 1.4;
    display: inline-flex; align-items: center; gap: 5px;
  }
  .compact button { padding: 0 6px; font-size: 12px; border-color: transparent; background: transparent; color: var(--fg-muted, #888); }
  button:hover:not(:disabled) { background: var(--bg-hover, #2c2c2c); color: var(--fg, #ddd); }
  button:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: 1px; }
  button:disabled { opacity: .5; cursor: default; }
  button.danger { color: var(--danger, #e49a9a); border-color: color-mix(in srgb, var(--danger, #e49a9a) 50%, var(--border, #333)); }
  .ask { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; }
  .q { color: var(--fg, #ddd); max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
