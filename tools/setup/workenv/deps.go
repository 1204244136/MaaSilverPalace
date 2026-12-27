package workenv

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// SetupOptions 控制一键环境装配流程（对齐 MaaEnd setup-workspace 语义）。
type SetupOptions struct {
	Root       string
	InstallDir string
	DepsDir    string
	CacheDir   string
	Update     bool
	NoMirror   bool
	CleanCache bool
	SkipBuild  bool
	Debug      bool
	Version    string
	Launch     bool
}

// EnsureMaaFW 完整下载并解压 MaaFramework SDK 到 deps/，并建立 MaaAgentBinary 与 install/maafw 链接。
func EnsureMaaFW(opts SetupOptions, target TargetSpec, versions map[string]string) (bool, error) {
	depsBin := filepath.Join(opts.DepsDir, "bin")
	maafwDest := filepath.Join(opts.InstallDir, "maafw")
	sdkLib := filepath.Join(depsBin, target.LibName)
	changed := false

	if !opts.Update && versions["maafw"] == MaaFWTag && isFile(sdkLib) {
		fmt.Printf("[skip] MaaFramework %s 已就绪（deps/）。\n", MaaFWTag)
	} else {
		upstream := fmt.Sprintf("https://github.com/MaaXYZ/MaaFramework/releases/download/%s/%s", MaaFWTag, target.MaaFWAsset)
		archive := filepath.Join(opts.CacheDir, target.MaaFWAsset)
		fmt.Printf("[maafw] 准备完整 SDK %s -> %s ...\n", target.MaaFWAsset, opts.DepsDir)
		if err := DownloadChecked(ResolveURLs(upstream, opts.NoMirror), archive, true); err != nil {
			return false, err
		}
		if err := ExtractFullZip(archive, opts.DepsDir); err != nil {
			return false, err
		}
		versions["maafw"] = MaaFWTag
		changed = true
		fmt.Printf("[maafw] 已完整解压至 %s\n", opts.DepsDir)
	}

	// 将 share/MaaAgentBinary 链接到 deps/bin（若目标已是真实目录则保守跳过）。
	if err := EnsureDirLink(
		filepath.Join(opts.DepsDir, "share", "MaaAgentBinary"),
		filepath.Join(depsBin, "MaaAgentBinary"),
		LinkOptions{SkipIfSrcMissing: true, SkipIfDstNotLink: true},
	); err != nil {
		return changed, err
	}
	if err := EnsureDirLink(depsBin, maafwDest, LinkOptions{}); err != nil {
		return changed, err
	}
	return changed, nil
}

// EnsureMXU 下载并解压 MXU 桌面界面到 install/。
func EnsureMXU(opts SetupOptions, target TargetSpec, versions map[string]string) (bool, error) {
	if !opts.Update && versions["mxu"] == MXUTag && mxuPresent(opts.InstallDir, target) {
		fmt.Printf("[skip] MXU %s 已就绪。\n", MXUTag)
		return false, nil
	}
	upstream := fmt.Sprintf("https://github.com/MaaXYZ/MXU/releases/download/%s/%s", MXUTag, target.MXUAsset)
	archive := filepath.Join(opts.CacheDir, target.MXUAsset)
	fmt.Printf("[mxu] 准备 %s -> %s ...\n", target.MXUAsset, opts.InstallDir)
	if err := DownloadChecked(ResolveURLs(upstream, opts.NoMirror), archive, true); err != nil {
		return false, err
	}
	exclude := map[string]bool{"LICENSE": true, "README.md": true}
	if err := ExtractArchiveFiltered(archive, opts.InstallDir, exclude); err != nil {
		return false, err
	}
	versions["mxu"] = MXUTag
	fmt.Printf("[mxu] 已解压至 %s\n", opts.InstallDir)
	return true, nil
}

func mxuPresent(installDir string, target TargetSpec) bool {
	var cands []string
	switch target.GOOS {
	case "windows":
		cands = []string{"mxu.exe", "MXU.exe"}
	case "darwin":
		cands = []string{"mxu.app/Contents/MacOS/mxu", "MXU.app/Contents/MacOS/MXU", "mxu", "MXU"}
	default:
		cands = []string{"mxu", "MXU"}
	}
	for _, rel := range cands {
		if isFile(filepath.Join(installDir, filepath.FromSlash(rel))) {
			return true
		}
	}
	return false
}

// EnsureOCRModels 检查并补齐 assets/resource/base/model/ocr/{det,rec}.onnx。
func EnsureOCRModels(opts SetupOptions) error {
	ocrDir := filepath.Join(opts.Root, "assets", "resource", "base", "model", "ocr")
	if err := os.MkdirAll(ocrDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", ocrDir, err)
	}
	for _, model := range []string{"det.onnx", "rec.onnx"} {
		dst := filepath.Join(ocrDir, model)
		if st, err := os.Stat(dst); err == nil && !st.IsDir() && st.Size() >= MinOCRBytes {
			continue
		}
		cached := filepath.Join(opts.CacheDir, model)
		fmt.Printf("[ocr] 下载缺失模型 %s ...\n", model)
		if err := DownloadChecked(OCRURLs(model, opts.NoMirror), cached, false); err != nil {
			return err
		}
		if err := CopyFile(cached, dst); err != nil {
			return err
		}
	}
	return nil
}

// SetupWorkspace 执行完整的本地热开发工作区装配（deps/ + install/ + .cache/）。
func SetupWorkspace(opts SetupOptions) error {
	if opts.Root == "" {
		root, err := DetectRepoRoot()
		if err != nil {
			return err
		}
		opts.Root = root
	}
	if opts.InstallDir == "" {
		opts.InstallDir = DefaultInstallDir(opts.Root)
	}
	if opts.DepsDir == "" {
		opts.DepsDir = DefaultDepsDir(opts.Root)
	}
	if opts.CacheDir == "" {
		opts.CacheDir = DefaultCacheDir(opts.Root)
	}
	target, err := DetectPlatform()
	if err != nil {
		return err
	}
	if opts.CleanCache {
		if err := CleanCache(opts.CacheDir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(opts.InstallDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", opts.InstallDir, err)
	}

	versions := ReadVersions(opts.InstallDir)
	stateChanged := false

	maafwChanged, err := EnsureMaaFW(opts, target, versions)
	if err != nil {
		return err
	}
	stateChanged = stateChanged || maafwChanged

	mxuChanged, err := EnsureMXU(opts, target, versions)
	if err != nil {
		return err
	}
	stateChanged = stateChanged || mxuChanged

	if err := EnsureOCRModels(opts); err != nil {
		return err
	}

	buildOpts := BuildOptions{
		Root:       opts.Root,
		InstallDir: opts.InstallDir,
		DepsDir:    opts.DepsDir,
		Version:    opts.Version,
		Debug:      opts.Debug,
	}
	if opts.SkipBuild {
		if err := LinkOrCopyAssets(buildOpts); err != nil {
			return err
		}
	} else {
		if err := BuildAndInstall(buildOpts); err != nil {
			return err
		}
		ver := opts.Version
		if ver == "" {
			ver = "dev-local"
		}
		versions["version"] = ver
		stateChanged = true
	}

	versions["platform"] = target.PlatformID
	versionFile := filepath.Join(opts.InstallDir, VersionFileName)
	if stateChanged || !isFile(versionFile) {
		if err := WriteVersions(opts.InstallDir, versions); err != nil {
			return err
		}
	}

	launcher := filepath.Join(opts.InstallDir, "MaaSilverPalace"+target.ExeExt)
	fmt.Printf("\n[ready] 本地 GUI 工作区已就绪：%s\n", opts.InstallDir)
	fmt.Printf("        完整 MaaFW SDK：%s\n", opts.DepsDir)
	fmt.Printf("        启动器路径：%s\n", launcher)
	if target.GOOS == "windows" {
		fmt.Println("        提示：Windows 下请以管理员身份运行 MaaSilverPalace.exe。")
	}

	if opts.Launch {
		if !isFile(launcher) {
			return fmt.Errorf("launcher binary not found: %s", launcher)
		}
		fmt.Println("[launch] 正在启动 MaaSilverPalace ...")
		cmd := exec.Command(launcher)
		cmd.Dir = opts.InstallDir
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("launch %s: %w", launcher, err)
		}
	}
	return nil
}
