// Package workenv 提供 MaaSilverPalace 本地热开发工作区（install/、deps/、.cache/）的纯 Go 装配与构建原语。
package workenv

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const (
	// MXUTag 为当前锁定的 MXU 桌面界面发布标签。
	MXUTag = "v2.13.1"
	// MaaFWTag 为当前锁定的 MaaFramework SDK 发布标签。
	MaaFWTag = "v6.0.0"
	// OCRCommit 为锁定的 MaaCommonAssets OCR 模型提交哈希。
	OCRCommit = "dabcd4681ac990dc4361de26416d986abd80e4aa"
	// MinOCRBytes 为 OCR ONNX 模型最小完整性体积阈值。
	MinOCRBytes int64 = 512 * 1024
	// VersionFileName 为 install/ 目录下记录组件版本的状态文件名。
	VersionFileName = "version.json"
	// UserAgent 为下载上游发布包时携带的客户端标识。
	UserAgent = "MaaSilverPalace-setup/1.0"
)

// TargetSpec 描述单个目标平台的 Go 编译参数与上游发布包文件名。
type TargetSpec struct {
	PlatformID string
	GOOS       string
	GOARCH     string
	ExeExt     string
	LibName    string
	MXUAsset   string
	MaaFWAsset string
}

// Targets 列出受支持的目标平台规范。
var Targets = map[string]TargetSpec{
	"win-x86_64": {
		PlatformID: "win-x86_64",
		GOOS:       "windows",
		GOARCH:     "amd64",
		ExeExt:     ".exe",
		LibName:    "MaaFramework.dll",
		MXUAsset:   "MXU-win-x86_64-" + MXUTag + ".zip",
		MaaFWAsset: "MAA-win-x86_64-" + MaaFWTag + ".zip",
	},
	"win-aarch64": {
		PlatformID: "win-aarch64",
		GOOS:       "windows",
		GOARCH:     "arm64",
		ExeExt:     ".exe",
		LibName:    "MaaFramework.dll",
		MXUAsset:   "MXU-win-aarch64-" + MXUTag + ".zip",
		MaaFWAsset: "MAA-win-aarch64-" + MaaFWTag + ".zip",
	},
	"linux-x86_64": {
		PlatformID: "linux-x86_64",
		GOOS:       "linux",
		GOARCH:     "amd64",
		ExeExt:     "",
		LibName:    "libMaaFramework.so",
		MXUAsset:   "MXU-linux-x86_64-" + MXUTag + ".tar.gz",
		MaaFWAsset: "MAA-linux-x86_64-" + MaaFWTag + ".zip",
	},
	"linux-aarch64": {
		PlatformID: "linux-aarch64",
		GOOS:       "linux",
		GOARCH:     "arm64",
		ExeExt:     "",
		LibName:    "libMaaFramework.so",
		MXUAsset:   "MXU-linux-aarch64-" + MXUTag + ".tar.gz",
		MaaFWAsset: "MAA-linux-aarch64-" + MaaFWTag + ".zip",
	},
	"macos-arm64": {
		PlatformID: "macos-arm64",
		GOOS:       "darwin",
		GOARCH:     "arm64",
		ExeExt:     "",
		LibName:    "libMaaFramework.dylib",
		MXUAsset:   "MXU-macos-aarch64-" + MXUTag + ".tar.gz",
		MaaFWAsset: "MAA-macos-aarch64-" + MaaFWTag + ".zip",
	},
	"macos-x86_64": {
		PlatformID: "macos-x86_64",
		GOOS:       "darwin",
		GOARCH:     "amd64",
		ExeExt:     "",
		LibName:    "libMaaFramework.dylib",
		MXUAsset:   "MXU-macos-x86_64-" + MXUTag + ".tar.gz",
		MaaFWAsset: "MAA-macos-x86_64-" + MaaFWTag + ".zip",
	},
}

// DetectRepoRoot 从当前工作目录向上查找包含 go.mod 与 assets/interface.json 的仓库根目录。
func DetectRepoRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	dir := cwd
	for range 8 {
		if isFile(filepath.Join(dir, "go.mod")) && isFile(filepath.Join(dir, "assets", "interface.json")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("cannot locate repository root from %s", cwd)
}

// DetectPlatform 返回当前宿主机的平台规范。
func DetectPlatform() (TargetSpec, error) {
	return ResolveTarget(runtime.GOOS, runtime.GOARCH)
}

// ResolveTarget 将操作系统与架构名（兼容 win/macos/x86_64/aarch64 等别名）解析为 TargetSpec。
func ResolveTarget(goos, goarch string) (TargetSpec, error) {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	switch goos {
	case "win", "windows":
		goos = "windows"
	case "mac", "macos", "darwin":
		goos = "darwin"
	case "linux":
		goos = "linux"
	default:
		return TargetSpec{}, fmt.Errorf("unsupported target os: %s", goos)
	}
	switch goarch {
	case "x86_64", "amd64", "x64":
		goarch = "amd64"
	case "aarch64", "arm64":
		goarch = "arm64"
	default:
		return TargetSpec{}, fmt.Errorf("unsupported target arch: %s", goarch)
	}
	for _, spec := range Targets {
		if spec.GOOS == goos && spec.GOARCH == goarch {
			return spec, nil
		}
	}
	return TargetSpec{}, fmt.Errorf("unsupported platform combination: %s/%s", goos, goarch)
}

// DefaultInstallDir 返回默认本地热开发工作区目录（<root>/install）。
func DefaultInstallDir(root string) string {
	return filepath.Join(root, "install")
}

// DefaultDepsDir 返回完整 MaaFramework SDK 目录（<root>/deps）。
func DefaultDepsDir(root string) string {
	return filepath.Join(root, "deps")
}

// DefaultCacheDir 返回默认下载缓存目录（<root>/.cache）。
func DefaultCacheDir(root string) string {
	return filepath.Join(root, ".cache")
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
