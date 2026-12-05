# Active Project in Files

## Intent

Make the active project unmistakable when a workspace contains several projects. The active project determines the file tree and the default project for a new session.

## Design

The Files tab shows one tree for the active project. A compact panel below lists the other projects in the current workspace and the existing Open Folder action. Selecting a project in that panel makes it active and replaces the tree. Opening a file still selects its owning project. Adding a project selects it.

The active project choice is remembered per workspace across workspace switches and app restarts. If the saved project is removed, use the workspace's first project. With no projects, show the existing empty state. Sessions remain grouped by project in the Agent sidebar.

## Approaches

- **Selected: single active tree plus project switcher.** Matches the proposed layout and keeps the current workspace model.
- Keep every tree and add an active badge. This leaves the multi-project tree busy and does not give the active project a clear primary area.
- Create a separate project tab. This would add navigation and state beyond the requested Files panel.

## Constraints

Use the existing `activeProjectId` store. Persist the UI choice locally by workspace ID. Keep the existing file tree behavior and workspace scope.
