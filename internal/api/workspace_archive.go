// 中文说明：为新增工作区补齐独立 archive.db，确保工作区标注能力始终可用。
package api

import (
	"context"
	"path/filepath"
	"strings"

	workspacepkg "codex-chronicle.local/internal/workspace"
)

func (s *Server) addWorkspaceDefinition(ctx context.Context, registry *workspacepkg.Registry, definition workspacepkg.Definition) (workspacepkg.Definition, error) {
	item, err := workspacepkg.Add(ctx, registry, definition)
	if err != nil {
		return workspacepkg.Definition{}, err
	}
	if strings.TrimSpace(item.ArchiveDB) == "" {
		item.ArchiveDB = workspaceArchiveDBPath(s.workspaceStore.Path(), item.ID)
		for index := range registry.Workspaces {
			if registry.Workspaces[index].ID == item.ID {
				registry.Workspaces[index] = item
				break
			}
		}
		if err := workspacepkg.Validate(ctx, registry); err != nil {
			return workspacepkg.Definition{}, err
		}
	}
	return item, nil
}

func workspaceArchiveDBPath(configPath, workspaceID string) string {
	return filepath.Join(filepath.Dir(configPath), "workspaces", workspaceID, "archive.db")
}
