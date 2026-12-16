<script lang="ts">
  import { untrack } from 'svelte';
  import { get } from 'svelte/store';
  import type { Tab } from '../../layout/model';
  import { findTab } from '../../layout/model';
  import { layout } from '../../../lib/stores/layout';
  import { call } from '../../../lib/ipc';
  import { sessionFor } from '../lifecycle';
  import { requestBrowserReload } from '../extensions';
  import { isEmptyProfile, normalizeProfile, profileFromPreset } from './profile';
  import { consoleFor } from './consoleStore';
  import type { EmulationProfile } from './types';

  let { pane, paneId }: { pane: Tab; paneId: string } = $props();

  const tabId = untrack(() => pane.id);
  const sess = sessionFor(tabId);
  const store = consoleFor(tabId);
  const errCount = store.errorCount;
  const open = store.open;

  const TOOLTIP = 'Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi.';

  const currentPreset = $derived(pane.browserConfig?.viewport?.preset as string | undefined);
  const profile = $derived(normalizeProfile(pane.browserConfig?.profile));

  let lastPreset: string | undefined = untrack(() => currentPreset);
  let error = $state('');
  let dprText = $state('');

  $effect(() => {
    dprText = profile.dpr ? String(profile.dpr) : '';
  });

  function latestBrowserConfig() {
    return findTab(get(layout), (t) => t.id === tabId)?.tab.browserConfig;
  }

  function saveProfile(next: EmulationProfile) {
    const bc = { ...(latestBrowserConfig() ?? {}) };
    if (isEmptyProfile(next)) delete bc.profile;
    else bc.profile = next;
    layout.updateTab(paneId, tabId, { browserConfig: bc });
  }

  async function applyAndReload(next: EmulationProfile) {
    error = '';
    saveProfile(next);
    const s = get(sess);
    if (s) {
      try {
        await call('browser.profile.set', { sessionId: s.sessionId, ...next });
      } catch (e) {
        error = 'Gagal menerapkan profil: ' + (e instanceof Error ? e.message : String(e));
      }
    }
    requestBrowserReload(tabId);
  }

  $effect(() => {
    const p = currentPreset;
    untrack(() => {
      if (p === lastPreset) return;
      lastPreset = p;
      void applyAndReload(profileFromPreset(p));
    });
  });

  function onTouch(e: Event) {
    const checked = (e.currentTarget as HTMLInputElement).checked;
    const next: EmulationProfile = { ...profile };
    if (checked) next.touch = true;
    else delete next.touch;
    void applyAndReload(next);
  }

  function onDprChange() {
    const text = dprText.trim();
    const next: EmulationProfile = { ...profile };
    if (text === '') {
      delete next.dpr;
    } else {
      const n = Number(text);
      if (!Number.isFinite(n) || n <= 0 || n > 5) {
        error = 'DPR harus lebih dari 0 dan paling besar 5.';
        dprText = profile.dpr ? String(profile.dpr) : '';
        return;
      }
      next.dpr = n;
    }
    void applyAndReload(next);
  }
</script>

<span class="wrap">
  <label class="ctl" title="Emulasi touch">
    <input type="checkbox" checked={!!profile.touch} onchange={onTouch} />
    Touch
  </label>
  <input
    class="dpr"
    type="number"
    min="0.5"
    max="5"
    step="0.25"
    placeholder="DPR"
    aria-label="Device pixel ratio"
    bind:value={dprText}
    onchange={onDprChange}
  />
  <button class="ctl" aria-pressed={$open} onclick={() => open.update((v) => !v)} title="Tampilkan/sembunyikan console">
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
      <path d="M2 3h12v10H2z" /><path d="M4.5 6l2 2-2 2M8 10h3" />
    </svg>
    Console
    {#if $errCount > 0}<span class="badge">{$errCount > 99 ? '99+' : $errCount}</span>{/if}
  </button>
  <svg class="info" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" role="img" aria-label={TOOLTIP}>
    <title>{TOOLTIP}</title>
    <circle cx="8" cy="8" r="6.5" /><path d="M8 7v4M8 5v.01" />
  </svg>
  {#if error}<span class="err" role="alert" title={error}>{error}</span>{/if}
</span>

<style>
  .wrap { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--fg, #ddd); }
  .ctl {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 22px;
    padding: 0 6px;
    border: 1px solid var(--border, #333);
    background: var(--bg-elev, #222);
    color: var(--fg, #ddd);
    border-radius: 4px;
    font-size: 12px;
    cursor: pointer;
  }
  .ctl[aria-pressed='true'] { background: var(--bg-hover, #2a2a2a); }
  .dpr {
    width: 56px;
    height: 22px;
    box-sizing: border-box;
    border: 1px solid var(--border, #333);
    background: var(--bg-elev, #222);
    color: var(--fg, #ddd);
    border-radius: 4px;
    font-size: 12px;
  }
  .badge { background: #d33; color: #fff; border-radius: 8px; padding: 0 5px; font-size: 10px; line-height: 14px; }
  .info { color: var(--fg-muted, #999); cursor: help; }
  .err { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: #e06c75; font-size: 11px; }
</style>
