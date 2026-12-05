<script lang="ts">
  // Teks biasa dengan URL dan path file yang bisa diklik (dipakai di thread).
  import { findCandidates, type Candidate } from './links-detect';
  import { openUrl, resolveInWorkspace, openFileHit, type FileHit } from './links';

  let { text, workspaceId }: { text: string; workspaceId: string } = $props();

  const cands = $derived(findCandidates(text));
  // Path baru jadi link setelah terbukti ada di project (kunci: index kandidat).
  let hits = $state<Record<number, FileHit>>({});

  $effect(() => {
    const list = cands;
    const ws = workspaceId;
    let cancelled = false;
    hits = {};
    list.forEach((c, i) => {
      if (c.kind !== 'path') return;
      void resolveInWorkspace(ws, c.target).then((h) => {
        if (h && !cancelled) hits = { ...hits, [i]: h };
      });
    });
    return () => { cancelled = true; };
  });

  interface Seg { t: string; c?: Candidate; i?: number }
  const segs = $derived.by(() => {
    const out: Seg[] = [];
    let pos = 0;
    cands.forEach((c, i) => {
      if (c.index < pos) return;
      if (c.index > pos) out.push({ t: text.slice(pos, c.index) });
      out.push({ t: c.text, c, i });
      pos = c.index + c.text.length;
    });
    if (pos < text.length) out.push({ t: text.slice(pos) });
    return out;
  });
</script>

{#each segs as s}{#if s.c && s.c.kind === 'url'}<a href={s.c.target} class="lt" onclick={(e) => { e.preventDefault(); openUrl(s.c!.target); }}>{s.t}</a>{:else if s.c && s.i !== undefined && hits[s.i]}<a href={'#'} class="lt" onclick={(e) => { e.preventDefault(); openFileHit(hits[s.i!]); }}>{s.t}</a>{:else}{s.t}{/if}{/each}

<style>
  .lt { color: var(--accent, #3b82f6); text-decoration: underline; cursor: pointer; }
</style>
