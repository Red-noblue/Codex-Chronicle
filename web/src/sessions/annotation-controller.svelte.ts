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
    draftReady: false,
    conflict: false,
    draftFavorite: false,
    draftTags: [] as string[],
    draftNote: '',
    loading: false,
    saving: false,
    message: '',
    requestVersion: 0
  });
  let draftBase: ConversationAnnotation | null = null;

  function applyDraft(annotation: ConversationAnnotation) {
    draftBase = { ...annotation, tags: [...annotation.tags] };
    state.draftFavorite = annotation.favorite;
    state.draftTags = [...annotation.tags];
    state.draftNote = annotation.note;
    state.draftReady = true;
    state.conflict = false;
  }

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
        const latest = body.items?.[state.draftConversationID];
        if (latest && draftBase && state.draftReady && !state.loading && !state.saving && latest.updated_at !== draftBase.updated_at) {
          const dirty = state.draftFavorite !== draftBase.favorite || state.draftNote !== draftBase.note || JSON.stringify(state.draftTags) !== JSON.stringify(draftBase.tags);
          if (dirty) {
            state.conflict = true;
            state.message = '标注已在其他页面修改。你的草稿已保留，请读取最新标注后再保存。';
          } else {
            applyDraft(latest);
            state.message = '';
          }
        }
      } catch {
        return;
      }
    }
  }

  async function select(conversationID: string | undefined, force = false) {
    const requestVersion = ++state.requestVersion;
    state.draftConversationID = conversationID || '';
    state.draftReady = false;
    state.conflict = false;
    draftBase = null;
    state.draftFavorite = false;
    state.draftTags = [];
    state.draftNote = '';
    state.message = '';
    const root = options.sourceRoot();
    if (state.workspaceRoot !== root) { state.workspaceRoot = root; state.items = {}; }
    if (!conversationID || !root) {
      state.loading = false;
      return;
    }
    const existing = !force && state.items[conversationID];
    if (existing) {
      applyDraft(existing);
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
      applyDraft(body.annotation);
    } catch (error) {
      if (requestVersion === state.requestVersion) state.message = error instanceof Error ? error.message : '读取会话标注失败';
    } finally {
      if (requestVersion === state.requestVersion) state.loading = false;
    }
  }

  async function save(conversationID: string) {
    if (!state.draftReady || state.conflict || state.saving || !conversationID || state.draftConversationID !== conversationID) return;
    const root = options.sourceRoot();
    const requestVersion = state.requestVersion;
    state.saving = true;
    state.message = '';
    try {
      const tags = state.draftTags.map(tag => tag.trim()).filter(Boolean);
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversationID)}/annotation`, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ favorite: state.draftFavorite, tags, note: state.draftNote, expected_updated_at: draftBase?.updated_at || '' })
      });
      const body = await response.json() as { annotation?: ConversationAnnotation; error?: string; code?: string };
      if (root !== options.sourceRoot() || requestVersion !== state.requestVersion) return;
      if (body.code === 'annotation_conflict') state.conflict = true;
      if (!response.ok || !body.annotation) throw new Error(body.error || `保存标注失败（HTTP ${response.status}）`);
      state.items = { ...state.items, [conversationID]: body.annotation };
      applyDraft(body.annotation);
      state.message = '已保存';
      await options.onSaved();
    } catch (error) {
      if (root === options.sourceRoot() && requestVersion === state.requestVersion) state.message = error instanceof Error ? error.message : '保存会话标注失败';
    } finally {
      state.saving = false;
    }
  }

  return { state, loadMany, select, save };
}
