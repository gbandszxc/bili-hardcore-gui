# 硬核试炼 Agent 指南

## 文档地图

桌面端使用 Go 和 MyGo Native UI，支持 Windows、macOS 和 Linux。

MyGo 是 AI Native 框架。查阅最新写法时，优先从 [官方中文文档](https://mygo.run/zh/docs) 按主题浏览，或在 [llms.txt](https://mygo.run/llms.txt) 中按组件名或功能查找对应的 Markdown 文档。

| 文档路径 | 作用 | 更新时机 |
| --- | --- | --- |
| [README.md](README.md) | 了解功能、安装和更新应用 | 用户可见功能、支持平台或安装方式变化 |
| [docs/cli.md](docs/cli.md) | 调用 CLI、查询模型、解析事件和退出码 | 程序路径、网关规则或输出协议变化 |
| [docs/replay.md](docs/replay.md) | 回放历史题、比较模型、报告得分 | 回放参数、样本选择或评分规则变化 |
| [docs/trial.md](docs/trial.md) | 登录验证、续答、提交和查分 | 试炼流程、人工操作或异常处理变化 |
| [README.md#本地开发](README.md#本地开发) | 启动、检查、测试和构建 | 开发依赖、脚本或构建产物变化 |
| [README.md#发版](README.md#发版) | 通过 Actions 或在 Mac 上发版 | 版本管理、打包、签名或发布流程变化 |

## 开发与提交

- 在仓库根目录使用 `./dev.sh`（macOS）或 `.\dev.ps1`（Windows）。修改代码后运行 `check` 和 `test`，需要更新可执行文件时运行 `build`。修改脚本时同步更新帮助并保留退出码。
- 查 MyGo 用法时优先看[中文文档](https://mygo.run/zh/docs)或 [llms.txt](https://mygo.run/llms.txt)。采用示例前核对 [go.mod](go.mod) 的运行库版本和 [packaging/](packaging/) 指定的 CLI 版本。
- 保持函数短小、命名清晰。只为源码无法体现的外部契约写简短注释。
- 只为易回归的复杂逻辑或交互提交可复用测试。其余检查用静态分析或一次性验证。自动化测试用隔离配置和模拟服务，禁止提交真实答案或调用计费模型。
- 临时脚本、截图、日志、样本和一次性验证材料放在 `tmp/`。不要提交凭据、密钥、答题记录、二维码、验证码图片或构建产物。
- 提交格式为 `类型(范围): 中文说明改动和原因`，范围可省略。类型用 `feat`、`fix`、`refactor`、`docs`、`style`、`chore`、`perf` 或 `test`。
