package services

// 备份/恢复中的插件部分：把插件根目录（各插件包目录 + state.json）整体纳入
// 备份 payload，恢复时用「临时目录 + journal」原子替换根目录，避免半写坏档。
//
// 对照上游 b46fd2f services/backups/SettingsBackupArchive（插件包与 state 快照）
// 与 SettingsBackupRestore（journal 持久化 + 恢复）。上游是二进制归档格式，
// 本仓库沿用既有 JSON 信封，把插件文件以相对路径 + 原始字节嵌入 payload。

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"probe/apierr"
)

const (
	pluginBackupFileLimit = 4096
	pluginBackupByteLimit = 512 << 20
	restoreJournalSuffix  = ".restore-journal.json"
	restoreBackupSuffix   = ".restore-prev-"
)

// backupFile 是备份里的一个插件文件（Path 相对插件根、posix 分隔）。Mode
// 只保存安全权限位：可执行文件 0755，其余 0600；旧备份缺省按 0600 恢复。
type backupFile struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
	Mode uint32 `json:"mode,omitempty"`
}

// pluginsBackup 是插件目录 + state 的完整快照。
type pluginsBackup struct {
	Files []backupFile `json:"files"`
}

// capturePlugins 递归收集插件根目录下的普通文件（含各插件包与 state.json）。
// 跳过符号链接；受文件数与字节预算约束。
func capturePlugins(root string) (*pluginsBackup, error) {
	if root == "" {
		return nil, nil
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	out := &pluginsBackup{}
	var total int64
	count := 0
	walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if !safeRelPath(rel) {
			return fmt.Errorf("services: 插件备份路径不合法")
		}
		fi, ferr := d.Info()
		if ferr != nil {
			return ferr
		}
		count++
		if count > pluginBackupFileLimit {
			return apierr.ResourceLimit()
		}
		total += fi.Size()
		if total > pluginBackupByteLimit {
			return apierr.ResourceLimit()
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		out.Files = append(out.Files, backupFile{Path: rel, Data: data, Mode: safePluginFileMode(fi.Mode())})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out, nil
}

// safePluginFileMode 把文件权限收敛成两种安全值：可执行 0755，否则 0600。
// 去掉 setuid/setgid/other-write 等位，恢复端也按同一规则归一。
func safePluginFileMode(mode os.FileMode) uint32 {
	if mode.Perm()&0o111 != 0 {
		return 0o755
	}
	return 0o600
}

// safeRelPath 校验相对路径不含越界/绝对/反斜杠/空段。
func safeRelPath(rel string) bool {
	if rel == "" || len(rel) > 1024 || strings.HasPrefix(rel, "/") ||
		strings.Contains(rel, "\\") || strings.ContainsRune(rel, 0) {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// restoreJournal 记录一次插件恢复的进度，供崩溃后恢复。
//
// Phase 语义：
//   - staged：journal 已落盘，root 可能尚未改名（正常）或已改名但 "moved"
//     尚未落盘（崩溃窗口）；恢复时若 root 缺失且 backup 存在则先还原 backup。
//   - moved：root 已改名到 backup，stage 尚未发布；恢复时删除残 root 并还原 backup。
//   - installed：新 root 已发布但 commit 尚未确认；恢复时只要 backup 还在就
//     视为未提交，删除新 root 并还原 backup。
//   - committed：commit 已成功；恢复时新 root 保留，只清理 backup。
//   - rollingback：提交失败正在回滚；恢复时同样还原 backup。
type restoreJournal struct {
	Root   string `json:"root"`
	Stage  string `json:"stage"`
	Backup string `json:"backup"`
	Phase  string `json:"phase"` // staged | moved | installed | committed | rollingback
}

func restoreJournalPath(root string) string { return root + restoreJournalSuffix }

// writeRestoreJournalFunc 是测试注入点：失败注入测试替换它模拟 journal 写失败。
var writeRestoreJournalFunc = func(j restoreJournal) error { return writeRestoreJournal(j.Root, j) }

func randomSuffix() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "fallback"
	}
	return hex.EncodeToString(b[:])
}

func writeRestoreJournal(root string, j restoreJournal) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return writeFileAtomic0600(restoreJournalPath(root), b)
}

// restorePlugins 用临时目录 + journal 原子替换插件根目录。commit 非 nil 时
// 在目录切换完成后调用（例如插件管理器重载）；commit 失败会连同旧插件目录
// 一起回滚，保证调用方看到失败时插件根也没变。成功才删除旧 backup/journal。
func restorePlugins(root string, files []backupFile, commit func() error) error {
	if root == "" {
		return apierr.New(apierr.KindInput, "未配置插件目录，无法恢复插件")
	}
	parent := filepath.Dir(root)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(root)+".stage-*")
	if err != nil {
		return err
	}
	stageLive := true
	defer func() {
		if stageLive {
			_ = os.RemoveAll(stage)
		}
	}()
	for _, f := range files {
		if !safeRelPath(f.Path) {
			return apierr.New(apierr.KindInput, "备份插件路径不合法")
		}
		dest := filepath.Join(stage, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		switch f.Mode & 0o777 {
		case 0:
			mode = 0o600 // 旧备份没有 mode 字段
		case 0o755:
			mode = 0o755
		default:
			// 备份文件被手工改过：只按可执行位收敛，不接受任意权限。
			mode = os.FileMode(safePluginFileMode(os.FileMode(f.Mode)))
		}
		if err := os.WriteFile(dest, f.Data, mode); err != nil {
			return err
		}
		if err := os.Chmod(dest, mode); err != nil {
			return err
		}
	}

	backup := root + restoreBackupSuffix + randomSuffix()
	journal := restoreJournal{Root: root, Stage: stage, Backup: backup, Phase: "staged"}
	if err := writeRestoreJournalFunc(journal); err != nil {
		return err
	}
	movedExisting := false
	if _, statErr := os.Stat(root); statErr == nil {
		if err := os.Rename(root, backup); err != nil {
			_ = os.Remove(restoreJournalPath(root))
			return err
		}
		movedExisting = true
	}
	journal.Phase = "moved"
	if err := writeRestoreJournalFunc(journal); err != nil {
		// journal 没记下已改名：立刻回滚，避免留下「root 缺失、backup 孤儿」。
		if movedExisting {
			_ = os.Rename(backup, root)
		}
		_ = os.Remove(restoreJournalPath(root))
		return err
	}
	if err := os.Rename(stage, root); err != nil {
		if movedExisting {
			_ = os.Rename(backup, root)
		}
		_ = os.Remove(restoreJournalPath(root))
		return err
	}
	stageLive = false // stage 已改名为 root
	journal.Phase = "installed"
	if err := writeRestoreJournalFunc(journal); err != nil {
		// 新 root 已发布但 journal 没提交：按失败处理，立刻还原旧目录。
		rollbackPluginRestore(journal, movedExisting)
		return err
	}
	if commit != nil {
		if err := commit(); err != nil {
			// 提交点（插件管理器重载）失败：插件目录也必须回滚，不能让 UI
			// 收到「导入失败」却留下新插件根。先把 journal 改成 rollingback，
			// 保证删 root 与还原 backup 之间崩溃时下次启动也能还原旧目录。
			rollbackPluginRestore(journal, movedExisting)
			return err
		}
	}
	// commit 已成功：先把 journal 标成 committed，再删 backup/journal。
	// 若在此后、清理 backup 前崩溃，下次启动看到 committed 会保留新 root，
	// 不会把成功导入静默回滚成旧目录。
	journal.Phase = "committed"
	if err := writeRestoreJournalFunc(journal); err != nil {
		// 无法持久化提交结果：按失败回滚并重载旧管理器，保持内存/磁盘一致。
		rollbackPluginRestore(journal, movedExisting)
		if commit != nil {
			_ = commit()
		}
		return err
	}
	if movedExisting {
		_ = os.RemoveAll(backup)
	}
	_ = os.Remove(restoreJournalPath(root))
	return nil
}

// rollbackPluginRestore 把已发布的新 root 回滚为 backup。调用前先写
// rollingback phase；即使这次 journal 写失败，RecoverPluginRestore 的
// installed 分支也会因 backup 尚存而还原旧目录。
func rollbackPluginRestore(journal restoreJournal, movedExisting bool) {
	if movedExisting {
		journal.Phase = "rollingback"
		_ = writeRestoreJournalFunc(journal)
	}
	_ = os.RemoveAll(journal.Root)
	if movedExisting {
		_ = os.Rename(journal.Backup, journal.Root)
	}
	_ = os.Remove(restoreJournalPath(journal.Root))
}

// RecoverPluginRestore 在启动/恢复前调用：若存在未完成的 journal，按 phase
// 把插件目录恢复到一致状态。无 journal 时也会清理上次崩溃留下的 stage 目录，
// 并在 root 缺失时还原残留的 .restore-prev-* 备份。
func RecoverPluginRestore(root string) error {
	if root == "" {
		return nil
	}
	b, err := os.ReadFile(restoreJournalPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			recoverOrphanPluginRestore(root)
			return nil
		}
		return err
	}
	var j restoreJournal
	if json.Unmarshal(b, &j) != nil {
		_ = os.Remove(restoreJournalPath(root))
		recoverOrphanPluginRestore(root)
		return nil
	}
	switch j.Phase {
	case "staged":
		// journal 先于 rename 落盘；若进程在 rename 后、phase=moved 落盘前崩溃，
		// root 已缺失而 backup 已在位，必须先还原旧目录，不能只删 stage。
		if _, statErr := os.Stat(root); os.IsNotExist(statErr) {
			if j.Backup != "" {
				if _, backupErr := os.Stat(j.Backup); backupErr == nil {
					_ = os.Rename(j.Backup, j.Root)
				}
			}
		}
		_ = os.RemoveAll(j.Stage)
		recoverOrphanPluginRestore(root)
	case "moved", "rollingback":
		// 可能上次恢复已经把 backup 改名回 root，只是删 journal 前崩溃；只有
		// backup 真的还在时才允许动 root，否则会删掉刚恢复好的插件目录。
		if _, e := os.Stat(j.Backup); e == nil {
			_ = os.RemoveAll(root)
			_ = os.Rename(j.Backup, j.Root)
		}
		_ = os.RemoveAll(j.Stage)
	case "installed":
		// installed 写在 commit 之前：backup 还在说明提交没有最终完成。即使
		// root 存在也可能是回滚删除中途的残目录，必须整体还原旧 backup，
		// 不能无条件删 backup（否则 root 缺失时会丢整份插件目录）。
		if j.Backup != "" {
			if _, e := os.Stat(j.Backup); e == nil {
				_ = os.RemoveAll(root)
				_ = os.Rename(j.Backup, j.Root)
			}
		}
	case "committed":
		// commit 已确认：新 root 是成功导入的内容，只清理旧 backup。
		if j.Backup != "" {
			_ = os.RemoveAll(j.Backup)
		}
	}
	_ = os.Remove(restoreJournalPath(root))
	recoverOrphanPluginRestore(root)
	return nil
}

// recoverOrphanPluginRestore 清理没有 journal 的崩溃遗留：删除 stage 目录；若
// root 缺失而存在 .restore-prev-* 备份，把最新的一份还原为 root，其余清理。
func recoverOrphanPluginRestore(root string) {
	parent := filepath.Dir(root)
	stagePattern := filepath.Join(parent, "."+filepath.Base(root)+".stage-*")
	if stages, err := filepath.Glob(stagePattern); err == nil {
		for _, stage := range stages {
			_ = os.RemoveAll(stage)
		}
	}
	backups, err := filepath.Glob(root + restoreBackupSuffix + "*")
	if err != nil || len(backups) == 0 {
		return
	}
	if _, statErr := os.Stat(root); os.IsNotExist(statErr) {
		// 按修改时间取最新备份；恢复一份后其余视为过期快照清理。
		sort.Slice(backups, func(i, j int) bool {
			si, ei := os.Stat(backups[i])
			sj, ej := os.Stat(backups[j])
			if ei != nil || ej != nil {
				return backups[i] > backups[j]
			}
			return si.ModTime().After(sj.ModTime())
		})
		_ = os.Rename(backups[0], root)
		backups = backups[1:]
	}
	for _, backup := range backups {
		_ = os.RemoveAll(backup)
	}
}

// writeFileAtomic0600 原子写文件（temp + rename，0600）。
func writeFileAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	return os.Rename(name, path)
}
