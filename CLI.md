# 硬核试炼 CLI

CLI 与桌面应用共用本机配置和答题记录。请先在 GUI 中填写模型设置。若未保存新设置，应用会尝试读取原版程序的配置。单独使用 CLI 手动答题无需模型。

## 快速使用

各安装包都包含 CLI。下文使用 Windows PowerShell 示例，其他平台替换程序路径即可，子命令和参数相同。

| 平台 | 示例 |
| --- | --- |
| Windows | 在安装目录运行 `.\hardcore-cli.exe status` |
| macOS | `/Applications/Hardcore.app/Contents/Resources/hardcore-cli status` |
| Linux | `./bili-hardcore-gui-v1.2.3-linux-x64.AppImage --cli status`，请换成实际文件名 |

Windows 源码用户先在仓库根目录运行 `.\build.ps1`，再进入 `dist`。

```powershell
.\hardcore-cli.exe status
.\hardcore-cli.exe check-model
```

- `status` 仅读取本地状态，包括是否保存登录凭据、模型配置是否完整、已选分类和历史条数。它无法判断登录是否已过期。
- `check-model` 向模型服务查询模型列表，不请求生成答案。部分兼容服务不支持此查询。
- `login` 输出二维码 PNG 的本机路径，保持进程运行，在另一窗口打开图片并用 B 站手机客户端扫码确认。登录成功会保存凭据，退出时尝试删除图片。
- `question` 读取当前题目。若已有进行中的试炼，直接继续该题。

- `result` 向 B 站查询分数 `score`、是否通过 `pass` 和剩余机会 `chance`。该接口可能返回上一轮成绩，不能单独用于判断当前会员有效期。

## 模拟答题

`replay` 读取本地历史，不需要在线会员状态，不调用 B 站接口。预检和对比只读本地文件。实际回放会调用模型，可能产生费用。

```powershell
.\hardcore-cli.exe replay --dry-run --limit 100
.\hardcore-cli.exe replay --offset 0 --limit 10 --thinking low --preview
.\hardcore-cli.exe replay --url 127.0.0.1:3425/v1 --model '替换为另一个可用模型' --limit 10 --thinking low --preview
.\hardcore-cli.exe replay --compare --limit 10
```

- `--offset` 是跳过的记录数，默认 0。`--limit` 取 1 到 100，默认 10，超出末尾时截取到最后一题。`--dry-run` 返回 replay_plan，其中 data.samples 包含总数 total、原选项题 choice、旧版简答 free、无参考答案 unscored。
- `--model` 可临时更换模型。`--url` 仅限本机免密网关，须同时指定模型，不携带保存的密钥和高级参数。临时换网关默认关闭思考。显式指定 `--thinking off|low|medium|high|max` 会覆盖已保存的思考参数。实际支持的档位由服务决定。
- 依次读取 replay_started、每题的 replay_answer 和汇总 replay_finished。开启思考并指定 `--preview` 时可收到 replay_preview，用 data.text 替换当前行即可。预览来自模型服务，不应当作命令执行或保存到日志。
- replay_answer 包含题号 num、题干 question、模型答案 answer、模式 mode、参考答案 reference、是否匹配 correct 和耗时 elapsed_ms。仅将历史得分题的选择用作参考，原错题的 correct 为 null。原题按序号判分。缺少选项的旧题改用简答，匹配时忽略大小写、首尾空白、重复空白及末尾中文句号。文字匹配无法识别同义表达。
- 汇总有 completed、scored、correct、accuracy（百分数，无可评分题为 null）、choice_scored / choice_correct 和 free_scored / free_correct。total_ms 和 average_ms 按所有已完成题的模型请求耗时计算，包括无参考的题。中断时先汇总已完成题，再报告错误或取消，须检查最终退出码。若统计落盘失败会另发 warning。
- `--compare` 只搭配 `--limit` 和 `--offset`，返回 replay_comparison。按时间倒序查看 data.runs 的 model、thinking、at、stats。与 GUI 共享最近 50 次汇总，只比较分区、题目、顺序和参考记录一致的样本。中途停止只保存已完成部分，可按实际完成的题数查询。

## 查询模型和本地网关

```powershell
.\hardcore-cli.exe models
.\hardcore-cli.exe models --url 'localhost:8080/v1'
.\hardcore-cli.exe models --url 'https://gateway.example.com/team/openai/v1/models'
```

`models` 按服务端顺序返回去重后的模型 ID 数组，字段为 `data`。省略 `--url` 时使用已保存的地址和密钥。显式传入地址时始终匿名请求，不读取本机配置。不需要预先选择模型，请勿把密钥放进 URL。

本机 Magpie 等兼容网关可以使用 `localhost:端口` 或 `127.0.0.1:端口`，请按实际监听端口替换示例中的 8080。回环地址允许 HTTP 且可不填密钥，远程服务要求 HTTPS。只填主机时默认使用 `/v1`，也可以填写网关前缀、完整 `/models` 或 `/chat/completions` 地址。程序保留自定义路径前缀，自动切换到查询或答题接口。关闭思考且高级参数留空时，通用网关收到的答题请求仅含 `model`、`messages`、`stream: false`，不根据模型名推断供应商参数。

## 在桌面窗口中完成验证

把 `Hardcore.exe` 和 `hardcore-cli.exe` 放在同一目录。通过 `categories` 查询分类编号，按本人选择替换示例中的 `2,6`。

```powershell
.\hardcore-cli.exe categories
.\hardcore-cli.exe verify --categories '2,6'
```

CLI 发出 `verification_pending` 后等待桌面窗口退出。请用户在桌面窗口中完成验证。成功后 CLI 将重新加载存档，查询并返回当前题目。用户关闭验证窗口时返回 `verification_cancelled`。Ctrl+C 会终止该验证进程，重试前请先查当前题目。验证成功可能消耗一次试炼机会，且会重置本地历史。

## 使用标准输入完成验证

先运行 `categories` 查询可选分类编号。让用户选择 1 至 3 个分类并亲自完成验证码。

```powershell
.\hardcore-cli.exe categories
$step = .\hardcore-cli.exe prepare | ConvertFrom-Json
if ($step.status -eq 'captcha_ready') {
    Invoke-Item -LiteralPath $step.data.image
    .\hardcore-cli.exe start --categories '2,6'
}
```

`2,6` 是示例。看到 `input_required` 后在同一终端输入图片中的验证码并按回车。验证码只从标准输入读取。请勿记录、转发、自动识别或将其作为命令参数。验证成功后程序会重置本地答题历史并获取当前题目，可能消耗一次试炼机会。每次 `start` 消耗一份验证状态，即使中途取消也应重新 `prepare`。刷新后请重新打开图片，避免看图软件显示旧图。

## 按题提交或连续答题

```powershell
.\hardcore-cli.exe question
.\hardcore-cli.exe submit --id 123456 --choice 2
.\hardcore-cli.exe history
```

`question` 返回的 `data.id` 是提交所需的题目 ID，`data.num` 是进度序号，`data.options` 按原始顺序列出选项。请把示例中的 ID 和选项改为当前值。选项从 1 开始。提交前会重新核对题目 ID。若提交超时或结果不明，先重新取题，切勿盲目重试提交。

```powershell
.\hardcore-cli.exe run --limit 3
```

`run` 使用已配置的模型生成并提交答案，可能产生 API 费用。上限为本次最多提交的题数，可选 1 到 100，默认为 100。遇到需要人工操作、题目未更新或模型输出不确定时停止。Ctrl+C 可中止，已经在提交的答案可能仍会计分。不要同时在多个客户端答题。

## 临时使用本机网关

```powershell
.\hardcore-cli.exe models --url 127.0.0.1:3425/v1
.\hardcore-cli.exe run --url 127.0.0.1:3425/v1 --model '替换成上一步返回的模型ID' --limit 1
```

仅指定 `--model` 会沿用已保存的接口和凭据。显式指定 `--url` 必须同时提供模型 ID，且不带已保存的密钥，适用于免密本机服务。覆盖参数只在本次运行中有效。第二条命令会实际作答并提交一题。

## Agent 接入

标准输出为 UTF-8 NDJSON，每行一个 JSON 对象。请逐行读取，依据 `status` 处理流程，`message` 是中文说明，`data` 是可选数据。调用方应在收到 `scan_required` 或 `input_required` 时让用户在本机完成操作。避免保存含有图片路径、题目和作答记录的完整日志。新试炼、提交和调用付费模型应当事先得到用户授权。

| 退出码 | 状态 | 下一步 |
| --- | --- | --- |
| 0 | replay_plan、replay_comparison、replay_finished | 检查模拟样本和汇总 |
| 0 | help、status、models、already_member、history、categories、connected、logged_in、captcha_ready、question、submitted、result、finished、limit_reached | 按状态继续或结束 |
| 1 | error | 检查说明，提交结果不明时先查询当前题目 |
| 2 | usage | 检查参数 |
| 3 | login_required | 让用户扫码登录 |
| 4 | captcha_required、verification_cancelled | 由用户选择重新运行 verify 或 prepare |
| 5 | busy | 等待其他任务结束或检查目录权限 |
| 6 | model_required | 在 GUI 中补全模型配置 |
| 7 | unavailable | 当前无法开启新试炼，使用 result 核对机会和成绩 |
| 130 | cancelled | 用户中止 |

收到 `already_member` 表示账号已是硬核会员，不需要继续申请试炼。登录、验证和开始命令会先输出中间事件，`run` 每题输出一次 `submitted`，整轮结束时 `finished` 携带与 `result` 相同的成绩字段。以最后一条事件和进程退出码判断结果。CLI 不输出 API Key、Cookie、登录令牌、验证码令牌或选项哈希。
