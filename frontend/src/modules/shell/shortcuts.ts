import { onMenuEvent } from '../appmenu';
import { isMac, matchMod } from '../../lib/platform';
import { isWeb } from '../../lib/ipc';
import { get } from 'svelte/store';
import { toggleLeft, toggleRight } from '../../lib/stores/shell';
import { activeProjectId, presets, PRESET_SHORTCUT_MAX } from '../../lib/stores';
import { createAndOpenPreset, createAndOpenSession, openFolder } from './helpers';
import { openNewSessionPicker } from './picker';

const DEDUPE_MS = 250;

function isBlockedTarget(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null;
  if (!el || !el.tagName) return false;
  const tag = el.tagName;
  if (tag === 'TEXTAREA') return !el.classList.contains('xterm-helper-textarea');
  return tag === 'INPUT' || tag === 'SELECT';
}

export function installShellShortcuts(): () => void {
  const last = { left: -Infinity, right: -Infinity };
  const fire = (side: 'left' | 'right') => {
    const now = performance.now();
    if (now - last[side] < DEDUPE_MS) return;
    last[side] = now;
    if (side === 'left') toggleLeft();
    else toggleRight();
  };

  const offLeft = onMenuEvent('menu:toggle-sidebar-left', () => fire('left'));
  const offRight = onMenuEvent('menu:toggle-sidebar-right', () => fire('right'));

  const onKey = (e: KeyboardEvent) => {
    const left = matchMod(e, 'KeyB');
    const right = matchMod(e, 'KeyB', 'alt');
    if (!left && !right) return;
    if (isBlockedTarget(e.target)) return;
    e.preventDefault();
    e.stopPropagation();
    fire(right ? 'right' : 'left');
  };
  window.addEventListener('keydown', onKey, true);

  // ⌘T (Windows: Ctrl+Shift+T) = popup pilihan sesi; ⇧⌘T (Ctrl+Shift+Alt+T) = sesi shell baru langsung.
  let newInflight = false;
  const onNewSession = (e: KeyboardEvent) => {
    // Browser merebut Ctrl+T / Ctrl+Shift+T. Di web tambah Alt+T (picker), Alt+Shift+T (shell langsung),
    // dan Ctrl+` (picker); dicocokkan lewat e.code agar tak terpengaruh karakter Alt/Option di macOS.
    const webAlt = isWeb && e.code === 'KeyT' && e.altKey && !e.ctrlKey && !e.metaKey;
    const webTick = isWeb && e.code === 'Backquote' && e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey;
    const picker = matchMod(e, 'KeyT') || (webAlt && !e.shiftKey) || webTick;
    const direct = matchMod(e, 'KeyT', isMac ? 'shift' : 'alt') || (webAlt && e.shiftKey);
    if (!picker && !direct) return;
    if (isBlockedTarget(e.target)) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.repeat || newInflight) return;
    const projectId = get(activeProjectId);
    if (!projectId) {
      openFolder();
      return;
    }
    if (picker) {
      openNewSessionPicker();
      return;
    }
    newInflight = true;
    createAndOpenSession('shell', projectId)
      .catch((err) => console.error('[shell] gagal membuat sesi baru:', err))
      .finally(() => { newInflight = false; });
  };
  window.addEventListener('keydown', onNewSession, true);

  // ⌥⌘1..9 (Windows: Ctrl+Shift+Alt+1..9) = sesi baru dari launch preset ke-n, urut seperti di Settings.
  let presetInflight = false;
  const onPreset = (e: KeyboardEvent) => {
    const m = /^Digit([1-9])$/.exec(e.code);
    if (!m || !matchMod(e, e.code, 'alt')) return;
    const preset = get(presets)[Number(m[1]) - 1];
    if (Number(m[1]) > PRESET_SHORTCUT_MAX || !preset) return;
    if (isBlockedTarget(e.target)) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.repeat || presetInflight) return;
    const projectId = get(activeProjectId);
    if (!projectId) {
      openFolder();
      return;
    }
    presetInflight = true;
    createAndOpenPreset(preset.id, projectId)
      .catch((err) => console.error('[shell] gagal membuat sesi dari preset:', err))
      .finally(() => { presetInflight = false; });
  };
  window.addEventListener('keydown', onPreset, true);

  return () => {
    window.removeEventListener('keydown', onPreset, true);
    window.removeEventListener('keydown', onNewSession, true);
    offLeft();
    offRight();
    window.removeEventListener('keydown', onKey, true);
  };
}
