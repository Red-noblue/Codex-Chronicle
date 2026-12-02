// 中文说明：把同一组本机命令转换为客户端实际需要的配置格式，不写入客户端配置或改变工具审批策略。
export type MCPConfigFormat = 'codex' | 'opencode' | 'json';
export type MCPConfiguration = { mcpServers: Record<string, { command: string; args: string[] }> };
export const mcpConfigFormats: Array<{ value: MCPConfigFormat; label: string }> = [
  { value: 'codex', label: 'Codex CLI' },
  { value: 'opencode', label: 'OpenCode V2' },
  { value: 'json', label: '通用 JSON' }
];
export function formatMCPConfiguration(config: MCPConfiguration, format: MCPConfigFormat): string {
  if (format === 'codex') {
    return Object.entries(config.mcpServers).map(([name, server]) => [
      `[mcp_servers.${JSON.stringify(name)}]`,
      `command = ${JSON.stringify(server.command)}`,
      'args = [', ...server.args.map(arg => `  ${JSON.stringify(arg)},`), ']'
    ].join('\n')).join('\n\n');
  }
  if (format === 'opencode') {
    const servers = Object.fromEntries(Object.entries(config.mcpServers).map(([name, server]) => [name, { type: 'local', command: [server.command, ...server.args] }]));
    return JSON.stringify({ mcp: { servers } }, null, 2);
  }
  return JSON.stringify(config, null, 2);
}
