import { registerRailItem } from '../shell/registry';
import { registerPaneKind } from '../layout/registry';
import DbPanel from './DbPanel.svelte';
import DbIcon from './DbIcon.svelte';
import DbPane from './DbPane.svelte';

registerRailItem({
  id: 'db',
  title: 'Database',
  icon: DbIcon,
  component: DbPanel,
  order: 30,
});

registerPaneKind({
  kind: 'db',
  component: DbPane,
  titleFor: (leaf) => leaf.title || 'Database',
});
