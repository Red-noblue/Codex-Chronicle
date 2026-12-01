// 中文说明：读取并保存仅位于 archive.db 的会话收藏、标签和备注，维护当前详情编辑草稿。
import type { ConversationAnnotation } from './models';

export function createConversationAnnotationController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string;
  onSaved: () => Promise<unknown>;
}) {
  const state = $state({
    items: {} as Record<string, ConversationAnnotation>,
    workspaceRoot: '',
    draftConversationID: '',
    draftFavorite: false,
    draftTags: '',
    draftNote: '',
    loading: false,
    saving: false,
    message: '',
    requestVersion: 0
  });

  async function loadMany(ids: string[], root = options.sourceRoot()) {
    const unique = Array.from(new Set(ids)).filter(Boolean);
    if (!root) return;
    if (state.workspaceRoot !== root) { state.workspaceRoot = root; state.items = {}; }
    if (!unique.length) return;
    for (let offset = 0; offset < unique.length; offset += 200) {
      const batch = unique.slice(offset, offset + 200);
      const query = new URLSearchParams({ ids: batch.join(',') });
      try {
        const response = await apiFetch(`/api/v1/conversation-annotations?${query}`);
        const body = await response.json() as { items?: Record<string, ConversationAnnotation>; error?: string };
        if (!response.ok || root !== options.sourceRoot()) return;
        state.items = { ...state.items, ...(body.items ?? {}) };
      } catch {
        return;
      }
    }
  }

  async function select(conversationID: string | undefined) {
    const requestVersion = ++state.requestVersion;
    state.draftConversationID = conversationID || '';
    state.message = '';
    const root = options.sourceRoot();
    if (state.workspaceRoot !== root) { state.workspaceRoot = root; state.items = {}; }
    if (!conversationID || !root) {
      state.draftFavorite = false;
      state.draftTags = '';
      state.draftNote = '';
      state.loading = false;
      return;
    }
    const existing = state.items[conversationID];
    if (existing) {
      state.draftFavorite = existing.favorite;
      state.draftTags = existing.tags.join(', ');
      state.draftNote = existing.note;
      state.loading = false;
      return;
    }
    state.loading = true;
    try {
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversationID)}/annotation`);
      const body = await response.json() as { annotation?: ConversationAnnotation; error?: string };
      if (!response.ok || !body.annotation) throw new Error(body.error || `读取标注失败（HTTP ${response.status}）`);
      if (requestVersion !== state.requestVersion || root !== options.sourceRoot()) return;
      state.items = { ...state.items, [conversationID]: body.annotation };
      state.draftFavorite = body.annotation.favorite;
      state.draftTags = body.annotation.tags.join(', ');
      state.draftNote = body.annotation.note;
    } catch (error) {
      if (requestVersion === state.requestVersion) state.message = error instanceof Error ? error.message : '读取会话标注失败';
    } finally {
      if (requestVersion === state.requestVersion) state.loading = false;
    }
  }

  async function save(conversationID: string) {
    if (state.saving || !conversationID || state.draftConversationID !== conversationID) return;
    const root = options.sourceRoot();
    const requestVersion = state.requestVersion;
    state.saving = true;
    state.message = '';
    try {
      const tags = state.draftTags.split(/[\n,，]/).map(tag => tag.trim()).filter(Boolean);
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversationID)}/annotation`, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ favorite: state.draftFavorite, tags, note: state.draftNote })
      });
      const body = await response.json() as { annotation?: ConversationAnnotation; error?: string };
      if (!response.ok || !body.annotation) throw new Error(body.error || `保存标注失败（HTTP ${response.status}）`);
      if (root !== options.sourceRoot() || requestVersion !== state.requestVersion) return;
      state.items = { ...state.items, [conversationID]: body.annotation };
      state.draftTags = body.annotation.tags.join(', ');
      state.message = '已保存到 archive.db；不会写入 Codex 源目录。';
      await options.onSaved();
    } catch (error) {
      if (root === options.sourceRoot() && requestVersion === state.requestVersion) state.message = error instanceof Error ? error.message : '保存会话标注失败';
    } finally {
      state.saving = false;
    }
  }

  return { state, loadMany, select, save };
}
