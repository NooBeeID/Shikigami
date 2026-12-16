import { registerRailItem } from '../shell/registry';
import VaultPanel from './VaultPanel.svelte';
import VaultIcon from './VaultIcon.svelte';
import { VAULT_NAME } from './names';

// Slot order rail: agents=0, lark=10, git=20/21, db=30, threads=30, grimoire=40, dashboard=50, docker=60, vault=70.
registerRailItem({ id: 'vault', title: VAULT_NAME, icon: VaultIcon, component: VaultPanel, order: 70 });
// Dialog persetujuan akses agent (ApprovalPrompt) dipasang langsung di App.svelte: area 'statusbar' tidak dirender shell v2.
