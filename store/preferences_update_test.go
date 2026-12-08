package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestUpdatePreferencesKeepsConcurrentFieldChanges 是原子变更的核心验收：
// 两个 goroutine 各改不同字段，最终两个改动都必须留在文件里。旧写法
// （各自 LoadPreferences → 改字段 → SavePreferences）在并发下整份回写，
// 后写者会把另一字段覆盖回旧值。
func TestUpdatePreferencesKeepsConcurrentFieldChanges(t *testing.T) {
	st := openTemp(t)
	if err := SavePreferences(st, DefaultPreferences()); err != nil {
		t.Fatal(err)
	}

	const rounds = 200
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			err := st.UpdatePreferences(func(p *Preferences) error {
				p.Volume = 0.42
				return nil
			})
			if err != nil {
				t.Errorf("改音量失败: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			err := st.UpdatePreferences(func(p *Preferences) error {
				p.Quality = "flac"
				return nil
			})
			if err != nil {
				t.Errorf("改音质失败: %v", err)
				return
			}
		}
	}()
	wg.Wait()

	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 0.42 {
		t.Fatalf("并发改音质把音量覆盖回 %v", got.Volume)
	}
	if got.Quality != "flac" {
		t.Fatalf("并发改音量把音质覆盖回 %q", got.Quality)
	}
}

// TestUpdatePreferencesSameFieldLastWriterWins 钉住同一个字段的语义：
// 顺序提交后以最后一次为准，不会被更早的旧快照写回。
func TestUpdatePreferencesSameFieldLastWriterWins(t *testing.T) {
	st := openTemp(t)
	for _, v := range []float64{0.25, 0.75} {
		if err := st.UpdatePreferences(func(p *Preferences) error {
			p.Volume = v
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 0.75 {
		t.Fatalf("音量=%v，期望后写的 0.75", got.Volume)
	}
}

// TestUpdatePreferencesSkipsUnchangedWrite 保证 00ba181 的「内容未变不写」
// 没回退：mutate 没实际改动时不发起写。
func TestUpdatePreferencesSkipsUnchangedWrite(t *testing.T) {
	st := openTemp(t)
	if err := SavePreferences(st, DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	writes := 0
	st.ObserveWrites(func(name string) {
		if name == PreferencesFile {
			writes++
		}
	})
	if err := st.UpdatePreferences(func(p *Preferences) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if writes != 0 {
		t.Fatalf("内容未变仍发起了 %d 次写", writes)
	}
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.Volume = 0.5
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if writes != 1 {
		t.Fatalf("内容变了应写 1 次，实际 %d", writes)
	}
}

// TestUpdatePreferencesMutateErrorDoesNotWrite：mutate 失败即放弃本次修改，
// 不留下半截状态。
func TestUpdatePreferencesMutateErrorDoesNotWrite(t *testing.T) {
	st := openTemp(t)
	if err := SavePreferences(st, DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("boom")
	writes := 0
	st.ObserveWrites(func(name string) {
		if name == PreferencesFile {
			writes++
		}
	})
	err := st.UpdatePreferences(func(p *Preferences) error {
		p.Volume = 0
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err=%v，期望原样返回 mutate 的错误", err)
	}
	if writes != 0 {
		t.Fatalf("mutate 失败仍写了 %d 次", writes)
	}
	got, loadErr := LoadPreferences(st)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if got.Volume != defaultVolume {
		t.Fatalf("mutate 失败却改动了音量: %v", got.Volume)
	}
}

// TestUpdatePreferencesCorruptFileDoesNotReset：偏好损坏时只报错，绝不把
// 整份偏好静默重置成缺省值。
func TestUpdatePreferencesCorruptFileDoesNotReset(t *testing.T) {
	st := openTemp(t)
	path := filepath.Join(st.Dir(), PreferencesFile+".json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := st.UpdatePreferences(func(p *Preferences) error {
		p.Volume = 0.5
		return nil
	})
	if err == nil {
		t.Fatal("损坏的偏好应报错")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != "{not json" {
		t.Fatalf("损坏文件被覆盖成 %q", data)
	}
}

// TestProductionCodeDoesNotSaveWholePreferences 是防回退机检：生产代码不许
// 再出现「LoadPreferences 后整份 SavePreferences」的模式，字段级修改只能走
// UpdatePreferences（整份替换只能由 store 内部/测试使用）。
func TestProductionCodeDoesNotSaveWholePreferences(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	storeDir := filepath.Join(root, "store") + string(filepath.Separator)
	var offenders []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "build", "resources", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if strings.HasPrefix(path, storeDir) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "SavePreferences(") {
				rel, _ := filepath.Rel(root, path)
				offenders = append(offenders, rel+":"+strconv.Itoa(i+1))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		t.Fatalf("生产代码仍整份写偏好（改用 UpdatePreferences）：\n%s", strings.Join(offenders, "\n"))
	}
}
