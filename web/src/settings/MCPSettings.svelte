<!-- 中文说明：为当前工作区生成本机只读 MCP 配置，提供显式就绪检查与不含会话正文的诊断下载。 -->
<script lang="ts">
  import { onDestroy, tick } from 'svelte';
  import { Copy, Download, RefreshCw } from '@lucide/svelte';
  import SettingsPanel from './SettingsPanel.svelte';
  import { formatMCPConfiguration, mcpConfigFormats, type MCPConfigFormat, type MCPConfiguration } from './mcp-config';
  export let request: typeof fetch;
  export let scope = '';
  type Configuration = { configured: boolean; workspace_id: string; workspace_name: string; root: string; archive_db: string; config: MCPConfiguration };
  type Check = { ready: boolean; checked_at: string; server_version: string; protocols: string[]; tools: string[]; error?: string; error_code?: string; duration_ms: number; search_acceleration: boolean };
  let configuration: Configuration | null = null;
  let check: Check | null = null;
  let loading = false;
  let checking = false;
  let preparing = false;
  let downloading = false;
  let message = '';
  let error = '';
  let configOpen = false;
  let configFormat: MCPConfigFormat = 'codex';
  let configText: HTMLTextAreaElement;
  let loadedScope: string | undefined;
  let generation = 0;
  $: configJSON = configuration ? formatMCPConfiguration(configuration.config, configFormat) : '';
  $: if (scope !== loadedScope) { loadedScope = scope; void load(); }
  onDestroy(() => { generation += 1; });

  async function load() {
    const token = ++generation;
    configuration = null; check = null; message = ''; error = ''; configOpen = false;
    loading = true; checking = false; preparing = false; downloading = false;
    try {
      const response = await request('/api/v1/integrations/mcp');
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || '无法读取 MCP 配置');
      if (token === generation) configuration = body;
    } catch (cause) { if (token === generation) error = cause instanceof Error ? cause.message : '无法读取 MCP 配置'; }
    finally { if (token === generation) loading = false; }
  }
  async function copy() {
    try { await navigator.clipboard.writeText(configJSON); message = '配置已复制，请粘贴到同一设备上的 AI 客户端。'; }
    catch { configOpen = true; await tick(); configText?.focus(); configText?.select(); message = '请手动复制已选中的配置。'; }
  }
  async function runCheck() {
    const token = generation; checking = true; error = ''; message = '';
    try {
      const response = await request('/api/v1/integrations/mcp/check', { method: 'POST' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'MCP 检查失败');
      if (token === generation) check = body;
    } catch (cause) { if (token === generation) error = cause instanceof Error ? cause.message : 'MCP 检查失败'; }
    finally { if (token === generation) checking = false; }
  }
  async function prepare() {
    const token = generation; preparing = true; error = ''; message = '';
    try {
      const response = await request('/api/v1/catalog/sync', { method: 'POST' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || '准备工作区索引失败');
      if (token === generation) await runCheck();
    } catch (cause) { if (token === generation) error = cause instanceof Error ? cause.message : '准备工作区索引失败'; }
    finally { if (token === generation) preparing = false; }
  }
  async function diagnostics() {
    const token = generation; downloading = true; error = '';
    try {
      const response = await request('/api/v1/integrations/mcp/diagnostics');
      if (!response.ok) { const body = await response.json(); throw new Error(body.error || '无法导出 MCP 诊断'); }
      const blob = await response.blob();
      if (token !== generation) return;
      const url = URL.createObjectURL(blob), anchor = document.createElement('a');
      anchor.href = url; anchor.download = 'Codex-Chronicle-MCP-diagnostics.json';
      document.body.append(anchor); anchor.click(); anchor.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      message = 'MCP 诊断已下载，不含会话正文和访问凭据。';
    } catch (cause) { if (token === generation) error = cause instanceof Error ? cause.message : '无法导出 MCP 诊断'; }
    finally { if (token === generation) downloading = false; }
  }
</script>

<SettingsPanel id="mcp" helpText="MCP 允许 AI 客户端搜索和阅读本工作区，提供搜索、分段阅读、项目和统计四类只读工具。通过标准输入输出连接，不增加端口。配置中的程序和数据路径属于服务所在设备；就绪检查验证协议和索引，不代表外部客户端已经连接。">
  <div class="mcp-integration">
    <div class="mcp-status" role="status"><span class:ready={check?.ready} class:failed={check && !check.ready} class="status-dot"></span><strong>{checking ? '正在检查…' : check?.ready ? '服务就绪' : check ? '暂未就绪' : '尚未检查'}</strong><span>{check ? new Date(check.checked_at).toLocaleString('zh-CN', { hour12: false }) : '绑定当前工作区 · 只读'}</span></div>
    {#if loading}<p role="status">正在读取配置…</p>
    {:else if configuration}
      <dl><div><dt>工作区</dt><dd>{configuration.workspace_name || configuration.workspace_id}</dd></div><div><dt>读取目录</dt><dd title={configuration.root}>{configuration.root}</dd></div></dl>
      <div class="mcp-config-formats" role="group" aria-label="MCP 配置格式"><span>配置格式</span>{#each mcpConfigFormats as format}<button type="button" aria-pressed={configFormat === format.value} on:click={() => { configFormat = format.value; message = ''; }}>{format.label}</button>{/each}</div>
      <div class="mcp-actions">
        <button type="button" class="secondary-button" disabled={!configuration.configured} on:click={copy}><Copy aria-hidden="true" />复制配置</button>
        <button type="button" class="secondary-button" disabled={checking || preparing || !configuration.configured} on:click={runCheck}><RefreshCw aria-hidden="true" />{checking ? '检查中…' : '检查就绪'}</button>
        <button type="button" class="secondary-button" disabled={downloading} on:click={diagnostics}><Download aria-hidden="true" />{downloading ? '导出中…' : '导出诊断'}</button>
      </div>
      {#if !configuration.configured}<p class="mcp-error">此工作区还没有独立索引库，请先在会话库完成扫描。</p>{/if}
      {#if check?.ready}<p class="mcp-detail">{check.tools.length} 个只读工具已验证 · {check.search_acceleration ? '已有搜索加速' : '按需读取原文'}。外部客户端需粘贴配置后连接。</p>
      {:else if check?.error_code === 'WORKSPACE_NOT_READY'}<p class="mcp-detail">工作区还未准备 MCP 所需的派生索引。准备过程只更新 Chronicle 索引，不修改原始会话。</p><div><button type="button" class="secondary-button" disabled={preparing || checking} on:click={prepare}>{preparing ? '准备中…' : '准备索引'}</button></div>
      {:else if check}<p class="mcp-error" role="alert">{check.error || '检查未通过，请导出诊断查看原因。'}</p>{/if}
      <details bind:open={configOpen}><summary>查看配置</summary><p class="mcp-detail">{configFormat === 'codex' ? '将以下 TOML 片段合并到 Codex 的 config.toml。' : configFormat === 'opencode' ? '将以下 mcp.servers 片段合并到 OpenCode V2 配置。' : '用于支持 mcpServers 的 JSON 配置客户端。'} 请保留客户端原有内容。</p><label><span class="sr-only">当前工作区 MCP 配置</span><textarea readonly bind:this={configText} value={configJSON} rows="9" aria-label="当前工作区 MCP 配置"></textarea></label></details>
    {/if}
    {#if error}<p class="mcp-error" role="alert">{error}</p>{#if !configuration}<div><button type="button" class="secondary-button" disabled={loading} on:click={load}>重新读取</button></div>{/if}{/if}
    {#if message}<p class="mcp-detail" role="status">{message}</p>{/if}
  </div>
</SettingsPanel>

<style>
  .mcp-integration { display: grid; gap: 12px; min-width: 0; }
  .mcp-status,.mcp-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .mcp-status > span:last-child,.mcp-detail { color: var(--text-muted); font-size: var(--font-caption); }
  .mcp-status .status-dot { background: var(--text-muted); }.mcp-status .ready { background: var(--success, #23865b); }.mcp-status .failed { background: var(--warning, #a16a12); }
  .mcp-config-formats { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }.mcp-config-formats > span { margin-right: 8px; color: var(--text-muted); font-size: var(--font-caption); }.mcp-config-formats button { padding: 5px 8px; border: 1px solid transparent; border-radius: var(--radius-control); background: transparent; color: var(--text-secondary); font: inherit; font-size: var(--font-caption); cursor: pointer; }.mcp-config-formats [aria-pressed="true"] { border-color: var(--border); background: var(--bg-selected); color: var(--accent); }
  .mcp-integration dl { display: grid; gap: 8px; margin: 0; font-size: var(--font-ui); }.mcp-integration dl div { display: grid; grid-template-columns: 64px minmax(0, 1fr); gap: 12px; }.mcp-integration dt { color: var(--text-muted); }.mcp-integration dd { min-width: 0; margin: 0; overflow-wrap: anywhere; }
  .mcp-actions button { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }.mcp-actions :global(svg) { width: 15px; height: 15px; }
  .mcp-integration p { margin: 0; line-height: 1.6; }.mcp-error { color: var(--danger, #b84444); font-size: var(--font-ui); }
  .mcp-integration summary { color: var(--text-secondary); font-size: var(--font-caption); cursor: pointer; }.mcp-integration textarea { box-sizing: border-box; width: 100%; margin-top: 8px; padding: 10px; resize: vertical; border: 1px solid var(--border); border-radius: var(--radius-control); background: var(--bg-subtle); color: var(--text-primary); font: 12px/1.6 ui-monospace, monospace; }
</style>
