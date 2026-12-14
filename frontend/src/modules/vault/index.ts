import { registerRailItem } from '../shell/registry';
import { registerPanel } from '../../lib/registry';
import VaultPanel from './VaultPanel.svelte';
import VaultIcon from './VaultIcon.svelte';
import ApprovalPrompt from './ApprovalPrompt.svelte';
import { VAULT_NAME } from './names';

// Slot order rail: agents=0, lark=10, git=20/21, db=30, threads=30, grimoire=40, dashboard=50, docker=60, vault=70.
registerRailItem({ id: 'vault', title: VAULT_NAME, icon: VaultIcon, component: VaultPanel, order: 70 });
// Dialog persetujuan akses agent harus muncul walau panel Vault tertutup: dipasang di statusbar (selalu dirender).
registerPanel({ id: 'vault-approval', area: 'statusbar', component: ApprovalPrompt, order: 90 });
