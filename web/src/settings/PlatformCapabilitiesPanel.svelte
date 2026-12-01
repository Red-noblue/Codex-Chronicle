<!-- 中文说明：展示当前平台能力及仅供参考的只读探针状态。 -->
<script lang="ts">
  import { ChevronRight } from '@lucide/svelte';
  import SettingsPanel from './SettingsPanel.svelte';
  export let visibleIDs: string[];
  export let platformCapabilities: { os: string; architecture: string; capabilities: Array<{ id: string; name: string; status: string; reason: string }> } | null;
  export let platformCapabilitiesLoading: boolean;
  export let platformCapabilitiesMessage: string;
  export let platformCapabilityLabels: Record<string,string>;
  export let onRefresh: () => Promise<unknown>;
</script>

      {#if visibleIDs.includes('platform')}
        <SettingsPanel id="platform">
      <div class="platform-capabilities-panel">
        <details class="system-environment-details">
          <summary><span>{platformCapabilities ? `${({ darwin: 'macOS', windows: 'Windows', linux: 'Linux' } as Record<string, string>)[platformCapabilities.os] || platformCapabilities.os} · ${platformCapabilities.architecture}` : '运行环境检测'}<small>查看功能支持与限制</small></span><ChevronRight size={16} aria-hidden="true" /></summary>
          <div class="system-environment-content">
        <div class="recovery-heading"><div class="section-label">平台能力边界</div><button class="recovery-refresh" on:click={onRefresh} disabled={platformCapabilitiesLoading}>{platformCapabilitiesLoading ? '读取中…' : '重新读取'}</button></div>
        {#if platformCapabilities}
          <div class="stat-line"><span>运行时</span><strong>{platformCapabilities.os} / {platformCapabilities.architecture}</strong></div>
          <div class="platform-capability-list">
            {#each platformCapabilities.capabilities as capability (capability.id)}
              <div class="platform-capability-row">
                <div><strong>{capability.name}</strong><span>{capability.id}</span></div>
                <span class={`status-pill ${capability.status === 'available' ? 'stable' : capability.status === 'unavailable' ? 'unsupported' : 'active_writing'}`}>{platformCapabilityLabels[capability.status] || capability.status}</span>
                <small>{capability.reason}</small>
              </div>
            {/each}
          </div>
          <small class="copy-note">以上均为只读探针；有限或未实测能力会让稳定副本和生命周期操作保持保守阻断。</small>
        {:else if platformCapabilitiesLoading}
          <div class="empty-note compact-note">正在读取本机平台能力…</div>
        {:else}
          <div class="github-note">{platformCapabilitiesMessage || '平台能力尚未读取'}</div>
        {/if}
          </div>
        </details>
      </div>

        </SettingsPanel>
      {/if}

