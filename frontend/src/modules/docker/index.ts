import { registerRailItem } from '../shell/registry';
import { registerPaneKind } from '../layout/registry';
import DockerPanel from './DockerPanel.svelte';
import DockerIcon from './DockerIcon.svelte';
import ContainerPane from './ContainerPane.svelte';

// Slot order rail: agents=0, lark=10, git=20/21, threads=30, grimoire=40, dashboard=50, docker=60.
registerRailItem({ id: 'docker', title: 'Containers', icon: DockerIcon, component: DockerPanel, order: 60 });

registerPaneKind({
  kind: 'docker-container',
  component: ContainerPane,
  titleFor: (leaf) => leaf.title || 'Container',
});
