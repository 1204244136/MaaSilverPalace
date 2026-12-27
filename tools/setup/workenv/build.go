package workenv

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/ArsvineZhu/MaaSilverPalace/internal/catalog"
)

// BuildOptions 控制纯 Go 本地构建与资产挂载（对齐 MaaEnd build-and-install 语义）。
type BuildOptions struct {
	Root       string
	InstallDir string
	DepsDir    string
	TargetOS   string
	TargetArch string
	Version    string
	CI         bool
	Debug      bool
}

// LinkOrCopyAssets 将仓库资产挂接或复制到 install/ 目录，并保留 MaaSP 安全挂载策略：
//   - resource/、data/、locales/interface/：开发模式建目录链接，--ci 模式实体复制；
//   - locales/：保持真实目录并实体拷贝 logo.png（满足 MXU update_tray_icon 路径安全校验）；
//   - config/：保持真实目录（防 MXU 运行期配置污染仓库），仅硬链（或复制）registry.toml；
//   - interface.json：开发模式默认硬链 assets/interface.json，--ci 或显式传入版本时经 catalog 编译输出。
func LinkOrCopyAssets(opts BuildOptions) error {
	if err := os.MkdirAll(opts.InstallDir, 0o755); err != nil {
		return fmt.Errorf("mkdir install dir %s: %w", opts.InstallDir, err)
	}
	linkOrCopyDir := func(src, dst string) error {
		if opts.CI {
			return CopyDir(src, dst)
		}
		return EnsureDirLink(src, dst, LinkOptions{})
	}
	linkOrCopyFile := func(src, dst string) error {
		if opts.CI {
			return CopyFile(src, dst)
		}
		return EnsureFileLink(src, dst)
	}

	if err := linkOrCopyDir(filepath.Join(opts.Root, "assets", "resource"), filepath.Join(opts.InstallDir, "resource")); err != nil {
		return err
	}
	if err := linkOrCopyDir(filepath.Join(opts.Root, "data"), filepath.Join(opts.InstallDir, "data")); err != nil {
		return err
	}

	// locales/ 保持真实目录并实体拷贝 logo.png，仅将 interface/ 挂接为链接以保持文案热重载。
	localesDir := filepath.Join(opts.InstallDir, "locales")
	if IsDirLink(localesDir) {
		if err := RemoveDirOrLink(localesDir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(localesDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", localesDir, err)
	}
	logoSrc := filepath.Join(opts.Root, "assets", "locales", "logo.png")
	if isFile(logoSrc) {
		if err := CopyFile(logoSrc, filepath.Join(localesDir, "logo.png")); err != nil {
			return err
		}
	}
	if err := linkOrCopyDir(filepath.Join(opts.Root, "assets", "locales", "interface"), filepath.Join(localesDir, "interface")); err != nil {
		return err
	}

	// config/ 保持真实目录，防止 MXU 运行期写入 maa_option.json / maa_pi_config.json 污染 Git 仓库。
	cfgDir := filepath.Join(opts.InstallDir, "config")
	if IsDirLink(cfgDir) {
		if err := RemoveDirOrLink(cfgDir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", cfgDir, err)
	}
	if err := linkOrCopyFile(filepath.Join(opts.Root, "config", "registry.toml"), filepath.Join(cfgDir, "registry.toml")); err != nil {
		return err
	}

	// interface.json：开发模式默认直接硬链源码（与 MaaEnd 一致）；CI 或覆盖版本时经 catalog 确定性编译输出。
	srcIface := filepath.Join(opts.Root, "assets", "interface.json")
	dstIface := filepath.Join(opts.InstallDir, "interface.json")
	if opts.CI || opts.Version != "" {
		if err := catalog.CompileOrCheck(srcIface, dstIface, false, opts.Version); err != nil {
			return fmt.Errorf("compile interface.json: %w", err)
		}
	} else if err := EnsureFileLink(srcIface, dstIface); err != nil {
		return err
	}

	for _, name := range []string{"README.md", "LICENSE"} {
		src := filepath.Join(opts.Root, name)
		if isFile(src) {
			if err := linkOrCopyFile(src, filepath.Join(opts.InstallDir, name)); err != nil {
				return err
			}
		}
	}

	if err := ensureMaaFWLinks(opts); err != nil {
		return err
	}
	fmt.Println("[link] 已同步 resource / data / locales/interface / interface.json / config/registry.toml。")
	return nil
}

func ensureMaaFWLinks(opts BuildOptions) error {
	if opts.CI {
		return nil
	}
	depsDir := opts.DepsDir
	if depsDir == "" {
		depsDir = DefaultDepsDir(opts.Root)
	}
	depsBin := filepath.Join(depsDir, "bin")
	maafwDest := filepath.Join(opts.InstallDir, "maafw")
	if isDir(depsBin) {
		agentBinSrc := filepath.Join(depsDir, "share", "MaaAgentBinary")
		agentBinDst := filepath.Join(depsBin, "MaaAgentBinary")
		if err := EnsureDirLink(agentBinSrc, agentBinDst, LinkOptions{
			SkipIfSrcMissing: true,
			SkipIfDstNotLink: true,
		}); err != nil {
			return err
		}
		return EnsureDirLink(depsBin, maafwDest, LinkOptions{})
	}
	if !pathExists(maafwDest) {
		if err := os.MkdirAll(maafwDest, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", maafwDest, err)
		}
		fmt.Println("[warn] 尚未检测到 deps/bin，已创建空 install/maafw/ 目录；请先运行 `go run ./tools/setup` 安装 MaaFramework SDK。")
	}
	return nil
}

// BuildGoBinaries 使用 CGO_ENABLED=0 编译 maasp 与 MaaSilverPalace 启动器至 install/。
func BuildGoBinaries(opts BuildOptions) error {
	target, err := ResolveTarget(opts.TargetOS, opts.TargetArch)
	if err != nil {
		return err
	}
	version := opts.Version
	if version == "" {
		version = "dev-local"
	}

	ldflags := "-X github.com/ArsvineZhu/MaaSilverPalace/internal/contract.Build=" + version
	if opts.CI {
		ldflags = "-s -w " + ldflags
	} else if !opts.Debug {
		ldflags = "-s -w " + ldflags
	}

	agentOut := filepath.Join(opts.InstallDir, "agent", "maasp"+target.ExeExt)
	launcherOut := filepath.Join(opts.InstallDir, "MaaSilverPalace"+target.ExeExt)
	if err := os.MkdirAll(filepath.Dir(agentOut), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(agentOut), err)
	}

	goBin := findGoBin(opts.Root)
	env := append(os.Environ(),
		"GOOS="+target.GOOS,
		"GOARCH="+target.GOARCH,
		"CGO_ENABLED=0",
	)

	fmt.Printf("[build] 正在编译 Go 运行时 (platform=%s, version=%s, CGO_ENABLED=0) ...\n", target.PlatformID, version)
	targets := []struct {
		pkg string
		out string
	}{
		{pkg: "./cmd/maasp", out: agentOut},
		{pkg: "./cmd/launcher", out: launcherOut},
	}
	for _, item := range targets {
		args := []string{"build", "-trimpath"}
		if opts.Debug {
			args = append(args, "-gcflags=all=-N -l")
		}
		args = append(args, "-ldflags="+ldflags, "-o", item.out, item.pkg)
		cmd := exec.Command(goBin, args...)
		cmd.Dir = opts.Root
		cmd.Env = env
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s failed (若提示文件被占用，请先关闭正在运行的 MaaSilverPalace / MXU 窗口): %w", item.pkg, err)
		}
		if runtime.GOOS != "windows" && target.GOOS != "windows" {
			_ = os.Chmod(item.out, 0o755)
		}
		fmt.Printf("  -> %s\n", item.out)
	}
	return nil
}

// BuildAndInstall 执行资产挂载/复制并编译 Go 运行时二进制（对标 MaaEnd build-and-install）。
func BuildAndInstall(opts BuildOptions) error {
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
	if err := LinkOrCopyAssets(opts); err != nil {
		return err
	}
	return BuildGoBinaries(opts)
}

func findGoBin(root string) string {
	for _, cand := range []string{
		filepath.Join(root, ".toolchains", "go", "bin", "go"),
		filepath.Join(filepath.Dir(root), ".toolchains", "go", "bin", "go"),
	} {
		if isFile(cand) {
			return cand
		}
		if isFile(cand + ".exe") {
			return cand + ".exe"
		}
	}
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	return "go"
}
