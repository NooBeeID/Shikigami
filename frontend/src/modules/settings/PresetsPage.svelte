<script lang="ts">
  import { presets, loadPresets, upsertPreset, deletePreset, PRESET_SHORTCUT_MAX } from '../../lib/stores';
  import type { Preset, PresetProvider } from '../../lib/stores';
  import { hint } from '../../lib/platform';
  import Modal from './Modal.svelte';

  const PROVIDER_LABEL: Record<PresetProvider, string> = { claude: 'Claude Code', codex: 'Codex', shell: 'Shell' };
  const DEFAULT_BIN: Record<PresetProvider, string> = { claude: 'claude', codex: 'codex', shell: 'shell bawaan' };

  let pageError = $state<string | null>(null);
  let dialog = $state<{ open: boolean; preset: Preset | null }>({ open: false, preset: null });
  let confirmDel = $state<Preset | null>(null);
  let deleting = $state(false);

  // form
  let name = $state('');
  let provider = $state<PresetProvider>('claude');
  let command = $state('');
  let envText = $state('');
  let saving = $state(false);
  let formError = $state<string | null>(null);

  $effect(() => {
    void loadPresets().catch((e) => (pageError = e instanceof Error ? e.message : String(e)));
  });

  function openForm(p: Preset | null) {
    name = p?.name ?? '';
    provider = p?.provider ?? 'claude';
    command = p?.command ?? '';
    envText = p?.env ? Object.entries(p.env).map(([k, v]) => `${k}=${v}`).join('\n') : '';
    formError = null;
    dialog = { open: true, preset: p };
  }

  function parseEnv(text: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const raw of text.split(/\r?\n/)) {
      const line = raw.trim();
      if (!line) continue;
      const i = line.indexOf('=');
      if (i <= 0) throw new Error(`Baris env harus berbentuk KEY=VALUE: "${line}"`);
      out[line.slice(0, i).trim()] = line.slice(i + 1);
    }
    return out;
  }

  const canSave = $derived(name.trim() !== '' && !saving);

  async function submit(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    saving = true;
    formError = null;
    try {
      await upsertPreset({
        id: dialog.preset?.id,
        name: name.trim(),
        provider,
        command: command.trim(),
        env: parseEnv(envText),
      });
      await loadPresets();
      dialog = { open: false, preset: null };
    } catch (err) {
      formError = err instanceof Error ? err.message : String(err);
    } finally {
      saving = false;
    }
  }

  async function doDelete() {
    if (!confirmDel || deleting) return;
    deleting = true;
    try {
      await deletePreset(confirmDel.id);
      await loadPresets();
      confirmDel = null;
    } catch (err) {
      pageError = err instanceof Error ? err.message : String(err);
      confirmDel = null;
    } finally {
      deleting = false;
    }
  }

  function shortcut(i: number): string {
    return i < PRESET_SHORTCUT_MAX ? hint(`⌥⌘${i + 1}`, `Ctrl+Shift+Alt+${i + 1}`) : '';
  }
</script>

<div class="page">
  <div class="head">
    <h2>Launch Preset</h2>
    <button type="button" onclick={() => openForm(null)}>Preset baru</button>
  </div>
  <p class="muted">
    Preset menjalankan Claude, Codex, atau shell dengan perintah sendiri, misalnya
    <code>claude-ac --dangerously-skip-permissions</code>. Integrasi (status, MCP, hooks) mengikuti jenis dasar.
    Flag izin bawaan Claude/Codex selalu ditambahkan otomatis. Tiap preset muncul di <b>Sesi baru</b>, dan
    {hint('⌥⌘1–9', 'Ctrl+Shift+Alt+1–9')} membuka preset ke-1 sampai ke-9 langsung.
  </p>
  {#if pageError}<div class="error" role="alert">{pageError}</div>{/if}

  {#if $presets.length === 0}
    <p class="muted">Belum ada preset.</p>
  {:else}
    <ul>
      {#each $presets as p, i (p.id)}
        <li>
          <div class="info">
            <div class="line">
              <span class="name">{p.name}</span>
              <span class="badge">{PROVIDER_LABEL[p.provider]}</span>
              {#if shortcut(i)}<kbd>{shortcut(i)}</kbd>{/if}
            </div>
            <code class="cmd">{p.command || DEFAULT_BIN[p.provider]}</code>
            {#if p.env && Object.keys(p.env).length}
              <span class="muted small">env: {Object.keys(p.env).join(', ')}</span>
            {/if}
          </div>
          <div class="row-actions">
            <button type="button" onclick={() => openForm(p)}>Ubah</button>
            <button type="button" onclick={() => (confirmDel = p)}>Hapus</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<Modal open={dialog.open} onclose={() => (dialog = { open: false, preset: null })} title={dialog.preset ? 'Ubah preset' : 'Preset baru'}>
  <form class="form" onsubmit={submit}>
    <label for="preset-name">Nama</label>
    <input id="preset-name" type="text" autocomplete="off" placeholder="Claude Kantor" bind:value={name} />

    <label for="preset-provider">Jenis dasar</label>
    <select id="preset-provider" bind:value={provider}>
      <option value="claude">Claude Code</option>
      <option value="codex">Codex</option>
      <option value="shell">Shell</option>
    </select>

    <label for="preset-command">Perintah</label>
    <input
      id="preset-command"
      type="text"
      autocomplete="off"
      spellcheck="false"
      placeholder={`${DEFAULT_BIN[provider]} (kosong = bawaan)`}
      bind:value={command}
    />
    <div class="muted small">Binary dan argumen, mis. <code>claude-ac --dangerously-skip-permissions</code>. Gunakan tanda kutip untuk argumen berspasi.</div>

    <label for="preset-env">Env (opsional, satu per baris)</label>
    <textarea id="preset-env" rows="3" spellcheck="false" placeholder="CLAUDE_CONFIG_DIR=C:\Users\saya\.claude-ac" bind:value={envText}></textarea>

    {#if formError}<div class="error" role="alert">{formError}</div>{/if}
    <div class="actions">
      <button type="button" onclick={() => (dialog = { open: false, preset: null })}>Batal</button>
      <button type="submit" disabled={!canSave}>{saving ? 'Menyimpan...' : 'Simpan'}</button>
    </div>
  </form>
</Modal>

<Modal open={confirmDel !== null} onclose={() => (confirmDel = null)} title="Hapus preset">
  <div class="form">
    <p>Hapus preset "{confirmDel?.name}"? Sesi yang sedang berjalan tidak terpengaruh.</p>
    <div class="actions">
      <button type="button" onclick={() => (confirmDel = null)}>Batal</button>
      <button type="button" disabled={deleting} onclick={doDelete}>{deleting ? 'Memproses...' : 'Hapus'}</button>
    </div>
  </div>
</Modal>

<style>
  .page { padding: 12px 16px; display: flex; flex-direction: column; gap: 12px; height: 100%; overflow: auto; box-sizing: border-box; }
  h2 { margin: 0; font-size: 18px; color: var(--fg, #ddd); }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .muted { margin: 0; color: var(--fg-muted, #888); font-size: 15px; line-height: 1.5; }
  .small { font-size: 13px; }
  code, kbd { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 13px; }
  kbd { color: var(--fg-muted, #888); border: 1px solid var(--border, #333); border-radius: 4px; padding: 1px 6px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 12px; border: 1px solid var(--border, #333); background: var(--bg-elev, #222); border-radius: 6px; }
  .info { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .line { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .name { color: var(--fg, #ddd); font-size: 16px; font-weight: 600; }
  .badge { font-size: 13px; padding: 2px 8px; border-radius: 10px; border: 1px solid var(--border, #333); color: var(--fg-muted, #888); }
  .cmd { color: var(--fg-muted, #aaa); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .row-actions, .actions { display: flex; align-items: center; gap: 8px; }
  .actions { justify-content: flex-end; margin-top: 4px; }
  .error { color: #e49a9a; font-size: 15px; }
  .form { display: flex; flex-direction: column; gap: 8px; padding: 16px; overflow: auto; max-height: 100%; box-sizing: border-box; color: var(--fg, #ddd); }
  label { font-size: 14px; color: var(--fg-muted, #888); }
  input[type='text'], select, textarea { background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 4px; padding: 6px 8px; font-size: 15px; font-family: inherit; }
  textarea { resize: vertical; font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 13px; }
  button { background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 4px; padding: 4px 12px; font-size: 15px; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--bg-hover, #2c2c2c); }
  button:disabled { opacity: 0.6; cursor: default; }
  button:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible { outline: 2px solid var(--fg-muted, #888); outline-offset: 2px; }
</style>
