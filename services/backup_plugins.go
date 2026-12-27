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
)

// backupFile 是备份里的一个插件文件（Path 相对插件根、posix 分隔）。
type backupFile struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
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
		out.Files = append(out.Files, backupFile{Path: rel, Data: data})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out, nil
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
type restoreJournal struct {
	Root   string `json:"root"`
	Stage  string `json:"stage"`
	Backup string `json:"backup"`
	Phase  string `json:"phase"` // staged | moved | installed
}

func restoreJournalPath(root string) string { return root + restoreJournalSuffix }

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

// restorePlugins 用临时目录 + journal 原子替换插件根目录。成功返回 nil；任一
// 步骤失败会把旧目录还原（回滚）并删除 journal。
func restorePlugins(root string, files []backupFile) error {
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
		if err := os.WriteFile(dest, f.Data, 0o600); err != nil {
			return err
		}
	}

	backup := root + ".restore-prev-" + randomSuffix()
	journal := restoreJournal{Root: root, Stage: stage, Backup: backup, Phase: "staged"}
	if err := writeRestoreJournal(root, journal); err != nil {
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
	if err := writeRestoreJournal(root, journal); err != nil {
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
	if err := writeRestoreJournal(root, journal); err != nil {
		return err
	}
	if movedExisting {
		_ = os.RemoveAll(backup)
	}
	_ = os.Remove(restoreJournalPath(root))
	return nil
}

// RecoverPluginRestore 在启动/恢复前调用：若存在未完成的 journal，按 phase
// 把插件目录恢复到一致状态。无 journal 返回 nil。
func RecoverPluginRestore(root string) error {
	if root == "" {
		return nil
	}
	b, err := os.ReadFile(restoreJournalPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var j restoreJournal
	if json.Unmarshal(b, &j) != nil {
		_ = os.Remove(restoreJournalPath(root))
		return nil
	}
	switch j.Phase {
	case "staged":
		_ = os.RemoveAll(j.Stage)
	case "moved":
		_ = os.RemoveAll(root)
		if _, e := os.Stat(j.Backup); e == nil {
			_ = os.Rename(j.Backup, j.Root)
		}
		_ = os.RemoveAll(j.Stage)
	case "installed":
		if j.Backup != "" {
			_ = os.RemoveAll(j.Backup)
		}
	}
	_ = os.Remove(restoreJournalPath(root))
	return nil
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
