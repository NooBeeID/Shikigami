<script lang="ts">
  import { webLogout } from '../../lib/web';
</script>

<h2>Akses web</h2>
<p class="muted">Anda membuka Shikigami lewat browser. Sesi login disimpan di cookie browser ini dan berlaku sampai Anda keluar atau token diganti (<code>shikigamictl web rotate</code>).</p>
<button type="button" onclick={() => void webLogout()}>Keluar dari browser ini</button>

<style>
  h2 { margin: 0 0 8px; }
  .muted { color: var(--fg-muted, #888); line-height: 1.5; }
  button { margin-top: 8px; padding: 6px 12px; border-radius: 6px; border: 1px solid var(--border, #444); background: var(--bg-hover, #333); color: var(--fg, inherit); cursor: pointer; }
  code { font-family: var(--mono, monospace); background: rgba(127, 127, 127, 0.18); padding: 1px 4px; border-radius: 3px; }
</style>
