# 模拟答题与模型对比

按 [CLI 使用说明](cli.md)选择程序。当前账号在本机至少要有一条真实试炼记录。回放无需登录或验证，不调用 B 站接口。模拟时只用 `replay`，不要执行 `run` 或 `submit`。

## 预检样本

```powershell
.\hardcore-cli.exe replay --dry-run --limit 10
```

预检只读本地记录。查看 `replay_plan` 的 `data.samples`，用总题数 `total` 减去无参考答案的题数 `unscored` 得到可评分题数。`choice` 和 `free` 分别统计有选项和无选项的题目。

`--offset` 指定跳过的记录数，默认 0。`--limit` 指定题数，范围 1 到 100，默认 10，超出末尾时截取到最后一题。

## 回放与对比

实际回放会把题目发送给模型，调用计费模型前确认用户已授权。使用已配置的模型时运行以下命令。

```powershell
.\hardcore-cli.exe replay --limit 10
```

比较不同模型时，保持起始位置、题数和思考档位一致。下例第二次回放使用[本机网关](cli.md#查询模型和本地网关)，请替换模型 ID。

```powershell
.\hardcore-cli.exe replay --offset 0 --limit 10 --thinking low
.\hardcore-cli.exe replay --offset 0 --limit 10 --thinking low --url 127.0.0.1:3425/v1 --model '替换为可用模型ID'
```

- `--model` 临时更换模型。`--url` 仅限本机免密网关，须同时指定模型，不携带保存的密钥和高级参数，默认关闭思考。
- `--thinking` 可用 `off`、`low`、`medium`、`high` 或 `max` 覆盖已保存的设置，支持的档位取决于服务。需要单行预览时用 `--thinking low --preview`，以 `replay_preview` 的 `data.text` 替换当前行，不执行或记录预览内容。

用 `--compare` 读取本地汇总，只能搭配 `--offset` 和 `--limit`。

```powershell
.\hardcore-cli.exe replay --compare --limit 10
```

`replay_comparison` 的 `data.runs` 按时间倒序列出模型 `model`、思考档位 `thinking`、时间 `at` 和统计 `stats`。CLI 与 GUI 共享最近 50 次汇总，只比较分区、题目、顺序和参考记录一致的样本。

## 读取和报告结果

按顺序读取 `replay_started`、每题的 `replay_answer` 和汇总 `replay_finished`。每题包含题号 `num`、题干 `question`、模型答案 `answer`、模式 `mode`、可选参考答案 `reference`、是否匹配 `correct` 和耗时 `elapsed_ms`。

只用历史得分题的答案作为参考。报告比率时同时给出命中数和分母。

| 指标 | 计算与报告方式 |
| --- | --- |
| 总体准确率 | `correct / scored`，`accuracy` 为百分数。无可评分题时为 `null` |
| 选择题正确率 | 按选项序号判分，报告 `choice_correct / choice_scored` |
| 旧题简答匹配率 | 无选项时按文字匹配，报告 `free_correct / free_scored`。忽略大小写、首尾空白、重复空白和末尾中文句号，无法识别同义表达 |
| 耗时 | `total_ms` 和 `average_ms` 覆盖全部 `completed` 道已完成题。原错题的 `correct` 为 `null`，只计时 |

回放中断时先汇总已完成题，再报告错误或取消。检查最终退出码，按实际完成题数查询已保存的部分结果。统计保存失败时会收到 `warning`。
