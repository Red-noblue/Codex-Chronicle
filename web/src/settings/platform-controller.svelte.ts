// 中文说明：管理平台能力、回收站路径与目的地确认，保留执行前的工作区校验。
import type { TrashDetection, PlatformCapabilitiesResponse, OperationOptions } from '../sessions/models';
import type { OperationDestinations } from '../sessions/destinations';
import { destinationsReady } from '../sessions/destinations';

export function createPlatformController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string;
  effectiveOperationOptions: () => OperationOptions;
  invalidateOperationPreview: () => void;
  invalidateBatchOperationPreview: () => void;
}) {
  const state = $state({
    trashDetection: (null) as TrashDetection | null,
    trashDetectionLoading: false,
    trashDetectionMessage: '',
    trashCustomPath: '',
    trashSettingsLoading: false,
    trashSettingsMessage: '',
    trashSettingsError: false,
    destinationOpen: false,
    destinationBusy: false,
    destinationMessage: '',
    destinationStatus: (null) as OperationDestinations | null,
    destinationNeedsArchive: false,
    destinationNeedsTrash: true,
    platformCapabilities: (null) as PlatformCapabilitiesResponse['platform'] | null,
    platformCapabilitiesLoading: false,
    platformCapabilitiesMessage: '',
  });

  async function loadTrashDetection() {
    state.trashDetectionLoading = true;
    state.trashDetectionMessage = '';
    try {
      const response = await apiFetch('/api/v1/platform/trash');
      const body = (await response.json()) as { trash?: TrashDetection; settings?: { custom_path?: string }; error?: string };
      if (!response.ok || !body.trash) throw new Error(body.error || `读取回收站探测失败（HTTP ${response.status}）`);
      state.trashDetection = body.trash;
      state.trashCustomPath = body.settings?.custom_path || '';
      state.trashSettingsMessage = '';
      state.trashSettingsError = false;
    } catch (error) {
      state.trashDetection = null;
      state.trashDetectionMessage = error instanceof Error ? error.message : '无法读取回收站探测结果';
    } finally {
      state.trashDetectionLoading = false;
    }
  }

  async function loadPlatformCapabilities() {
    state.platformCapabilitiesLoading = true;
    state.platformCapabilitiesMessage = '';
    try {
      const response = await apiFetch('/api/v1/platform/capabilities');
      const body = (await response.json()) as Partial<PlatformCapabilitiesResponse> & { error?: string };
      if (!response.ok || !body.platform) throw new Error(body.error || `读取平台能力失败（HTTP ${response.status}）`);
      state.platformCapabilities = body.platform;
    } catch (error) {
      state.platformCapabilities = null;
      state.platformCapabilitiesMessage = error instanceof Error ? error.message : '无法读取平台能力';
    } finally {
      state.platformCapabilitiesLoading = false;
    }
  }

  async function saveTrashSettings(customPath = state.trashCustomPath) {
    state.trashSettingsLoading = true;
    state.trashSettingsMessage = '';
    try {
      const response = await apiFetch('/api/v1/platform/trash/settings', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ custom_path: customPath.trim() })
      });
      const body = (await response.json()) as { trash?: TrashDetection; settings?: { custom_path?: string }; error?: string };
      if (!response.ok || !body.trash) throw new Error(body.error || `保存回收站设置失败（HTTP ${response.status}）`);
      state.trashDetection = body.trash;
      state.trashCustomPath = body.settings?.custom_path || '';
      state.trashSettingsMessage = state.trashDetection.configured ? '自定义回收站路径已保存' : '已恢复系统默认回收站路径';
      state.trashSettingsError = false;
    } catch (error) {
      state.trashSettingsMessage = error instanceof Error ? error.message : '无法保存回收站设置';
      state.trashSettingsError = true;
    } finally {
      state.trashSettingsLoading = false;
    }
  }

  async function readOperationDestinations() {
    const root = options.sourceRoot();
    const response = await apiFetch('/api/v1/operations/destinations');
    const body = await response.json() as OperationDestinations & { error?: string };
    if (!response.ok) throw new Error(body.error || '无法读取处理目的地');
    if (root !== (options.sourceRoot()) || body.source_root !== root) throw new Error('工作区已变化，请重新检查目的地');
    state.destinationStatus = body;
    return body;
  }

  async function openDestinationCheck(needsArchive = false, needsTrash = true) {
    state.destinationNeedsArchive = needsArchive;
    state.destinationNeedsTrash = needsTrash;
    state.destinationOpen = true;
    state.destinationBusy = true;
    state.destinationStatus = null;
    state.destinationMessage = '';
    try { await readOperationDestinations(); }
    catch (error) { state.destinationMessage = error instanceof Error ? error.message : '无法读取处理目的地'; }
    finally { state.destinationBusy = false; }
  }

  async function checkExecutionDestinations(strategy: { archive: boolean; archive_local?: boolean; archive_remote?: boolean; trash: boolean } = options.effectiveOperationOptions()) {
    if (!(strategy.archive && strategy.archive_local) && !strategy.trash) return true;
    if (state.destinationBusy) return false;
    state.destinationBusy = true;
    state.destinationNeedsArchive = Boolean(strategy.archive && strategy.archive_local);
    state.destinationNeedsTrash = strategy.trash;
    try {
      const status = await readOperationDestinations();
      if (destinationsReady(status, strategy, options.sourceRoot())) return true;
      state.destinationMessage = '首次执行前请确认目的地。完成检查后，返回影响预览再次确认执行。';
      state.destinationOpen = true;
    } catch (error) {
      state.destinationStatus = null;
      state.destinationMessage = error instanceof Error ? error.message : '无法读取处理目的地';
      state.destinationOpen = true;
    } finally { state.destinationBusy = false; }
    return false;
  }

  async function sendTrashProbe() {
    if (state.destinationBusy || !state.destinationStatus) return;
    state.destinationBusy = true;
    state.destinationMessage = '';
    try {
      const response = await apiFetch('/api/v1/platform/trash/probe', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ destination_key: state.destinationStatus.key }) });
      const body = await response.json() as { error?: string };
      await readOperationDestinations();
      if (!response.ok) throw new Error(body.error || '测试文件移动失败');
      state.destinationMessage = '测试文件已发送。请打开系统回收站或上方目录，找到样本后点击“我已找到测试文件”。';
    } catch (error) { state.destinationMessage = error instanceof Error ? error.message : '回收站测试失败'; }
    finally { state.destinationBusy = false; }
  }

  async function confirmDestination(found?: boolean, archive = false) {
    if (state.destinationBusy || !state.destinationStatus) return;
    state.destinationBusy = true;
    state.destinationMessage = '';
    try {
      const response = await apiFetch('/api/v1/operations/destinations/confirm', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ destination_key: state.destinationStatus.key, ...(archive ? { archive_path: state.destinationStatus.archive_path } : { probe_id: state.destinationStatus.probe?.id, found }) }) });
      const body = await response.json() as OperationDestinations & { error?: string };
      if (!response.ok) throw new Error(body.error || '目的地确认失败');
      state.destinationStatus = body;
      state.destinationMessage = found === false ? '尚未确认位置。可以更改路径或重新发送测试文件。' : '目的地已确认。关闭此窗口后，请重新核对影响预览再执行。';
    } catch (error) { state.destinationMessage = error instanceof Error ? error.message : '目的地确认失败'; }
    finally { state.destinationBusy = false; }
  }

  async function correctTrashDestination(path: string) {
    if (state.destinationBusy) return;
    state.destinationBusy = true;
    try {
      await saveTrashSettings(path);
      if (state.trashSettingsError) throw new Error(state.trashSettingsMessage);
      await readOperationDestinations();
      options.invalidateOperationPreview();
      options.invalidateBatchOperationPreview();
      state.destinationMessage = '位置已更新。请重新发送测试文件并确认。';
    } catch (error) { state.destinationMessage = error instanceof Error ? error.message : '无法更改回收站位置'; }
    finally { state.destinationBusy = false; }
  }
  return { state, loadTrashDetection, loadPlatformCapabilities, saveTrashSettings, readOperationDestinations, openDestinationCheck, checkExecutionDestinations, sendTrashProbe, confirmDestination, correctTrashDestination };
}
