package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestExamplePluginManifest 校验仓库内示例插件的清单始终合法，防止示例腐坏。
func TestExamplePluginManifest(t *testing.T) {
	path := filepath.Join("..", "examples", "plugins", "hello-world", "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取示例插件失败: %v", err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("解析示例插件失败: %v", err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("示例插件清单不合法: %v", err)
	}
	if m.ID != "com.echomusic.hello" {
		t.Fatalf("示例插件 id 不符: %s", m.ID)
	}
	if m.Render == nil || len(m.Render.Pages) != 1 || m.Render.Pages[0].Root.Type != RenderStack {
		t.Fatalf("示例插件应包含一个声明式渲染页: %+v", m.Render)
	}
}
