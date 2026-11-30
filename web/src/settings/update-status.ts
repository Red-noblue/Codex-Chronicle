// 中文说明：只整理更新首页的状态文案与提示级别，不改变下载、安装、回退或后台调度规则。
type UpdateSource = {
  recovery_required?: boolean;
  online_configured?: boolean;
  state?: { last_status?: string };
  automatic?: {
    mode?: string;
    enabled?: boolean;
    phase?: string;
    download_paused?: boolean;
    manual_plan_id?: string;
  };
  download?: unknown;
};

type UpdateContext = {
  checking?: boolean;
  checkFailed?: boolean;
  blocked?: boolean;
  restartRequired?: boolean;
  prepared?: boolean;
  localPlan?: boolean;
  check?: { available: boolean; updates_paused?: boolean } | null;
};

export function describeUpdate(status: UpdateSource, context: UpdateContext = {}) {
  const state = status.automatic;
  const phase = state?.phase;
  const mode = state?.mode || (state?.enabled === false ? 'manual' : 'automatic');
  const view = (title: string, description: string, tone: 'neutral' | 'success' | 'warning' = 'neutral', busy = false) => ({ title, description, tone, busy });

  if (status.recovery_required) return view('更新需要处理', '检测到未完成的更新。请先查看诊断信息，再继续安装。', 'warning');
  if (context.blocked) return view('暂时无法安装更新', '安全检查未通过，当前版本可以继续使用。', 'warning');
  if (context.restartRequired) return view('更新已安装，等待重启', '重新启动后，新版本才会生效。正在运行的任务会先正常完成。');
  if (phase === 'activating' || phase === 'restart_pending') return view('正在完成更新', '请稍候，应用会在当前任务完成后重新启动。', 'neutral', true);
  if (state?.download_paused) return view('更新下载已暂停', '可续传的数据已保留，继续下载后会接着完成。');
  if (status.download || phase === 'downloading' || phase === 'download_queued') return view('正在下载更新', '下载在后台进行，关闭网页不会中断。', 'neutral', true);
  if (context.prepared || context.localPlan) {
    const automatic = mode === 'automatic' && !state?.manual_plan_id && !context.localPlan;
    return view('更新已准备好', automatic ? '也可以现在安装；关闭网页且任务空闲后会自动更新。' : '安装包已下载并通过检查，安装时间由你决定。', 'success');
  }
  if (context.checking || phase === 'checking') return view('正在检查更新', '正在连接更新来源，请稍候。', 'neutral', true);
  if (context.checkFailed) return view('未能检查更新', '请检查网络或下载代理，再重试。', 'warning');
  if (context.check?.updates_paused || phase === 'paused') return view('在线更新暂缓', '发布方已暂停推荐新版本，当前版本可以继续使用。');
  if (phase === 'failed') return view('更新未完成', '可以重试；仍有问题时，可导出诊断帮助排查。', 'warning');
  if (phase === 'blocked_version') return view('已跳过不可用的更新', '该版本未通过检查，将等待新的可用版本。', 'warning');
  if (context.check?.available || phase === 'available') return view('有新版本可用', '下载并检查安装包后，再进行安装。', 'success');
  if (status.state?.last_status === 'startup_rolled_back') return view('已恢复到之前的版本', '新版本启动未成功，已恢复更新前的数据库和设置。', 'warning');
  if (status.state?.last_status === 'update_postponed') return view('本次更新已暂缓', '应用继续使用当前版本，条件恢复后可再次尝试。');
  if (phase === 'up_to_date' || context.check) return view('当前没有可用更新', '当前版本可以继续使用。', 'success');
  if (!status.online_configured) return view('使用离线安装包更新', '当前未配置在线来源，可展开“离线安装”导入安装包。');
  if (mode === 'manual') return view('已设为手动更新', '点击“检查更新”时才会连接更新来源。');
  return view('等待检查更新', mode === 'notify' ? '发现新版本时会提醒你。' : '应用会在后台检查新版本。');
}
