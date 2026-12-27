package workenv

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestDirLinkLifecycleDoesNotDeleteSource(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	dst := filepath.Join(base, "dst")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(src, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureDirLink(src, dst, LinkOptions{}); err != nil {
		t.Fatalf("EnsureDirLink create: %v", err)
	}
	if !IsDirLink(dst) {
		t.Fatalf("expected %s to be a directory link", dst)
	}
	// 重复调用应幂等成功。
	if err := EnsureDirLink(src, dst, LinkOptions{}); err != nil {
		t.Fatalf("EnsureDirLink idempotent: %v", err)
	}
	if err := RemoveDirOrLink(dst); err != nil {
		t.Fatalf("RemoveDirOrLink: %v", err)
	}
	if pathExists(dst) {
		t.Fatalf("expected link %s removed", dst)
	}
	if !isFile(sentinel) {
		t.Fatalf("source sentinel %s must survive link removal", sentinel)
	}
}

func TestVersionFileRoundTripAndFileLink(t *testing.T) {
	base := t.TempDir()
	want := map[string]string{
		"maafw":    MaaFWTag,
		"mxu":      MXUTag,
		"platform": "win-x86_64",
	}
	if err := WriteVersions(base, want); err != nil {
		t.Fatalf("WriteVersions: %v", err)
	}
	got := ReadVersions(base)
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("version[%s] = %q, want %q", k, got[k], v)
		}
	}

	src := filepath.Join(base, "a.json")
	dst := filepath.Join(base, "sub", "b.json")
	if err := os.WriteFile(src, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureFileLink(src, dst); err != nil {
		t.Fatalf("EnsureFileLink: %v", err)
	}
	if err := EnsureFileLink(src, dst); err != nil {
		t.Fatalf("EnsureFileLink idempotent: %v", err)
	}
	s1, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(s1, s2) {
		t.Fatalf("expected hardlink SameFile between %s and %s", src, dst)
	}
}

func TestExtractFullZipPreservesFullSDKAndLinks(t *testing.T) {
	base := t.TempDir()
	zipPath := filepath.Join(base, "MAA-win-x86_64-test.zip")
	writeFakeSDKZip(t, zipPath, map[string]string{
		"sdk/bin/MaaFramework.dll":        "dll",
		"sdk/include/MaaFramework/Maa.h":  "hdr",
		"sdk/lib/MaaFramework.lib":        "lib",
		"sdk/share/MaaAgentBinary/README": "bin",
		"sdk/symbol/MaaFramework.pdb":     "pdb",
		"sdk/tools/pipeline.schema.json":  "{}",
	})

	depsDir := filepath.Join(base, "deps")
	installDir := filepath.Join(base, "install")
	if err := ExtractFullZip(zipPath, depsDir); err != nil {
		t.Fatalf("ExtractFullZip: %v", err)
	}
	for _, rel := range []string{
		"bin/MaaFramework.dll",
		"include/MaaFramework/Maa.h",
		"lib/MaaFramework.lib",
		"share/MaaAgentBinary/README",
		"symbol/MaaFramework.pdb",
		"tools/pipeline.schema.json",
	} {
		if !isFile(filepath.Join(depsDir, filepath.FromSlash(rel))) {
			t.Fatalf("missing extracted SDK entry: %s", rel)
		}
	}

	if err := EnsureDirLink(
		filepath.Join(depsDir, "share", "MaaAgentBinary"),
		filepath.Join(depsDir, "bin", "MaaAgentBinary"),
		LinkOptions{SkipIfSrcMissing: true, SkipIfDstNotLink: true},
	); err != nil {
		t.Fatalf("link MaaAgentBinary: %v", err)
	}
	if err := EnsureDirLink(filepath.Join(depsDir, "bin"), filepath.Join(installDir, "maafw"), LinkOptions{}); err != nil {
		t.Fatalf("link install/maafw: %v", err)
	}
	if !IsDirLink(filepath.Join(depsDir, "bin", "MaaAgentBinary")) {
		t.Fatalf("expected deps/bin/MaaAgentBinary to be a directory link")
	}
	if !IsDirLink(filepath.Join(installDir, "maafw")) {
		t.Fatalf("expected install/maafw to be a directory link")
	}
}

func writeFakeSDKZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
