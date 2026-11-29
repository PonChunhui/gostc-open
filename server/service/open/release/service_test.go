package service

import (
	"strings"
	"testing"

	"server/model"
)

func validManifest() Manifest {
	return Manifest{
		Tag:     "v2.0.13",
		Version: "v2.0.13",
		Items: []ManifestItem{
			{Name: "gostc-cli-windows-amd64.exe", Url: "https://gitee.com/x/y/releases/download/v2.0.13/gostc-cli-windows-amd64.exe", Size: 100, Sha256: strings.Repeat("ab", 32), CvEnable: true, Platform: "windows", Arch: "amd64"},
		},
	}
}

func TestNormalizeManifestDefaults(t *testing.T) {
	req := validManifest()
	if err := normalizeManifest(&req); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if req.Channel != model.CLIENT_VERSION_CHANNEL_STABLE {
		t.Fatalf("channel default = %s, want stable", req.Channel)
	}
}

func TestNormalizeManifestRejects(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Manifest)
	}{
		{"no tag", func(m *Manifest) { m.Tag = "" }},
		{"no version", func(m *Manifest) { m.Version = "" }},
		{"bad channel", func(m *Manifest) { m.Channel = "nightly" }},
		{"empty items", func(m *Manifest) { m.Items = nil }},
		{"http url", func(m *Manifest) { m.Items[0].Url = "http://x/y" }},
		{"negative size", func(m *Manifest) { m.Items[0].Size = -1 }},
		{"bad sha", func(m *Manifest) { m.Items[0].Sha256 = "xyz" }},
		{"cv no platform", func(m *Manifest) { m.Items[0].Platform = "" }},
		{"cv no arch", func(m *Manifest) { m.Items[0].Arch = "" }},
		{"cv no sha", func(m *Manifest) { m.Items[0].Sha256 = "" }},
		{"dup name", func(m *Manifest) { m.Items = append(m.Items, m.Items[0]) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := validManifest()
			c.mut(&req)
			if err := normalizeManifest(&req); err == nil {
				t.Fatalf("expected rejection for %s", c.name)
			}
		})
	}
}

func TestNormalizeManifestTruncatesNote(t *testing.T) {
	req := validManifest()
	req.ReleaseNote = strings.Repeat("更", 1200)
	if err := normalizeManifest(&req); err != nil {
		t.Fatal(err)
	}
	if len([]rune(req.ReleaseNote)) != 1000 {
		t.Fatalf("note len = %d, want 1000", len([]rune(req.ReleaseNote)))
	}
}

func TestMergeDownloadItemsUpsertAndPreserve(t *testing.T) {
	existing := []model.DownloadItem{
		{Name: "gostc-cli-windows-amd64.exe", Url: "https://old/cli", Size: 1, Desc: "手工说明"},
		{Name: "manual-only.tar.gz", Url: "https://manual/x", Size: 9, Desc: "保留条目"},
	}
	items := []ManifestItem{
		{Name: "gostc-cli-windows-amd64.exe", Url: "https://new/cli", Size: 200, Desc: ""},
		{Name: "gostc-admin-linux-amd64", Url: "https://new/admin", Size: 300, Desc: "服务端"},
	}
	out := mergeDownloadItems(existing, items)
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3", len(out))
	}
	byName := map[string]model.DownloadItem{}
	for _, it := range out {
		byName[it.Name] = it
	}
	cli := byName["gostc-cli-windows-amd64.exe"]
	if cli.Url != "https://new/cli" || cli.Size != 200 {
		t.Fatalf("cli not updated: %+v", cli)
	}
	if cli.Desc != "手工说明" {
		t.Fatalf("empty desc should preserve existing, got %q", cli.Desc)
	}
	if byName["manual-only.tar.gz"].Url != "https://manual/x" {
		t.Fatal("manual item must be preserved")
	}
	if byName["gostc-admin-linux-amd64"].Desc != "服务端" {
		t.Fatal("new item desc lost")
	}
	// 原切片不被修改
	if existing[0].Url != "https://old/cli" {
		t.Fatal("existing slice mutated")
	}
}

func TestMergeDownloadItemsDescOverride(t *testing.T) {
	existing := []model.DownloadItem{{Name: "a.exe", Url: "https://old", Desc: "旧说明"}}
	out := mergeDownloadItems(existing, []ManifestItem{{Name: "a.exe", Url: "https://new", Desc: "新说明"}})
	if out[0].Desc != "新说明" {
		t.Fatalf("desc override failed: %q", out[0].Desc)
	}
}
