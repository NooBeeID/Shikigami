<script lang="ts">
  import { VAULT_NAME } from './names';
  import type { VaultEntry } from './client';

  // Overlay saran @Vault/ di atas terminal (hanya tampilan; input ditangani TerminalTab).
  let { items, index, prefix, onpick }: { items: VaultEntry[]; index: number; prefix: string; onpick: (name: string) => void } = $props();
</script>

<div class="tvm" role="listbox" aria-label={VAULT_NAME}>
  <div class="hd">{VAULT_NAME} · @{VAULT_NAME}/{prefix} — ↑↓ pilih, Tab/Enter sisipkan, Esc tutup</div>
  {#each items as v, i (v.id)}
    <div class="it" role="option" tabindex="-1" aria-selected={i === index} class:active={i === index}
         onmousedown={(e) => { e.preventDefault(); onpick(v.name); }}>
      <span class="nm">{v.name}</span>
      <span class="muted">{v.description || v.kind}</span>
    </div>
  {/each}
</div>

<style>
  .tvm { position: absolute; left: 10px; bottom: 10px; z-index: 40; max-width: min(520px, calc(100% - 20px)); min-width: 260px;
    background: #24242a; color: #e6e6ea; border: 1px solid #4a4a55; border-radius: 6px; padding: 4px; font: 13px/1.4 system-ui, sans-serif;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.45); }
  .hd { font-size: 11px; color: #9b9ba6; padding: 2px 6px 4px; }
  .it { display: flex; gap: 8px; padding: 3px 6px; border-radius: 3px; cursor: pointer; }
  .it.active { background: #3a3a46; }
  .nm { font-weight: 600; }
  .muted { color: #9b9ba6; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
