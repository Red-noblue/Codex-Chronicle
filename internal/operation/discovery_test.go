// 中文说明：验证重启后生命周期 journal 的恢复分类不会把未知外部状态误判为可自动执行。
package operation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codex-chronicle.local/internal/domain"
	"codex-chronicle.local/internal/lifecycle"
)

func TestClassifyJournalDistinguishesRecoveryStates(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte("recovery\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 这里直接复用 saga 测试构造器，避免把正文或真实 .codex 引入恢复分类测试。
	plan := simpleRecoveryPlan(t, root)
	directory := filepath.Join(t.TempDir(), "journals")
	_, journalPath, err := lifecycle.CreateJournal(context.Background(), directory, plan)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := lifecycle.LoadJournal(context.Background(), journalPath)
	if err != nil {
		t.Fatal(err)
	}
	classified := ClassifyJournal(context.Background(), journalPath, entry)
	if classified.Disposition != RecoveryNotStarted || !classified.CanRetry || classified.CanRollback {
		t.Fatalf("prepared journal 分类错误：%+v", classified)
	}
	entry, err = lifecycle.TransitionJournal(context.Background(), journalPath, lifecycle.PhaseSourceRemoved, "", "", "测试")
	if err != nil {
		t.Fatal(err)
	}
	classified = ClassifyJournal(context.Background(), journalPath, entry)
	if classified.Disposition != RecoveryNeedsReview || classified.CanRetry || classified.CanRollback {
		t.Fatalf("source_removed 分类错误：%+v", classified)
	}
	entry, err = lifecycle.TransitionJournal(context.Background(), journalPath, lifecycle.PhaseCommitted, "", "", "测试")
	if err != nil {
		t.Fatal(err)
	}
	classified = ClassifyJournal(context.Background(), journalPath, entry)
	if classified.Disposition != RecoveryCommitted || classified.CanRetry || classified.CanRollback {
		t.Fatalf("committed 分类错误：%+v", classified)
	}
}

func TestDiscoverJournalsFiltersAndReportsMalformedEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte("discover\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	journalRoot := filepath.Join(t.TempDir(), "journals")
	if err := os.MkdirAll(journalRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	plan := simpleRecoveryPlan(t, root)
	_, journalPath, err := lifecycle.CreateJournal(context.Background(), journalRoot, plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journalRoot, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journalRoot, "ignored.txt"), []byte("not a journal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(journalRoot, "nested.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(journalRoot, "restore-special"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journalRoot, "restore-special.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	candidates, failures := DiscoverJournals(context.Background(), journalRoot)
	if len(candidates) != 1 || candidates[0].JournalPath != journalPath || candidates[0].Disposition != RecoveryNotStarted {
		t.Fatalf("journal 筛选结果错误：candidates=%+v", candidates)
	}
	if len(failures) != 1 || !strings.Contains(failures[0], "解析 broken.json 失败") {
		t.Fatalf("损坏的普通 journal 应留下单条解析证据：%v", failures)
	}
}

func TestDiscoverJournalsReportsUnreadableDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	candidates, failures := DiscoverJournals(context.Background(), file)
	if len(candidates) != 0 || len(failures) != 1 || !strings.Contains(failures[0], "读取 journal 目录失败") {
		t.Fatalf("目录读取错误缺少可用证据：candidates=%+v failures=%v", candidates, failures)
	}
}

func TestDiscoverJournalsTreatsMissingDirectoryAsEmpty(t *testing.T) {
	candidates, failures := DiscoverJournals(t.Context(), filepath.Join(t.TempDir(), "missing"))
	if len(candidates) != 0 || len(failures) != 0 {
		t.Fatalf("尚未创建的 journal 目录应为空: candidates=%+v failures=%v", candidates, failures)
	}
}

func TestClassifyJournalPreservesCancellationAndDigestMismatches(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte("cancel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := simpleRecoveryPlan(t, root)
	_, journalPath, err := lifecycle.CreateJournal(context.Background(), filepath.Join(t.TempDir(), "journals"), plan)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := lifecycle.LoadJournal(context.Background(), journalPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	candidate := ClassifyJournal(ctx, journalPath, entry)
	if candidate.Disposition != RecoveryNeedsReview || candidate.CanRetry || candidate.CanRollback || candidate.Reason != context.Canceled.Error() {
		t.Fatalf("取消应保持 fail-closed 且可解释：%+v", candidate)
	}
	entry.InputPlanSHA256 = strings.Repeat("f", 64)
	candidate = ClassifyJournal(context.Background(), journalPath, entry)
	if candidate.Disposition != RecoveryNeedsReview || candidate.CanRetry || candidate.CanRollback || !strings.Contains(candidate.Reason, "摘要") {
		t.Fatalf("计划摘要不一致不能获得自动恢复权限：%+v", candidate)
	}
}

func TestClassifyJournalBlocksArchiveStagingAndControlPlaneUnknownState(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte("staging\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := simpleRecoveryPlan(t, root)
	journalRoot := filepath.Join(t.TempDir(), "journals")
	_, journalPath, err := lifecycle.CreateJournal(context.Background(), journalRoot, plan)
	if err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "archives", plan.OperationID)
	if _, err := lifecycle.RecordStage(context.Background(), journalPath, lifecycle.StageRecord{Name: "archive", State: "started", Path: archivePath}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(archivePath, 0o700); err != nil {
		t.Fatal(err)
	}
	entry, err := lifecycle.LoadJournal(context.Background(), journalPath)
	if err != nil {
		t.Fatal(err)
	}
	classified := ClassifyJournal(context.Background(), journalPath, entry)
	if classified.Disposition != RecoveryExternalUnknown || !classified.ExternalStateUnknown || classified.CanRetry || classified.CanRollback {
		t.Fatalf("归档 staging 残留未被阻断：%+v", classified)
	}

	// 没有回收站 receipt 时，控制面阶段不能被猜测为可回滚。
	if err := os.RemoveAll(archivePath); err != nil {
		t.Fatal(err)
	}
	if _, err := lifecycle.TransitionJournal(context.Background(), journalPath, lifecycle.PhaseIsolated, "", "", "测试控制面阶段"); err != nil {
		t.Fatal(err)
	}
	entry, err = lifecycle.TransitionJournal(context.Background(), journalPath, lifecycle.PhaseControlDB, "", "", "测试控制面提交前中断")
	if err != nil {
		t.Fatal(err)
	}
	classified = ClassifyJournal(context.Background(), journalPath, entry)
	if classified.Disposition != RecoveryExternalUnknown || !classified.ExternalStateUnknown || classified.CanRetry || classified.CanRollback {
		t.Fatalf("无回执控制面阶段未被判为外部未知：%+v", classified)
	}
}

func TestSafeRecoveryTargetRejectsUnsafeRootsAndRelativePaths(t *testing.T) {
	for _, test := range []struct {
		name       string
		relative   string
		rootIsFile bool
		parentFile bool
		wantError  string
	}{
		{name: "普通相对路径", relative: "sessions/rollout.jsonl"},
		{name: "空路径", relative: "", wantError: "不安全"},
		{name: "当前目录", relative: ".", wantError: "不安全"},
		{name: "父目录穿越", relative: "../outside.jsonl", wantError: "不安全"},
		{name: "绝对路径", relative: filepath.Join(t.TempDir(), "outside.jsonl"), wantError: "不安全"},
		{name: "根相对路径", relative: filepath.Join(string(filepath.Separator), "outside.jsonl"), wantError: "不安全"},
		{name: "非目录恢复根", relative: "asset.jsonl", rootIsFile: true, wantError: "恢复根"},
		{name: "父路径是文件", relative: filepath.Join("sessions", "asset.jsonl"), parentFile: true, wantError: "父路径不安全"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "root")
			if test.rootIsFile {
				if err := os.WriteFile(root, []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(root, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if test.parentFile {
				if err := os.WriteFile(filepath.Join(root, "sessions"), []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			target, err := safeRecoveryTarget(root, test.relative)
			if test.wantError == "" {
				if err != nil || !pathWithinRecoveryRoot(root, target) {
					t.Fatalf("target=%q err=%v, expected a contained target", target, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("target=%q err=%v, want substring %q", target, err, test.wantError)
			}
		})
	}
}

func simpleRecoveryPlan(t *testing.T, root string) lifecycle.OperationPlan {
	t.Helper()
	path := filepath.Join(root, "rollout.jsonl")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return lifecycle.OperationPlan{OperationID: "operation-recovery-discovery", CreatedAt: info.ModTime().UTC(), Root: root, ConversationID: "recovery-discovery", AssetSetHash: "asset-hash", AdapterID: "fixture", Status: lifecycle.PlanPrepared, Assets: []lifecycle.AssetFingerprint{{RelativePath: "rollout.jsonl", Kind: domain.AssetKindJSONL, SizeBytes: info.Size(), ModTime: info.ModTime().UTC(), SHA256: "placeholder"}}, Actions: []lifecycle.Action{lifecycle.ActionArchive}, ReadOnly: true}
}
