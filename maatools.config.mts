// Maa Support Extension (MSE) 与 @nekosu/maa-checker 工作区配置。
// 无需安装 Node 依赖即可被 VS Code 的 nekosu.maa-support 扩展直接加载。
// 使用说明：
//   1. 先运行一次 `go run ./tools/setup`（或 VS Code 任务「Prepare Workspace」），装配完整 deps/ 与 install/；
//      修改 Go 代码后运行 `go run ./tools/setup/build`（或任务「Build & Install」）；
//   2. 在 MSE 面板中选择资源根目录 `assets/interface.json`（与 install/interface.json 硬链接同步），并将 MaaFramework 版本切换至 6.0.x；
//   3. 如需 Go Delve 断点调试 CustomAction / CustomRecognition，可在 .vscode/launch.json 中使用 `launch-go-agent`，
//      或在本机新建 .vscode/mse_config.json（已加入 .gitignore）：
//      { "agent.debug": { "agent/maasp": "launch-go-agent" } }
export default {
  interfacePath: 'assets/interface.json',
  maaVersion: '6.0.0',
  vscode: {
    agents: {
      'agent/maasp': 'launch-go-agent',
    },
  },
}
