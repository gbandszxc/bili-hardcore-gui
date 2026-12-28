# 硬核试炼

一个用 Go 和 [MyGo Native UI](https://mygo.run/zh/docs) 写的 B 站硬核会员答题工具，支持 Windows、macOS 和 Linux，带桌面界面和给 Agent 用的命令行。

先谢谢 [Karben233/bili-hardcore](https://github.com/Karben233/bili-hardcore)。今年再用时碰到了接口报错，看起来原项目也有段时间没更新了。正好赶上圣诞节 Codex 额度重置，就想着顺手修一修。

结果 Rust 一编译，机箱风扇就开始抢戏，前台打游戏都嫌吵。于是换成编译打包更快的 Go，顺手用 MyGo 把终端界面也改成了原生 GUI。

## 这版改了什么

- **桌面答题**　选中的分类会高亮，验证码放大显示。可以手动作答，也可以交给 AI，中途暂停后还能继续。已是硬核会员时直接显示身份和成绩。
- **答题记录**　AI 选定答案时会高亮该选项。答题中也能打开记录，按答对、答错筛选，查看每道题的全部选项和实际选择。旧记录若未保存选项，只显示当时选择的答案。
- **模型设置**　兼容 Chat Completions，预置 DeepSeek、硅基流动等服务。点「Magpie 本机」就能拉取模型列表，支持模糊搜索、思考深度和高级 JSON 参数。模型返回思考内容时，界面会滚动显示一行。
- **[模拟答题](docs/replay.md)**　用同一组历史题比较模型的表现和耗时，不向 B 站提交。当前账号在本机至少要有一条真实试炼记录。缺少选项的旧题按简答文字匹配，原错题只计时。
- **[Agent CLI](docs/cli.md)**　可用命令行查询进度、[接手续答和逐题提交](docs/trial.md)，也可以模拟对比模型。结果逐行输出 JSON。扫码、验证码和密钥由本人处理。

## 安装与更新

从 [GitHub Releases](https://github.com/gbandszxc/bili-hardcore-gui/releases/latest) 选择安装包。每个包都包含桌面应用和 CLI。

| 系统 | 架构 | 安装方式 |
| --- | --- | --- |
| Windows | x64、ARM64 | 运行对应的 NSIS 安装程序 `-setup.exe` |
| macOS | ARM64、Universal | 打开 DMG，将 Hardcore.app 拖入「应用程序」。Intel Mac 选择 Universal |
| Linux | x86_64 | 将 AppImage 保存在可写目录，授予执行权限后启动。桌面需要 GTK 3 |

点窗口底部的「检查更新」查看同一平台、同一架构的新版。Universal 版会继续使用 Universal 包。确认后在应用内下载，可查看进度和速度，也可中途取消。校验通过后，Windows 会打开安装向导，macOS 和 Linux 会替换应用并重新启动。安装目录需要可写。旁边的 GitHub 图标可以单独打开源码仓库。

正式试炼使用非官方接口，需要 Lv.6 账号。自动答题和模拟会把题目发送给选定的模型服务，可能产生费用。登录信息、模型配置和答题记录保存在本机。Windows 沿用 DPAPI 加密。macOS 和 Linux 使用 AES-256-GCM，密钥位于用户配置目录的 `BiliHardcoreGUI/state.key`，权限为 `0600`。请妥善保护整个目录，丢失密钥无法恢复已有数据，能够读取密钥和数据的人也能解密。

## 本地开发

在 Windows 上安装 Go，在项目根目录用 PowerShell 7.4 或更高版本构建并启动。

```powershell
.\dev.ps1 build
.\dist\Hardcore.exe
```

两个可执行文件请放在一起，方便 CLI 唤起验证窗口。更多开发命令见 `.\dev.ps1 -h`。

macOS 上用 `./dev.sh`，子命令与 PowerShell 版一致。`./dev.sh build` 构建本机的 `dist/Hardcore` 和 `dist/hardcore-cli`，可用 `./dev.sh run` 从源码启动，或用 `./dev.sh cli status` 调用上次构建的 CLI。

两个脚本都支持 `check`（检查 Go 格式并运行 `go vet`）、`test`（不复用缓存的离线测试）和 `build`（测试、静态分析并构建 GUI 和 CLI）。

用 `.\dev.ps1 preview-update` 离线预览检查更新、下载进度、取消和失败重试。也可运行 `go run -tags debug ./cmd/hardcore --preview-update`。预览不会读取账号配置、联网或安装软件。

根目录的 [mygo.json](mygo.json) 统一管理应用版本号、标识、入口、图标和各平台的打包格式。应用用 `mygo.App.Version()` 获取版本。直接用 `go run` 启动时，版本号取自编译时嵌入的同一份配置。

## 发版

[Release 工作流](.github/workflows/release.yml) 仅支持手动触发。推送分支或标签都不会自动发版。

1. 将 [mygo.json](mygo.json) 的 `version` 字段改为要发布的版本号，如 `"1.2.3"`，不带 `v`，随代码提交并推送。
2. 打开 [Actions → Release](https://github.com/gbandszxc/bili-hardcore-gui/actions/workflows/release.yml)，点 **Run workflow**，选择要发布的分支并确认。
3. 工作流在本次选定的提交上创建 `v1.2.3` 标签，随后并行测试、打包。五个目标全部通过后，工作流签署 `update.json`，将它和五个安装包上传到草稿，上传完成后公开 Release。

构建中断时可在同一次运行中重试失败任务。标签已指向同一提交时可复用，指向其他提交或该版本已发布时流程会停止。若需要修改代码后重新发版，请更新 `mygo.json` 的 `version`，工作流不会移动旧标签。

仓库 Actions Secret `MYGO_UPDATE_PRIVATE_KEY` 保存 Base64 Ed25519 私钥，必须与 [内置更新公钥](internal/update/manifest.go) 配对，请勿提交到仓库。Windows 未配置 Authenticode，macOS 使用临时签名，未做 Apple 公证。

更新检查直接读取 GitHub 网页地址 `/releases/latest/download/update.json`，不依赖 GitHub API。客户端先验证清单签名，再比较版本号，最后按清单校验下载文件的字节数和 SHA-256。第一个包含签名清单的正式版发布前，检查时会提示暂未提供更新文件。

使用 [PowerShell 打包脚本](packaging/build.ps1) 时需要 PowerShell 7.4 及以上版本和 `go.mod` 指定的 Go 工具链。在 Windows 上运行 `.\packaging\build.ps1 -Target windows-x64`，MyGo 直接读取根目录的 `mygo.json`。其他目标为 `windows-arm64`、`macos-arm64`、`macos-universal`、`linux-x64`。DMG 在 macOS 上制作，AppImage 在 Linux 上制作。打包脚本独立使用 MyGo CLI v1.0.0-beta.17，应用运行库保持 v0.11.1。

### 在 Mac 上备用发版

准备 Go、Xcode 命令行工具、`jq`、`gh`、NSIS（`makensis`）和 7-Zip（`7zz`）。登录有仓库写入权限的 GitHub 账号，启动能运行 Linux x64 容器的本地 Docker 引擎。脚本会在 Debian 容器中验证 AppImage 解包后的 CLI。

提交并推送版本号和代码，保持工作区干净。由 Agent 将本次改动概括为简短的中文说明，写入 `tmp/release-notes.md`。无需再触发 Actions。

```sh
./packaging/release.sh tmp/release-notes.md
```

脚本从当前提交导出源码，完成离线测试、静态检查、五个安装包的构建和验证。签名时默认读取 `~/Library/Application Support/mygo/update-keys/mygo-update.key`。也可用 `MYGO_UPDATE_KEY_FILE` 指定文件，或沿用 Actions 的 `MYGO_UPDATE_PRIVATE_KEY` 环境变量。

五个安装包和签名清单保存在 `dist/`。脚本推送对应标签，将六个文件上传到 GitHub 草稿，逐个核对 SHA-256 后公开发布。中断后可在同一提交上重试。只需本机打包时，运行 `./packaging/build.sh`，不会签署更新清单、推送标签或上传文件。

[MIT 许可](LICENSE)
