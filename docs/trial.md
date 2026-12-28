# 正式试炼

先按 [CLI 使用说明](cli.md)选择程序并了解事件和退出码。仅测试模型时用[模拟答题](replay.md)。正式试炼需要 Lv.6 账号，开始新一轮或提交答案前确认用户已授权。

## 检查能否续答

1. 运行 `status` 查看本机登录、模型和记录状态，再用 `question` 查询当前题目。
2. 收到 `login_required` 时运行 `login`，保持进程运行，在另一窗口打开输出路径指向的二维码 PNG，由用户用 B 站手机客户端扫码确认。登录成功后程序保存凭据，退出时尝试删除图片。重新运行 `question`。
3. 收到 `question` 直接[答题](#答题)。仅在返回 `captcha_required` 且用户要开始新一轮时验证。收到 `already_member` 或 `finished` 时转到[结束与查分](#结束与查分)。

## 在桌面窗口中验证

验证成功可能消耗一次试炼机会，并会重置本地答题历史。将 GUI 和 CLI 放在同一目录。先查分类，让用户选择 1 至 3 个，再用实际编号替换示例中的 `2,6`。

```powershell
.\hardcore-cli.exe categories
.\hardcore-cli.exe verify --categories '2,6'
```

收到 `verification_pending` 后等待用户本人完成验证，不代填验证码。成功后 CLI 重新加载存档并返回当前题目。用户关闭窗口时收到 `verification_cancelled`，立即停止，不重复拉起。Ctrl+C 会终止验证进程，重试前先查当前题目。

## 答题

每次只选一种模式，不在多个客户端同时答题。用户要求暂停时立即中止。若提交超时或结果不明，先用 `question` 和 `result` 核对进度和成绩，不直接重复提交。

### Agent 逐题提交

```powershell
.\hardcore-cli.exe question
.\hardcore-cli.exe submit --id 123456 --choice 2
.\hardcore-cli.exe history
```

读取题干 `data.question` 和按原顺序排列的选项 `data.options`。将示例中的 `123456` 换成最新的 `data.id`，将 `2` 换成从 1 开始的选项序号。`data.num` 只表示进度。CLI 提交前会核对题目 ID。收到 `submitted` 后重新取题，用 `history` 可查看本地记录。

### 模型连续答题

```powershell
.\hardcore-cli.exe run --limit 3
```

`run` 调用已配置的模型并实际提交答案，可能产生费用。`--limit` 限制本次最多提交的题数，范围 1 到 100，默认 100。每题输出一次 `submitted`。遇到需要人工操作、题目未更新或模型输出不确定时停止。Ctrl+C 可中止，已在提交的答案可能仍会计分。

### 临时使用本机 Magpie 网关

```powershell
.\hardcore-cli.exe models --url 127.0.0.1:3425/v1
.\hardcore-cli.exe run --url 127.0.0.1:3425/v1 --model '替换成上一步返回的模型ID' --limit 1
```

仅指定 `--model` 会沿用已保存的接口和凭据。显式指定 `--url` 必须同时提供模型 ID，且不带已保存的密钥，适用于免密本机服务。覆盖参数只在本次运行中有效。第二条命令会实际作答并提交一题。

## 结束与查分

- `already_member` 表示已是硬核会员，可运行 `result` 查分后结束。
- `finished` 携带成绩。报告分数 `score`、是否通过 `pass` 和剩余机会 `chance`，不自动开始下一轮。
- 查询失败或收到 `unavailable` 时用 `result` 复核。该命令可能返回上一轮成绩，不能单独用于判断当前会员有效期。

## 通过标准输入验证（备用）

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
