<script lang="ts">
  import TreeNode from './TreeNode.svelte';
  import RedisKeys from './RedisKeys.svelte';
  import Glyph from './Glyph.svelte';
  import ContextMenu from './ContextMenu.svelte';
  import { errMsg, type DbConn } from './client';
  import type { TNode } from './tree';

  let { conn, node, depth = 0 }: { conn: DbConn; node: TNode; depth?: number } = $props();

  let open = $state(false);
  let loading = $state(false);
  let err = $state<string | null>(null);
  let children = $state<TNode[] | null>(null);
  let menuAt = $state<{ x: number; y: number } | null>(null);

  function onContext(e: MouseEvent) {
    if (!node.menu) return;
    e.preventDefault();
    menuAt = { x: e.clientX, y: e.clientY };
  }

  async function ensureLoaded() {
    if (children !== null || loading || !node.load) return;
    loading = true;
    err = null;
    try {
      children = await node.load();
    } catch (e) {
      err = errMsg(e);
    } finally {
      loading = false;
    }
  }

  function toggle() {
    if (!node.branch) return;
    open = !open;
    if (open) void ensureLoaded();
  }

  function refresh() {
    children = null;
    err = null;
    if (open) void ensureLoaded();
  }

  function click() {
    if (node.open) node.open();
    else toggle();
  }
</script>

<div class="node">
  <div class="row" class:muted={node.muted} style:padding-left={`${6 + depth * 12}px`} oncontextmenu={onContext} role="presentation">
    {#if node.branch}
      <button type="button" class="chev" aria-label={open ? 'Ciutkan' : 'Buka'} aria-expanded={open} onclick={toggle}>{open ? '▾' : '▸'}</button>
    {:else}
      <span class="chev"></span>
    {/if}
    <button type="button" class="label" title={node.label + (node.sub ? ' · ' + node.sub : '')} onclick={click} ondblclick={node.open ? toggle : undefined}>
      <span class="gl"><Glyph name={node.glyph} /></span>
      <span class="txt">{node.label}</span>
      {#if node.sub}<span class="sub">{node.sub}</span>{/if}
      {#each node.tags ?? [] as t (t)}<span class="tag" class:pk={t === 'PK'}>{t}</span>{/each}
    </button>
  </div>
  {#if menuAt && node.menu}
    <ContextMenu x={menuAt.x} y={menuAt.y} items={node.menu} onClose={() => (menuAt = null)} />
  {/if}
  {#if open}
    {#if node.redisDb !== undefined}
      <RedisKeys {conn} db={node.redisDb} depth={depth + 1} />
    {:else if loading}
      <div class="info" style:padding-left={`${24 + depth * 12}px`}>Memuat...</div>
    {:else if err}
      <div class="info error" style:padding-left={`${24 + depth * 12}px`} role="alert">
        {err} <button type="button" class="link" onclick={refresh}>Coba lagi</button>
      </div>
    {:else if children}
      {#each children as ch (ch.id)}
        <TreeNode {conn} node={ch} depth={depth + 1} />
      {:else}
        <div class="info" style:padding-left={`${24 + depth * 12}px`}>(kosong)</div>
      {/each}
    {/if}
  {/if}
</div>

<style>
  .row { display: flex; align-items: center; min-height: 24px; padding-right: 6px; border-radius: 5px; }
  .row:hover { background: var(--bg-hover); }
  .row.muted { opacity: 0.6; }
  .chev { flex: none; width: 16px; padding: 0; border: 0; background: transparent; color: var(--fg-muted); font-size: 10px; text-align: center; cursor: pointer; }
  .chev:hover:not(:disabled) { background: transparent; color: var(--fg); }
  span.chev { cursor: default; }
  .label { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; padding: 2px 0; border: 0; background: transparent; text-align: left; font-size: 12.5px; }
  .label:hover:not(:disabled) { background: transparent; }
  .gl { flex: none; display: inline-flex; color: var(--fg-muted); }
  .txt { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { flex: none; font-size: 11px; color: var(--fg-muted); max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tag { flex: none; font-size: 9.5px; font-weight: 600; padding: 0 4px; line-height: 14px; border-radius: 3px; color: var(--fg-muted); background: var(--bg-hover); }
  .tag.pk { color: var(--accent); }
  .info { font-size: 12px; color: var(--fg-muted); padding: 3px 6px; }
  .info.error { color: var(--danger); }
  .link { border: 0; background: transparent; padding: 0; color: var(--accent); text-decoration: underline; font-size: 12px; }
</style>
