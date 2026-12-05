<script lang="ts">
  import {
    formatTime, isSecretEnv, type Detail, type Stats,
  } from './client';

  let { detail, stats }: { detail: Detail; stats: Stats | null } = $props();

  let reveal = $state(false);
  let cmdOpen = $state(false);
  let copied = $state(false);

  let labels = $derived(Object.entries(detail.labels).sort(([a], [b]) => a.localeCompare(b)));
  let hasSecret = $derived(detail.env.some(isSecretEnv));
  let shortId = $derived(detail.id.slice(0, 12));

  function envPair(e: string): [string, string] {
    const i = e.indexOf('=');
    if (i < 0) return [e, ''];
    const k = e.slice(0, i);
    const v = e.slice(i + 1);
    return [k, !reveal && isSecretEnv(e) ? '••••••••' : v];
  }
  function portText(p: Detail['ports'][number]): string {
    if (!p.hostPort) return p.container;
    const ip = !p.hostIp || p.hostIp === '0.0.0.0' || p.hostIp === '::' ? '' : p.hostIp + ':';
    return `${ip}${p.hostPort} → ${p.container}`;
  }
  async function copyId() {
    try {
      await navigator.clipboard.writeText(detail.id);
      copied = true;
      setTimeout(() => (copied = false), 1200);
    } catch { /* clipboard tidak tersedia */ }
  }

  // "16.87MiB / 15.39GiB" -> pakai pemakaian sebagai nilai utama, batas sebagai keterangan.
  let mem = $derived.by(() => {
    if (!stats) return null;
    const [used, limit] = stats.memUsage.split(' / ');
    const limited = detail.memoryLimit > 0;
    return { used: used ?? stats.memUsage, sub: `${stats.memPerc}${limit ? ` dari ${limit}` : ''}${limited ? ' (dibatasi)' : ''}` };
  });
  let cpuSub = $derived(detail.nanoCpus > 0 ? `batas ${(detail.nanoCpus / 1e9).toFixed(2)} CPU` : '');

  // Hanya tampil bila ada yang perlu diperhatikan.
  let notes = $derived.by(() => {
    const n: { text: string; bad?: boolean }[] = [];
    if (detail.stateError) n.push({ text: detail.stateError, bad: true });
    if (detail.oomKilled) n.push({ text: 'Dihentikan karena kehabisan memori (OOM)', bad: true });
    if (detail.health) n.push({ text: `Health: ${detail.health}`, bad: detail.health === 'unhealthy' });
    if (!detail.running && detail.finishedAt) {
      n.push({ text: `Berhenti ${formatTime(detail.finishedAt)} · exit ${detail.exitCode}`, bad: detail.exitCode !== 0 });
    }
    if (detail.restartCount > 0) n.push({ text: `Sudah restart ${detail.restartCount}x` });
    return n;
  });
</script>

<div class="dv">
  {#if notes.length}
    <div class="notes">
      {#each notes as n, i (i)}<span class="note" class:bad={n.bad}>{n.text}</span>{/each}
    </div>
  {/if}

  {#if stats}
    <div class="tiles">
      <div class="tile"><span class="k">CPU</span><span class="v">{stats.cpu}</span>{#if cpuSub}<span class="s">{cpuSub}</span>{/if}</div>
      <div class="tile"><span class="k">Memori</span><span class="v">{mem?.used}</span><span class="s">{mem?.sub}</span></div>
      <div class="tile"><span class="k">Network I/O</span><span class="v small">{stats.netIo}</span></div>
      <div class="tile"><span class="k">Disk I/O</span><span class="v small">{stats.blockIo}</span></div>
    </div>
  {:else if detail.running}
    <p class="muted">Memuat pemakaian resource…</p>
  {/if}

  <dl class="info">
    <dt>ID</dt>
    <dd>
      <button type="button" class="id" title="Salin ID lengkap" onclick={copyId}>{shortId}</button>
      {#if copied}<span class="ok">tersalin</span>{/if}
    </dd>

    {#if detail.command}
      <dt>Command</dt>
      <dd>
        <button type="button" class="cmd" class:open={cmdOpen} title={detail.command} onclick={() => (cmdOpen = !cmdOpen)}>{detail.command}</button>
      </dd>
    {/if}

    {#if detail.ports.length}
      <dt>Port</dt>
      <dd class="chips">
        {#each detail.ports as p, i (i)}<span class="chip" class:dim={!p.hostPort}>{portText(p)}</span>{/each}
      </dd>
    {/if}

    <dt>Dibuat</dt>
    <dd>{formatTime(detail.created)}{#if detail.restartPolicy && detail.restartPolicy !== 'no'} · restart: {detail.restartPolicy}{/if}</dd>
  </dl>

  {#if detail.mounts.length}
    <details>
      <summary>Mount / volume <span class="n">{detail.mounts.length}</span></summary>
      <ul>
        {#each detail.mounts as m, i (i)}
          <li>
            <span class="mono">{m.name || m.source}</span>
            <span class="arrow">→</span>
            <span class="mono">{m.destination}</span>
            <span class="tag">{m.type}{m.rw ? '' : ' · ro'}</span>
          </li>
        {/each}
      </ul>
    </details>
  {/if}

  {#if detail.networks.length}
    <details>
      <summary>Network <span class="n">{detail.networks.length}</span></summary>
      <ul>
        {#each detail.networks as n (n.name)}
          <li>
            <span class="mono">{n.name}</span>
            {#if n.ip}<span class="tag">{n.ip}</span>{/if}
            {#if n.gateway}<span class="tag">gw {n.gateway}</span>{/if}
            {#if n.aliases?.length}<span class="tag">{n.aliases.join(', ')}</span>{/if}
          </li>
        {/each}
      </ul>
    </details>
  {/if}

  {#if detail.env.length}
    <details>
      <summary>
        Environment <span class="n">{detail.env.length}</span>
        {#if hasSecret}
          <button type="button" class="lnk" onclick={(e) => { e.preventDefault(); reveal = !reveal; }}>{reveal ? 'sembunyikan rahasia' : 'tampilkan rahasia'}</button>
        {/if}
      </summary>
      <ul class="kv">
        {#each detail.env as e, i (i)}
          {@const [k, v] = envPair(e)}
          <li><span class="key">{k}</span><span class="val">{v}</span></li>
        {/each}
      </ul>
    </details>
  {/if}

  {#if labels.length}
    <details>
      <summary>Label <span class="n">{labels.length}</span></summary>
      <ul class="kv">
        {#each labels as [k, v] (k)}<li><span class="key">{k}</span><span class="val">{v}</span></li>{/each}
      </ul>
    </details>
  {/if}
</div>

<style>
  .dv { padding: 12px 14px 18px; overflow: auto; flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 14px; font-size: 13px; }
  .muted { margin: 0; color: var(--fg-muted, #888); font-size: 12.5px; }
  .mono, .id, .cmd, .chip, .key, .val { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; }

  .notes { display: flex; flex-wrap: wrap; gap: 6px; }
  .note { padding: 2px 8px; border-radius: 10px; border: 1px solid var(--border, #333); color: var(--fg-muted, #aaa); font-size: 12px; }
  .note.bad { color: var(--danger, #e49a9a); border-color: color-mix(in srgb, var(--danger, #e49a9a) 45%, var(--border, #333)); }

  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 8px; }
  .tile { display: flex; flex-direction: column; gap: 2px; padding: 8px 10px; border: 1px solid var(--border, #333); border-radius: 6px; background: var(--bg-elev, #222); min-width: 0; }
  .tile .k { font-size: 11px; color: var(--fg-muted, #888); }
  .tile .v { font-size: 18px; font-weight: 600; line-height: 1.2; overflow-wrap: anywhere; }
  .tile .v.small { font-size: 13px; font-weight: 500; padding-top: 4px; }
  .tile .s { font-size: 11px; color: var(--fg-muted, #888); }

  .info { margin: 0; display: grid; grid-template-columns: max-content 1fr; gap: 6px 14px; align-items: baseline; }
  dt { color: var(--fg-muted, #888); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .id, .cmd { background: none; border: 0; padding: 0; color: var(--fg, #ddd); cursor: pointer; text-align: left; }
  .id:hover { text-decoration: underline dotted; }
  .cmd { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cmd.open { white-space: pre-wrap; overflow-wrap: anywhere; }
  .ok { margin-left: 8px; font-size: 11.5px; color: var(--ok, #5cb85c); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chip { padding: 1px 8px; border-radius: 4px; border: 1px solid var(--border, #333); background: var(--bg-elev, #222); }
  .chip.dim { color: var(--fg-muted, #888); }

  details { border-top: 1px solid var(--border, #333); padding-top: 8px; }
  summary { cursor: pointer; list-style: none; display: flex; align-items: center; gap: 8px; color: var(--fg-muted, #aaa); font-size: 12px; font-weight: 600; text-transform: uppercase; letter-spacing: .06em; user-select: none; }
  summary::-webkit-details-marker { display: none; }
  summary::before { content: '▸'; display: inline-block; width: 10px; transition: transform .12s; }
  details[open] > summary::before { transform: rotate(90deg); }
  summary:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: 2px; }
  .n { font-weight: 500; font-size: 11px; padding: 0 6px; border-radius: 8px; background: var(--bg-hover, #2c2c2c); color: var(--fg-muted, #aaa); letter-spacing: 0; }
  details ul { margin: 8px 0 2px 18px; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 4px; }
  li { overflow-wrap: anywhere; display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 8px; }
  .arrow { color: var(--fg-muted, #888); }
  .tag { font-size: 11px; padding: 0 6px; border-radius: 4px; background: var(--bg-hover, #2c2c2c); color: var(--fg-muted, #aaa); }
  .kv li { display: grid; grid-template-columns: minmax(90px, 30%) 1fr; gap: 10px; }
  .key { color: var(--fg-muted, #999); overflow-wrap: anywhere; }
  .val { overflow-wrap: anywhere; }
  .lnk { background: none; border: 0; color: var(--accent, #6aa8e8); cursor: pointer; font-size: 11.5px; padding: 0; text-transform: none; letter-spacing: 0; font-weight: 400; }
  .lnk:focus-visible { outline: 2px solid var(--accent, #6aa8e8); }
  @media (max-width: 520px) {
    .info { grid-template-columns: 1fr; gap: 2px; }
    dt { margin-top: 6px; }
    .kv li { grid-template-columns: 1fr; gap: 0; }
  }
</style>
