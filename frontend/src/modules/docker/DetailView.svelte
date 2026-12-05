<script lang="ts">
  import {
    formatBytes, formatTime, isSecretEnv, type Detail, type Stats,
  } from './client';

  let { detail, stats }: { detail: Detail; stats: Stats | null } = $props();

  let reveal = $state(false);
  let labels = $derived(Object.entries(detail.labels).sort(([a], [b]) => a.localeCompare(b)));
  let hasSecret = $derived(detail.env.some(isSecretEnv));

  function envLine(e: string): string {
    if (reveal || !isSecretEnv(e)) return e;
    const i = e.indexOf('=');
    return i < 0 ? e : e.slice(0, i + 1) + '••••••••';
  }
  function hostPort(p: Detail['ports'][number]): string {
    if (!p.hostPort) return p.container + ' (tidak dipublikasikan)';
    const ip = !p.hostIp || p.hostIp === '0.0.0.0' || p.hostIp === '::' ? '' : p.hostIp + ':';
    return `${ip}${p.hostPort} → ${p.container}`;
  }
  let cpuLimit = $derived(detail.nanoCpus > 0 ? (detail.nanoCpus / 1e9).toFixed(2) + ' CPU' : 'tanpa batas');
  let memLimit = $derived(detail.memoryLimit > 0 ? formatBytes(detail.memoryLimit) : 'tanpa batas');
</script>

<div class="dv">
  <section>
    <h3>Umum</h3>
    <dl>
      <dt>ID</dt><dd class="mono">{detail.id}</dd>
      <dt>Image</dt><dd class="mono">{detail.image}</dd>
      <dt>Command</dt><dd class="mono">{detail.command || '-'}</dd>
      <dt>Status</dt>
      <dd>
        {detail.state}{#if detail.health} ({detail.health}){/if}
        {#if detail.running && detail.startedAt}· mulai {formatTime(detail.startedAt)}{/if}
        {#if !detail.running && detail.finishedAt}· berhenti {formatTime(detail.finishedAt)} (exit {detail.exitCode}){/if}
        {#if detail.oomKilled}· dihentikan karena kehabisan memori (OOM){/if}
      </dd>
      {#if detail.stateError}<dt>Galat</dt><dd class="bad">{detail.stateError}</dd>{/if}
      <dt>Dibuat</dt><dd>{formatTime(detail.created)}</dd>
      <dt>Restart policy</dt><dd>{detail.restartPolicy}{#if detail.restartCount > 0} · sudah restart {detail.restartCount}x{/if}</dd>
      {#if detail.platform}<dt>Platform</dt><dd>{detail.platform}</dd>{/if}
    </dl>
  </section>

  <section>
    <h3>Resource</h3>
    <dl>
      {#if stats}
        <dt>CPU</dt><dd>{stats.cpu}</dd>
        <dt>Memori</dt><dd>{stats.memUsage} ({stats.memPerc})</dd>
        <dt>Network I/O</dt><dd>{stats.netIo}</dd>
        <dt>Block I/O</dt><dd>{stats.blockIo}</dd>
        <dt>PID</dt><dd>{stats.pids}</dd>
      {:else}
        <dt>Pemakaian</dt><dd class="muted">{detail.running ? 'Memuat...' : 'Hanya tersedia untuk container yang berjalan'}</dd>
      {/if}
      <dt>Batas CPU</dt><dd>{cpuLimit}</dd>
      <dt>Batas memori</dt><dd>{memLimit}</dd>
    </dl>
  </section>

  <section>
    <h3>Port ({detail.ports.length})</h3>
    {#if detail.ports.length === 0}<p class="muted">Tidak ada port.</p>{/if}
    <ul>{#each detail.ports as p, i (i)}<li class="mono">{hostPort(p)}</li>{/each}</ul>
  </section>

  <section>
    <h3>Mount / volume ({detail.mounts.length})</h3>
    {#if detail.mounts.length === 0}<p class="muted">Tidak ada mount.</p>{/if}
    <ul>
      {#each detail.mounts as m, i (i)}
        <li class="mono">{m.type}: {m.name ? m.name + ' ' : ''}{m.source} → {m.destination} {m.rw ? '(rw)' : '(ro)'}</li>
      {/each}
    </ul>
  </section>

  <section>
    <h3>Network ({detail.networks.length})</h3>
    {#if detail.networks.length === 0}<p class="muted">Tidak ada network.</p>{/if}
    <ul>
      {#each detail.networks as n (n.name)}
        <li class="mono">{n.name}{#if n.ip} · {n.ip}{/if}{#if n.gateway} · gw {n.gateway}{/if}{#if n.aliases?.length} · {n.aliases.join(', ')}{/if}</li>
      {/each}
    </ul>
  </section>

  <section>
    <h3>
      Environment ({detail.env.length})
      {#if hasSecret}<button type="button" class="lnk" onclick={() => (reveal = !reveal)}>{reveal ? 'Sembunyikan nilai rahasia' : 'Tampilkan nilai rahasia'}</button>{/if}
    </h3>
    {#if detail.env.length === 0}<p class="muted">Tidak ada variabel.</p>{/if}
    <ul>{#each detail.env as e, i (i)}<li class="mono">{envLine(e)}</li>{/each}</ul>
  </section>

  <section>
    <h3>Label ({labels.length})</h3>
    {#if labels.length === 0}<p class="muted">Tidak ada label.</p>{/if}
    <ul>{#each labels as [k, v] (k)}<li class="mono">{k}={v}</li>{/each}</ul>
  </section>
</div>

<style>
  .dv { padding: 8px 12px 16px; overflow: auto; flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 14px; }
  h3 {
    margin: 0 0 4px; font-size: 11px; font-weight: 600; letter-spacing: .09em; text-transform: uppercase;
    color: var(--fg-muted, #888); display: flex; align-items: center; gap: 10px;
  }
  dl { margin: 0; display: grid; grid-template-columns: max-content 1fr; gap: 3px 12px; font-size: 13px; }
  dt { color: var(--fg-muted, #888); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 2px; font-size: 12.5px; }
  li { overflow-wrap: anywhere; }
  .mono { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; }
  .muted { margin: 0; color: var(--fg-muted, #888); font-size: 12.5px; }
  .bad { color: var(--danger, #e49a9a); }
  .lnk { background: none; border: 0; color: var(--accent, #6aa8e8); cursor: pointer; font-size: 11.5px; padding: 0; text-transform: none; letter-spacing: 0; }
  .lnk:focus-visible { outline: 2px solid var(--accent, #6aa8e8); }
  @media (max-width: 520px) { dl { grid-template-columns: 1fr; } dt { margin-top: 4px; } }
</style>
