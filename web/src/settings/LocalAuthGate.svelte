<!-- 中文说明：本地访问绑定与登录界面，调用认证控制器执行原有确认流程。 -->
<script lang="ts">
  import type { AuthController } from './auth-controller.svelte';
  export let controller: AuthController;
  $: state = controller.state;
</script>

{#if state.authRequired}
  <main class="auth-gate">
    <section class="auth-card">
      <div class="brand-mark auth-brand">CC</div>
      <div class="eyebrow">Codex Chronicle</div>
      <h1>需要验证本地访问</h1>
      <p class="auth-note">daemon 已启用远程访问保护。会话令牌只保存在当前浏览器会话中。</p>
      <label>设备名称<input bind:value={state.authDevice} maxlength="128" autocomplete="off" placeholder="例如：我的 Mac 浏览器" /></label>
      {#if !state.authBound}
        <form class="auth-form" on:submit|preventDefault={controller.bindRemote}>
          <label>一次性绑定码<input bind:value={state.authCode} required autocomplete="one-time-code" placeholder="输入 daemon 启动日志中的绑定码" /></label>
          <label>本地账户密码<input bind:value={state.authPassword} required type="password" autocomplete="new-password" placeholder="设置后可用于后续登录" /></label>
          <button class="auth-primary" type="submit" disabled={state.authLoading || !state.authCode.trim() || !state.authPassword}>{state.authLoading ? '绑定中…' : '绑定此设备'}</button>
        </form>
        {#if controller.bindingExpired()}<button class="auth-secondary" type="button" on:click={controller.reissueBinding} disabled={state.authLoading}>重新生成绑定码</button>{/if}
      {:else}
        <form class="auth-form" on:submit|preventDefault={controller.loginRemote}>
          <label>本地账户密码<input bind:value={state.authPassword} required type="password" autocomplete="current-password" placeholder="输入绑定时设置的密码" /></label>
          <button class="auth-primary" type="submit" disabled={state.authLoading || !state.authPassword}>{state.authLoading ? '登录中…' : '登录'}</button>
        </form>
      {/if}
      {#if state.authMessage}<div class="auth-message" role="alert">{state.authMessage}</div>{/if}
      <small class="auth-help">绑定成功后，后续可使用本地账户密码获取新的会话令牌。</small>
    </section>
  </main>
{/if}
