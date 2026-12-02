// 中文说明：标签候选与提交共用大小写去重规则，支持已有标签复用及键盘创建。
export type TagOption = { name: string; count: number };
export const tagKey = (tag: string) => tag.trim().toLowerCase();
export function commitTag(query: string, options: TagOption[], selected: string[], allowCreate = true): string[] {
  const trimmed = query.trim();
  if (!trimmed) return selected;
  const existing = options.find(option => tagKey(option.name) === tagKey(trimmed));
  if (!existing && !allowCreate) return selected;
  const name = existing?.name ?? trimmed;
  if ([...name].length > 40 || /[\u0000-\u001f\u007f-\u009f]/u.test(name)) throw new Error('标签最多 40 个字符，且不能含控制字符');
  if (selected.some(tag => tagKey(tag) === tagKey(name))) return selected;
  if (selected.length >= 20) throw new Error('每个会话最多添加 20 个标签');
  return [...selected, name];
}
