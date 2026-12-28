package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// errInstallSourceChanged 表示安装源在读取/复制过程中发生变化，必须重试。
var errInstallSourceChanged = errors.New("plugin: 安装源在复制过程中发生变化，请重试")

// hashPluginTree 计算插件目录的内容摘要（相对路径 + 文件大小 + 字节流）。
// 跳过符号链接，与 copyPluginTree 的复制规则保持一致；同时执行与安装相同的
// 大小/文件数上限，防止先被超大目录拖垮。
func hashPluginTree(root string) (string, error) {
	h := sha256.New()
	var total int64
	var count int
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		count++
		if count > maxPluginFiles {
			return fmt.Errorf("plugin: 文件数超过上限 %d", maxPluginFiles)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("plugin: 文件 %q 不是普通文件", rel)
		}
		if info.Size() > maxPluginFileBytes {
			return fmt.Errorf("plugin: 文件 %q 超过单文件上限", rel)
		}
		total += info.Size()
		if total > maxPluginBytes {
			return fmt.Errorf("plugin: 插件总大小超过上限 %d 字节", maxPluginBytes)
		}
		if _, err := fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), info.Size()); err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(h, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		_, err = h.Write([]byte{0})
		return err
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// verifyStagedPluginTree 校验暂存副本：内容摘要必须与源一致，清单必须可解析
// 且 id/version 与安装源一致。
func verifyStagedPluginTree(staging, sourceDigest string, source Manifest) (Manifest, error) {
	stagedDigest, err := hashPluginTree(staging)
	if err != nil {
		return Manifest{}, fmt.Errorf("plugin: 校验安装副本失败: %w", err)
	}
	if stagedDigest != sourceDigest {
		return Manifest{}, errInstallSourceChanged
	}
	staged, err := readManifest(staging)
	if err != nil {
		return Manifest{}, fmt.Errorf("plugin: 安装副本校验失败: %w", err)
	}
	if staged.ID != source.ID || staged.Version != source.Version {
		return Manifest{}, errInstallSourceChanged
	}
	return staged, nil
}
