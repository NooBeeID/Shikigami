<script lang="ts">
  import { connections, connectionsError, loadConnections, startConnections } from './store';
  import { KIND_LABEL, KIND_SHORT, deleteConnection, errMsg, testStored, type DbConn } from './client';
  import { rootNodes, openQuery, type TNode } from './tree';
  import TreeNode from './TreeNode.svelte';
  import ConnectionForm from './ConnectionForm.svelte';

  startConnections();

  let form = $state<{ open: boolean; editing: DbConn | null }>({ open: false, editing: null });
  let confirmDel = $state<DbConn | null>(null);
  let deleting = $state(false);
  let panelError = $state<string | null>(null);

  // Status per koneksi: pohon yang dibuka, hasil load, dan hasil uji cepat.
  interface Slot { open: boolean; loading: boolean; err: string | null; nodes: TNode[] | null; test?: string }
  let slots = $state<Record<string, Slot>>({});
  const slot = (id: string): Slot => slots[id] ?? { open: false, loading: false, err: null, nodes: null };

  async function toggle(c: DbConn) {
    const s = slot(c.id);
    slots[c.id] = { ...s, open: !s.open };
    if (!s.open && s.nodes === null) await load(c);
  }

  async function load(c: DbConn) {
    slots[c.id] = { ...slot(c.id), open: true, loading: true, err: null };
    try {
      const nodes = await rootNodes(c);
      slots[c.id] = { ...slot(c.id), loading: false, nodes };
    } catch (e) {
      slots[c.id] = { ...slot(c.id), loading: false, err: errMsg(e), nodes: null };
    }
  }

  async function quickTest(c: DbConn) {
    slots[c.id] = { ...slot(c.id), test: 'Menguji...' };
    try {
      const r = await testStored(c.id);
      slots[c.id] = { ...slot(c.id), test: r.ok ? `OK: ${r.info ?? r.message} (${r.latencyMs} ms)` : `Gagal: ${r.message}` };
    } catch (e) {
      slots[c.id] = { ...slot(c.id), test: `Gagal: ${errMsg(e)}` };
    }
  }

  async function doDelete() {
    if (!confirmDel || deleting) return;
    deleting = true;
    try {
      await deleteConnection(confirmDel.id);
      delete slots[confirmDel.id];
      await loadConnections();
    } catch (e) {
      panelError = errMsg(e);
    } finally {
      deleting = false;
      confirmDel = null;
    }
  }

  function reload() {
    slots = {};
    void loadConnections();
  }
</script>

<section class="db sb-panel" aria-label="Database">
  <div class="sb-head">
    <span class="sb-title">Database</span>
    <span class="sb-actions">
      <button class="sb-icon" type="button" title="Segarkan" aria-label="Segarkan" onclick={reload}>&#8635;</button>
      <button class="sb-icon" type="button" title="Koneksi baru" aria-label="Koneksi baru" onclick={() => (form = { open: true, editing: null })}>+</button>
    </span>
  </div>
  <div class="sb-scroll">
    {#if $connectionsError}
      <div class="sb-err" role="alert">{$connectionsError}</div>
    {/if}
    {#if panelError}
      <div class="sb-err" role="alert">{panelError}</div>
    {/if}
    {#if $connections.length === 0 && !$connectionsError}
      <p class="sb-empty">Belum ada koneksi. Tambahkan PostgreSQL, MySQL, MongoDB, atau Redis.</p>
      <div class="empty-act"><button type="button" class="sb-btn primary" onclick={() => (form = { open: true, editing: null })}>Koneksi baru</button></div>
    {/if}
    {#each $connections as c (c.id)}
      {@const s = slot(c.id)}
      <div class="conn">
        <div class="head">
          <button type="button" class="chev" aria-label={s.open ? 'Ciutkan' : 'Buka'} aria-expanded={s.open} onclick={() => toggle(c)}>{s.open ? '▾' : '▸'}</button>
          <button type="button" class="name" onclick={() => toggle(c)} title={`${KIND_LABEL[c.kind]} · ${c.hasUri ? 'URI' : (c.host ?? '') + ':' + (c.port ?? '')}${c.readOnly ? ' · read-only' : ' · BISA MENULIS'}`}>
            <span class="kind" data-kind={c.kind}>{KIND_SHORT[c.kind]}</span>
            <span class="txt">{c.name}</span>
            {#if !c.readOnly}<span class="rw" title="Read-only mati">RW</span>{/if}
          </button>
          <span class="acts">
            <button type="button" class="mini" title={c.kind === 'redis' ? 'Buka konsol' : 'Buka editor query'} aria-label="Buka editor query" onclick={() => openQuery(c)}>&#9654;</button>
            <button type="button" class="mini" title="Uji koneksi" aria-label="Uji koneksi" onclick={() => quickTest(c)}>&#10003;</button>
            <button type="button" class="mini" title="Ubah" aria-label="Ubah" onclick={() => (form = { open: true, editing: c })}>&#9998;</button>
            <button type="button" class="mini danger" title="Hapus" aria-label="Hapus" onclick={() => (confirmDel = c)}>&#10005;</button>
          </span>
        </div>
        {#if s.test}<div class="test" class:bad={s.test.startsWith('Gagal')} role="status">{s.test}</div>{/if}
        {#if s.open}
          {#if s.loading}
            <div class="info">Memuat...</div>
          {:else if s.err}
            <div class="info error" role="alert">{s.err} <button type="button" class="link" onclick={() => load(c)}>Coba lagi</button></div>
          {:else if s.nodes}
            {#each s.nodes as n (n.id)}
              <TreeNode conn={c} node={n} depth={1} />
            {:else}
              <div class="info">(kosong)</div>
            {/each}
          {/if}
        {/if}
      </div>
    {/each}
  </div>
</section>

<ConnectionForm open={form.open} editing={form.editing} onclose={() => (form = { open: false, editing: null })} />

{#if confirmDel}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="ov" onpointerdown={(e) => { if (e.target === e.currentTarget) confirmDel = null; }} onkeydown={(e) => { if (e.key === 'Escape') confirmDel = null; }}>
    <div class="confirm" role="alertdialog" aria-modal="true" aria-label="Hapus koneksi" tabindex="-1">
      <p>Hapus koneksi <b>{confirmDel.name}</b>? Password tersimpan dan riwayat query koneksi ini ikut dihapus. Database aslinya tidak disentuh.</p>
      <div class="row">
        <button type="button" onclick={() => (confirmDel = null)}>Batal</button>
        <button type="button" class="danger" disabled={deleting} onclick={doDelete}>{deleting ? 'Menghapus...' : 'Hapus'}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .db { color: var(--fg); }
  .empty-act { padding: 0 12px; }
  .conn { margin-bottom: 2px; }
  .head { display: flex; align-items: center; gap: 2px; min-height: 28px; border-radius: 6px; padding-right: 4px; }
  .head:hover { background: var(--bg-hover); }
  .chev { flex: none; width: 18px; padding: 0; border: 0; background: transparent; color: var(--fg-muted); font-size: 10px; }
  .chev:hover:not(:disabled) { background: transparent; }
  .name { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; padding: 3px 0; border: 0; background: transparent; text-align: left; font-size: 13px; font-weight: 500; }
  .name:hover:not(:disabled) { background: transparent; }
  .txt { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .kind { flex: none; font-size: 9.5px; font-weight: 700; letter-spacing: 0.03em; padding: 0 5px; line-height: 15px; border-radius: 3px; color: #fff; background: var(--fg-muted); }
  .kind[data-kind='postgres'] { background: #336791; }
  .kind[data-kind='mysql'] { background: #00758f; }
  .kind[data-kind='sqlserver'] { background: #a4373a; }
  .kind[data-kind='mariadb'] { background: #1f6f8b; }
  .kind[data-kind='tidb'] { background: #dc150b; }
  .kind[data-kind='cockroachdb'] { background: #6933ff; }
  .kind[data-kind='sqlite'] { background: #3b7aa8; }
  .kind[data-kind='oracle'] { background: #c74634; }
  .kind[data-kind='mongodb'] { background: #3f8f4e; }
  .kind[data-kind='redis'] { background: #c0392b; }
  .rw { flex: none; font-size: 9.5px; font-weight: 700; padding: 0 4px; line-height: 14px; border-radius: 3px; color: var(--danger); border: 1px solid var(--danger); }
  .acts { display: none; gap: 1px; }
  .head:hover .acts, .head:focus-within .acts { display: inline-flex; }
  .mini { width: 22px; height: 22px; padding: 0; display: inline-grid; place-items: center; font-size: 11px; border: 0; background: transparent; color: var(--fg-muted); border-radius: 4px; }
  .mini:hover:not(:disabled) { background: var(--bg-hover); color: var(--fg); }
  .mini.danger:hover:not(:disabled) { color: var(--danger); }
  .test { font-size: 11.5px; padding: 2px 8px 4px 24px; color: var(--ok); word-break: break-word; }
  .test.bad { color: var(--danger); }
  .info { font-size: 12px; color: var(--fg-muted); padding: 3px 6px 3px 24px; }
  .info.error { color: var(--danger); }
  .link { border: 0; background: transparent; padding: 0; color: var(--accent); text-decoration: underline; font-size: 12px; }
  .ov { position: fixed; inset: 0; z-index: 2000; background: rgba(0, 0, 0, 0.5); display: flex; align-items: center; justify-content: center; }
  .confirm { width: min(420px, calc(100vw - 32px)); padding: 16px; display: flex; flex-direction: column; gap: 12px; background: var(--bg-elev); border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5); outline: none; }
  .confirm p { margin: 0; font-size: 13.5px; }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
  .danger { color: var(--danger); border-color: var(--danger); }
  @media (hover: none) { .acts { display: inline-flex; } }
</style>
