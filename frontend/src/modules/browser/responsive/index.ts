import ResponsiveToolbar from './ResponsiveToolbar.svelte';
import ViewportFrame from './ViewportFrame.svelte';
import { registerToolbarExtra, registerViewportWrapper } from '../extensions';

export { ResponsiveToolbar, ViewportFrame };
export * from './presets';
export * from './model';

let unregister: (() => void) | null = null;

/** Mendaftarkan toolbar dan viewport wrapper ke BrowserTab. Idempoten. Dipanggil oleh langkah Wiring, bukan di sini. */
export function registerResponsive(): void {
  if (unregister) return;
  const offToolbar = registerToolbarExtra(ResponsiveToolbar);
  const offFrame = registerViewportWrapper(ViewportFrame);
  unregister = () => {
    offToolbar();
    offFrame();
  };
}
