// Command build 仅执行本地 Go 运行时编译与资产链接/复制（对齐 MaaEnd build-and-install）。
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ArsvineZhu/MaaSilverPalace/tools/setup/workenv"
)

func main() {
	var opts workenv.BuildOptions
	flag.StringVar(&opts.InstallDir, "dir", "", "目标工作区目录（默认 install）")
	flag.StringVar(&opts.DepsDir, "deps-dir", "", "完整 MaaFramework SDK 目录（默认 deps）")
	flag.StringVar(&opts.TargetOS, "os", "", "目标操作系统（windows/linux/darwin，默认本机）")
	flag.StringVar(&opts.TargetArch, "arch", "", "目标架构（amd64/arm64/x86_64/aarch64，默认本机）")
	flag.StringVar(&opts.Version, "version", "", "覆盖本地构建版本号（默认 dev-local）")
	flag.BoolVar(&opts.CI, "ci", false, "CI 复制模式（不建链接，实体复制资产并裁剪调试符号）")
	flag.BoolVar(&opts.Debug, "debug", false, "禁用优化并保留调试符号，便于 Delve 断点调试")
	flag.Parse()

	if err := workenv.BuildAndInstall(opts); err != nil {
		fmt.Fprintf(os.Stderr, "[error] %v\n", err)
		os.Exit(1)
	}
}
