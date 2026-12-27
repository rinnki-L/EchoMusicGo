package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		hdr := &tar.Header{Name: name, Mode: 0o600, Size: int64(len(body))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func marketManifest(id, version string) string {
	return fmt.Sprintf(`{"schema":1,"id":%q,"name":"Demo","version":%q,"author":"Acme","description":"demo","permissions":["storage"]}`, id, version)
}

func TestMarketCatalogAndInstall(t *testing.T) {
	tarData := makeTarGz(t, map[string]string{
		"demo-main/plugins/demo/plugin.json": marketManifest("demo", "1.2.3"),
		"demo-main/plugins/demo/README.md":   "hello",
	})
	catalog := `{"schemaVersion":2,"plugins":[
		{"id":"demo","path":"plugins/demo","repo":"https://github.com/acme/demo"},
		{"id":"qml","repo":"https://github.com/acme/qml"}
	]}`
	mux := http.NewServeMux()
	mux.HandleFunc("/echo-plugins.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(catalog))
	})
	mux.HandleFunc("/acme/demo/main/plugins/demo/plugin.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(marketManifest("demo", "1.2.3")))
	})
	mux.HandleFunc("/acme/qml/main/plugin.json", func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	})
	mux.HandleFunc("/acme/qml/main/manifest.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"format":"echomod","id":"qml","name":"QML","version":"1.0.0"}`))
	})
	mux.HandleFunc("/acme/demo/tar.gz/main", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(tarData)
	})
	mux.HandleFunc("/v1/plugins/stats", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("stats method=%s", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"plugins": []any{map[string]any{
				"sourceId": DefaultMarketSourceID, "pluginId": "demo",
				"stats": map[string]any{"score": 42},
			}},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	m := &Market{
		Client: srv.Client(), CatalogURL: srv.URL + "/echo-plugins.json",
		StatsURL: srv.URL + "/v1/plugins/stats", RawBase: srv.URL, TarBase: srv.URL,
		SourceID: DefaultMarketSourceID, DefaultRef: "main",
	}
	entries, err := m.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries=%d", len(entries))
	}
	var demo, qml MarketEntry
	for _, e := range entries {
		switch e.ID {
		case "demo":
			demo = e
		case "qml":
			qml = e
		}
	}
	if !demo.Installable || demo.Version != "1.2.3" || demo.Score != 42 {
		t.Fatalf("demo=%+v", demo)
	}
	if qml.Installable || !strings.Contains(qml.IncompatibleReason, "QML") {
		t.Fatalf("qml=%+v", qml)
	}

	root := t.TempDir()
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatal(err)
	}
	installed, err := m.Install(context.Background(), "demo", mgr)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Manifest.ID != "demo" || installed.Manifest.Version != "1.2.3" {
		t.Fatalf("installed=%+v", installed.Manifest)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", "README.md")); err != nil {
		t.Fatalf("插件文件未落盘: %v", err)
	}
	if _, err := m.Install(context.Background(), "qml", mgr); err == nil || !strings.Contains(err.Error(), "QML") {
		t.Fatalf("不兼容插件安装应报明确原因: %v", err)
	}
}

func TestMarketCatalogNetworkError(t *testing.T) {
	m := &Market{Client: http.DefaultClient, CatalogURL: "http://127.0.0.1:1/nope"}
	if _, err := m.Catalog(context.Background()); err == nil {
		t.Fatal("无网络应报错")
	}
}

func TestManagerUpdateDirPreservesState(t *testing.T) {
	root := t.TempDir()
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatal(err)
	}
	v1 := t.TempDir()
	writeManifest(t, v1, marketManifest("demo", "1.0.0"))
	e, err := mgr.InstallDir(v1)
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetPermissions(e.Manifest.ID, []string{"storage"}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetEnabled("demo", true); err != nil {
		t.Fatal(err)
	}

	v2 := t.TempDir()
	writeManifest(t, v2, marketManifest("demo", "2.0.0"))
	updated, err := mgr.UpdateDir(v2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Manifest.Version != "2.0.0" {
		t.Fatalf("version=%s", updated.Manifest.Version)
	}
	if !updated.Enabled || !updated.Granted["storage"] {
		t.Fatalf("更新后应保留启用/授权: %+v", updated)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", "plugin.json")); err != nil {
		t.Fatalf("更新后目录缺失: %v", err)
	}
}

func writeManifest(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCompareVersions(t *testing.T) {
	if cmp, ok := CompareVersions("1.2.4", "1.2.3"); !ok || cmp <= 0 {
		t.Fatalf("compare=%d ok=%v", cmp, ok)
	}
	if _, ok := CompareVersions("bad", "1.0.0"); ok {
		t.Fatal("坏版本不应比较")
	}
}
