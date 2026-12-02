// 中文说明：验证客户端配置格式保留命令、中文及 Windows 路径，不增加端口、凭据或自动放行设置。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadSourceModule } from './source-module.mjs';
const { formatMCPConfiguration } = await loadSourceModule('../src/settings/mcp-config.ts');
const server = { command: 'C:\\Program Files\\Codex Chronicle\\chronicle.exe', args: ['mcp', '--scan-root', 'C:\\用户\\中文 目录', '--archive-db', 'C:\\数据\\archive.db', '--workspace-id', 'workspace-a'] };
const config = { mcpServers: { 'chronicle-workspace-a': server } };

test('Codex 配置使用 TOML 表，字符串转义保留路径和参数', () => {
  const text = formatMCPConfiguration(config, 'codex');
  assert.ok(text.startsWith('[mcp_servers."chronicle-workspace-a"]\n'));
  assert.ok(text.includes('command = ' + JSON.stringify(server.command)));
  for (const arg of server.args) assert.ok(text.includes(JSON.stringify(arg)));
  assert.doesNotMatch(text, /approval|bearer|--address|--allow-remote/);
});
test('OpenCode V2 的 servers 层与 command 数组正确，通用格式保持原有结构', () => {
  const value = JSON.parse(formatMCPConfiguration(config, 'opencode'));
  assert.deepEqual(value.mcp.servers['chronicle-workspace-a'], { type: 'local', command: [server.command, ...server.args] });
  assert.deepEqual(JSON.parse(formatMCPConfiguration(config, 'json')), config);
});
