<script lang="ts">
  import { untrack } from 'svelte';
  import JsonNode from './JsonNode.svelte';

  let { k, v, open = false, last = true, depth = 0 }: { k?: string; v: unknown; open?: boolean; last?: boolean; depth?: number } = $props();

  const MAX_CHILDREN = 100;
  let expanded = $state(untrack(() => open));
  let shown = $state(MAX_CHILDREN);

  const isArr = $derived(Array.isArray(v));
  const isObj = $derived(v !== null && typeof v === 'object');
  const entries = $derived(isObj ? (isArr ? (v as unknown[]).map((x, i) => [String(i), x] as [string, unknown]) : Object.entries(v as Record<string, unknown>)) : []);
  const summary = $derived(isArr ? `[${entries.length}]` : `{${entries.length}}`);
  const comma = $derived(last ? '' : ',');

  function scalarClass(x: unknown): string {
    return x === null ? 'null' : typeof x;
  }
  function scalarText(x: unknown): string {
    return typeof x === 'string' ? JSON.stringify(x) : String(x);
  }
</script>

{#if isObj}
  <div class="n" style:padding-left={depth ? '14px' : '0'}>
    <button type="button" class="tg" onclick={() => (expanded = !expanded)} aria-expanded={expanded}>{expanded ? '▾' : '▸'}</button>
    {#if k !== undefined}<span class="k">{k}</span><span class="p">: </span>{/if}
    {#if expanded}
      <span class="p">{isArr ? '[' : '{'}</span>
      {#each entries.slice(0, shown) as [ck, cv], i (ck)}
        <JsonNode k={isArr ? undefined : ck} v={cv} last={i === Math.min(shown, entries.length) - 1 && entries.length <= shown} depth={depth + 1} />
      {/each}
      {#if entries.length > shown}
        <div class="more" style:padding-left="14px"><button type="button" onclick={() => (shown += MAX_CHILDREN)}>... {entries.length - shown} lagi</button></div>
      {/if}
      <div style:padding-left="0"><span class="p">{isArr ? ']' : '}'}{comma}</span></div>
    {:else}
      <button type="button" class="sum" onclick={() => (expanded = true)}>{summary}</button><span class="p">{comma}</span>
    {/if}
  </div>
{:else}
  <div class="n leaf" style:padding-left={depth ? '14px' : '0'}>
    {#if k !== undefined}<span class="k">{k}</span><span class="p">: </span>{/if}<span class={scalarClass(v)}>{scalarText(v)}</span><span class="p">{comma}</span>
  </div>
{/if}

<style>
  .n { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12.5px; line-height: 1.5; word-break: break-word; }
  .tg { display: inline-block; width: 14px; margin-left: -14px; padding: 0; border: 0; background: transparent; color: var(--fg-muted); font-size: 10px; cursor: pointer; }
  .tg:hover:not(:disabled) { background: transparent; color: var(--fg); }
  .n:not(.leaf) > .tg { margin-left: 0; }
  .k { color: var(--accent); }
  .p { color: var(--fg-muted); }
  .string { color: var(--ok); }
  .number { color: #d19a66; }
  .boolean { color: #c678dd; }
  .null { color: var(--fg-muted); font-style: italic; }
  .sum { border: 0; background: transparent; padding: 0 2px; color: var(--fg-muted); font: inherit; cursor: pointer; }
  .sum:hover:not(:disabled) { background: transparent; color: var(--fg); }
  .more button { border: 0; background: transparent; padding: 0; color: var(--accent); font-size: 12px; }
</style>
