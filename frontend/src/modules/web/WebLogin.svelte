<script lang="ts">
  import { webLogin } from '../../lib/web';

  let token = $state('');
  let busy = $state(false);
  let error = $state('');

  async function submit(e: Event) {
    e.preventDefault();
    if (!token.trim() || busy) return;
    busy = true;
    error = '';
    try {
      await webLogin(token.trim());
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
      busy = false;
    }
  }
</script>

<div class="wrap">
  <form class="card" onsubmit={submit}>
    <h1>Shikigami</h1>
    <p class="hint">Masukkan token akses. Ambil di komputer ini dengan <code>shikigamictl web token</code>.</p>
    <label for="tok">Token</label>
    <input id="tok" type="password" autocomplete="current-password" autocapitalize="off" spellcheck="false" bind:value={token} placeholder="token akses" />
    {#if error}<div class="err" role="alert">{error}</div>{/if}
    <button type="submit" disabled={busy || !token.trim()}>{busy ? 'Memeriksa…' : 'Masuk'}</button>
    <p class="warn">Token setara akses shell di komputer ini. Jangan dibagikan.</p>
  </form>
</div>

<style>
  .wrap { height: 100%; display: flex; align-items: center; justify-content: center; padding: 16px; }
  .card {
    width: min(400px, 100%); display: flex; flex-direction: column; gap: 10px; padding: 24px;
    background: var(--bg-elev, #24242a); border: 1px solid var(--border, #444); border-radius: 10px;
  }
  h1 { margin: 0 0 2px; font-size: 20px; }
  .hint, .warn { margin: 0; color: var(--fg-muted, #888); font-size: 13px; line-height: 1.45; }
  label { font-size: 13px; color: var(--fg-muted, #888); }
  input {
    padding: 9px 10px; border-radius: 6px; border: 1px solid var(--border, #444);
    background: var(--bg, #1b1b20); color: var(--fg, inherit); font-size: 15px;
  }
  input:focus { outline: 2px solid var(--accent, #5b94ff); outline-offset: -1px; }
  button {
    padding: 9px 12px; border-radius: 6px; border: none; background: var(--accent, #5b94ff);
    color: #fff; font-size: 14px; cursor: pointer;
  }
  button:disabled { opacity: 0.5; cursor: default; }
  .err { color: var(--danger, #ff6b81); font-size: 13px; }
  code { font-family: var(--mono, monospace); background: rgba(127, 127, 127, 0.18); padding: 1px 4px; border-radius: 3px; }
</style>
