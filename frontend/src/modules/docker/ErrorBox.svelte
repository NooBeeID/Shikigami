<script lang="ts">
  import { errorTitle, type DockerError } from './client';
  let { error, onretry }: { error: DockerError; onretry?: () => void } = $props();
</script>

<div class="dk-err" role="alert">
  <div class="t">{errorTitle(error)}</div>
  <div class="m">{error.message}</div>
  {#if onretry}<div class="a"><button type="button" onclick={onretry}>Coba lagi</button></div>{/if}
</div>

<style>
  .dk-err {
    display: flex; flex-direction: column; gap: 6px; margin: 6px 8px 8px; padding: 10px 12px;
    font-size: 12.5px; color: var(--danger, #e49a9a);
    background: color-mix(in srgb, var(--danger, #e49a9a) 8%, var(--bg-elev, #222));
    border: 1px solid color-mix(in srgb, var(--danger, #e49a9a) 35%, var(--border, #333));
    border-radius: 8px;
  }
  .t { font-weight: 600; }
  .m { color: var(--fg, #ddd); line-height: 1.4; overflow-wrap: anywhere; }
  button {
    background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333);
    border-radius: 4px; padding: 2px 8px; font-size: 12.5px; cursor: pointer;
  }
  button:hover { background: var(--bg-hover, #2c2c2c); }
</style>
