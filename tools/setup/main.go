// Command setup 一键装配 MaaSilverPalace 本地热开发工作区（deps/ + install/ + .cache/），对齐 MaaEnd setup-workspace。
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ArsvineZhu/MaaSilverPalace/tools/setup/workenv"
)

func main() {
	var opts workenv.SetupOptions
	flag.StringVar(&opts.InstallDir, "dir", "", "目标工作区目录（默认 install）")
	flag.StringVar(&opts.DepsDir, "deps-dir", "", "完整 MaaFramework SDK 目录（默认 deps）")
	flag.StringVar(&opts.CacheDir, "cache-dir", "", "下载缓存目录（默认 .cache）")
	flag.BoolVar(&opts.Update, "update", false, "强制重新下载并刷新 MXU 与 MaaFramework")
	flag.BoolVar(&opts.NoMirror, "no-mirror", false, "跳过国内镜像，直连 GitHub 源站")
	flag.BoolVar(&opts.CleanCache, "clean-cache", false, "装配前清空下载缓存目录")
	flag.BoolVar(&opts.SkipBuild, "skip-build", false, "跳过 Go 二进制编译，仅刷新依赖与资产链接")
	flag.BoolVar(&opts.Debug, "debug", false, "禁用优化并保留调试符号，便于 Delve 断点调试")
	flag.StringVar(&opts.Version, "version", "", "覆盖本地构建版本号（默认 dev-local）")
	flag.BoolVar(&opts.Launch, "launch", false, "装配完成后直接启动 MaaSilverPalace")
	flag.Parse()

	if err := workenv.SetupWorkspace(opts); err != nil {
		fmt.Fprintf(os.Stderr, "[error] %v\n", err)
		os.Exit(1)
	}
}
