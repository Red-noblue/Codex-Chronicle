// 中文说明：负责会话已保存视图的读取、增删、展示摘要与偏好持久化。
import type { SavedFilter } from './models';
import type { FilterSnapshot } from './view-state';
import { emptySessionFilters } from './view-state';

const preferenceKey = 'codex-chronicle.saved-filters.v1';

export function createSavedFilterController(readPreference: (key: typeof preferenceKey) => string | null, savePreference: (key: typeof preferenceKey, value: string) => Promise<unknown>) {
  const state = $state({ savedFilterName: '', savedFilterStore: {} as Record<string, SavedFilter[]> });

  function load() {
    try {
      const raw = readPreference(preferenceKey);
      if (!raw) return;
      const parsed = JSON.parse(raw) as Record<string, SavedFilter[]>;
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return;
      state.savedFilterStore = Object.fromEntries(Object.entries(parsed).map(([scope, filters]) => [
        scope,
        Array.isArray(filters) ? filters.filter(filter => filter && typeof filter.id === 'string' && typeof filter.name === 'string' && filter.filters).map(filter => ({ ...filter, filters: { ...emptySessionFilters(), ...filter.filters } })) : []
      ]));
    } catch {
      state.savedFilterStore = {};
    }
  }

  function filtersForScope(scope: string) {
    return state.savedFilterStore[scope] ?? [];
  }

  function persist() {
    void savePreference(preferenceKey, JSON.stringify(state.savedFilterStore));
  }

  function describe(filter: SavedFilter) {
    const labels = [
      filter.filters.search.trim() ? `关键词：${filter.filters.search.trim()}` : '',
      filter.filters.status !== '全部状态' ? filter.filters.status : '',
      filter.filters.favorite === 'true' ? '仅收藏' : filter.filters.favorite === 'false' ? '非收藏' : '',
      filter.filters.tag.trim() ? `标签：${filter.filters.tag.trim()}` : '',
      filter.filters.cwd.trim() ? `项目：${filter.filters.cwd.trim()}` : '',
      filter.filters.model.trim() ? `模型：${filter.filters.model.trim()}` : ''
    ].filter(Boolean);
    return labels.length ? labels.slice(0, 2).join(' · ') : '全部对话';
  }

  function save(scope: string, filters: FilterSnapshot) {
    const current = filtersForScope(scope);
    const name = state.savedFilterName.trim() || `筛选 ${current.length + 1}`;
    const next = [{ id: `${Date.now()}-${Math.random().toString(16).slice(2)}`, name, filters }, ...current].slice(0, 20);
    state.savedFilterStore = { ...state.savedFilterStore, [scope]: next };
    state.savedFilterName = '';
    persist();
  }

  function remove(scope: string, filterID: string) {
    state.savedFilterStore = { ...state.savedFilterStore, [scope]: filtersForScope(scope).filter(filter => filter.id !== filterID) };
    persist();
  }

  return { state, load, filtersForScope, describe, save, remove };
}

