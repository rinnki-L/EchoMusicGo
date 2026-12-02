package ui

// 八景逐一编译：每一景的主着色器，加上星点与波纹水网两个叠层，都必须能在
// MyGo v0.11.1 的 ui/shader 下编译通过。

import (
	"testing"

	"github.com/egoist/mygo/ui/shader"
)

func TestBackdropScenesCompile(t *testing.T) {
	if len(npSceneSources) != len(npSceneIDs) || len(npSceneIDs) != len(npSceneLabels) {
		t.Fatalf("八景元数据长度不一致：%d/%d/%d", len(npSceneSources), len(npSceneIDs), len(npSceneLabels))
	}
	if len(npSceneIDs) != 8 {
		t.Fatalf("应为八景，实为 %d", len(npSceneIDs))
	}
	for i, src := range npSceneSources {
		if _, err := shader.Compile(src); err != nil {
			t.Errorf("第 %d 景 %q 编译失败: %v", i, npSceneLabels[i], err)
		}
	}
	for name, src := range map[string]string{"星点": starsOverSource, "波纹水网": poolOverSource} {
		if _, err := shader.Compile(src); err != nil {
			t.Errorf("%s 编译失败: %v", name, err)
		}
	}
}

func TestBackdropSceneNames(t *testing.T) {
	want := []string{"烟雾", "丝绸", "光斑", "极光", "星空", "深海", "波纹", "月夜"}
	for i, w := range want {
		if npSceneLabels[i] != w {
			t.Fatalf("第 %d 景名 %q，期望 %q", i, npSceneLabels[i], w)
		}
	}
	if len(npSceneShaderCache) != 8 {
		t.Fatalf("着色器缓存应有 8 项，实为 %d", len(npSceneShaderCache))
	}
}
