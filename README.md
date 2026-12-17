# Banana CLI · Windows x64

独立的 Windows 命令行工具，提供文生图、图片编辑、多张参考图、历史续改和 API 批处理。可以从 PowerShell、CMD 或自动化工具中使用。无需打开 Gemini 聊天网页，无需安装 Python 或 Node.js。生成由 Google 云端完成，本工具与 Google 无隶属关系。

## 第一次使用

安装版请新开终端。在便携包中，请先完整解压，在 `banana.exe` 所在目录打开终端，将下列命令的 `banana` 换成 `.\banana.exe`。

~~~powershell
banana version
banana doctor
banana draw "夜空下的一座天文台" -o sky.png --dry-run
~~~

上述命令不生图。`doctor` 显示本机客户端、配置目录和凭据来源，不能验证云端模型、配额或密钥是否有效。

### 方式一 · 官方 Antigravity 客户端

默认使用 `agy`。需要单独安装 [Google 官方 Antigravity CLI](https://antigravity.google/download/)，本工具的 ZIP 不包含 Google 客户端。使用当前用户默认位置的 `agy.exe` 或 PATH 中的程序。可以用 `BANANA_AGY` 指定受信任的绝对路径，其次是配置项 `agy_path`。

~~~powershell
banana login
agy login --status
banana draw "一座白色的天文台，银河清晰可见" --ratio 16:9 -o sky.png
banana edit sky.png "保持构图不变，改成日出时的暖色调" -o dawn.png
~~~

首次登录可能打开 Google 授权页。使用 `banana login --no-browser` 让官方客户端给出手动授权步骤。登录凭据由官方客户端保存。只在本机官方提示中输入授权码。退出登录用 `agy logout`。

Banana 通过[官方无界面模式](https://antigravity.google/docs/cli/headless/)提交一个图片任务，要求内置的 [image-generator](https://antigravity.google/docs/subagents/?app=cli) 返回产物路径。临时工作目录包含你提供的参考图副本和输出格式说明。程序校验图片文件及其来源，只接受本次任务目录或当前会话产物目录内的新图。不会解析或导出 agy 的登录令牌，不会自动授权所有工具或在额度不足时切换到付费 API。每次调用传入临时权限设置，拒绝命令执行、MCP 和网址访问。工作目录不提供操作系统级沙箱。请只提交可信的提示和参考图。

Google 已[宣布将 Nano Banana 3 接入 Antigravity](https://antigravity.google/blog/nano-banana-3/)。实际模型和额度由官方客户端及账号决定。分辨率、比例和透明背景会写入图片任务说明。单个任务可能包含官方客户端自己的多次尝试。请遵守 [Antigravity 使用条款](https://antigravity.google/terms/)。不要将它用作通用模型转发服务或共享账号池。

### 方式二 · Gemini 付费 API

需要开启计费的 Gemini API 项目。通过 [Google AI Studio](https://aistudio.google.com/apikey) 获取密钥。请先核对[官方价格](https://aistudio.google.com/docs/pricing#gemini-nano-banana-3)。此方式不依赖 agy。API 调用按项目的计费规则结算。

~~~powershell
banana login --via api
banana draw "月球车图标" --via api --size 2K --transparent -o rover.png --dry-run
banana draw "月球车图标" --via api --size 2K --transparent -o rover.png
~~~

`login --via api` 隐藏输入并用当前用户的 Windows DPAPI 加密保存，离线检查基本格式，不验证密钥有效性。更新已有密钥加 `--replace`。密码管理器可通过管道向 `banana login --via api --key-stdin` 提供单个密钥。当前进程的 `GEMINI_API_KEY` 优先。`banana logout --via api` 只删除本机加密文件。不要将密钥写入命令行、配置、脚本、仓库或聊天消息。使用 API 的登录操作不会改变默认后端。

API 模式通过 HTTPS 直接请求 [Gemini Interactions API](https://aistudio.google.com/docs/image-generation)，指定 `gemini-nano-banana-3` 和 `store=false`。生成前会请求确认。脚本或 JSON 模式需明确加 `--yes`。程序不跟随重定向、不自动重试计费请求。网络中断、取消或验证图片失败时，云端可能已经计费，请先核对用量。

## 日常操作

| 任务 | 命令 |
|---|---|
| 多张参考图 | `banana draw "融合两张图的色调" -i a.png -i b.jpg -o mix.png` |
| 编辑原图并指定参考图 | `banana edit a.png "使用参考图的光线" -i b.png -o new.png` |
| 查看最近的图片 | `banana history -n 10` |
| 查看一条图片记录 | `banana history show 1` |
| 从历史图片继续编辑 | `banana edit --from 1 "改为水彩风格" -o watercolor.png` |
| 结构化离线预览 | `banana draw "测试" -o sample.png --json --dry-run` |
| 查看完整选项 | `banana draw --help` |

- 输入支持 PNG、JPEG 和 WebP。本版每次最多 8 张，合计 14 MiB。提示词最多 12000 个 UTF-8 字节。
- 输出可用 PNG、JPG 或 JPEG。省略 `-o` 时自动生成带时间的 PNG 文件名。输出在当前工作目录，可设 `output_dir`。默认不覆盖文件，单张图可明确加 `--force`。禁止覆盖输入图片。仅使用本地磁盘路径。
- `--size` 支持 1K、2K、4K、8K。`--ratio` 例如 1:1、4:3、16:9、9:16、21:9、8:1。尺寸是档位，实际宽高随比例而变化。解码前限制在 7200 万像素以内。`--transparent` 检查是否存在透明像素，不能判断透明区域是否符合创意。
- `--from` 根据历史记录在本机寻找图片，并比较 SHA-256。图片被移动或修改后，用 `edit 文件名` 明确指定。续改会再次发送原图。
- `--dry-run` 执行参数、路径和图片检查，不发起生图请求。它不验证配额、权限或实际输出质量。
- `--json` 将机器可读的结果写到标准输出，将错误写到标准错误。成功为 0，运行失败为 1，用法错误或未确认操作为 2，超时为 124，Ctrl+C 为 130。

## 处理多张图片

每行一个 JSON 对象，保存为 UTF-8 文件 `jobs.jsonl`。相对路径以该文件的目录为准。

~~~jsonl
{"prompt":"深蓝色光谱仪图标","output":"icons/blue.png","size":"1K","transparent":true}
{"prompt":"橙色光谱仪图标","output":"icons/orange.png","size":"1K","transparent":true}
~~~

~~~powershell
banana batch jobs.jsonl --via api --dry-run
banana batch jobs.jsonl --via api --yes --json
~~~

第二条命令会产生 API 请求。每批最多 100 项，先检查所有输入、输出和参数，再逐项发送标准 API 请求。没有使用折扣 Batch API。可用字段有 `prompt`、`output`、`action`（draw 或 edit）、`inputs`（路径数组）、`size`、`ratio`、`transparent`。已存在的文件不会被覆盖。失败即停止，已完成的图片会保留。JSON 模式每个成功任务输出一行。重试前请移除已完成的任务。

## 配置和隐私

~~~powershell
banana config
banana config set timeout 8m
banana config set via agy
banana config set history false
~~~

默认目录为 `%LOCALAPPDATA%\BananaCLI`，可用绝对路径环境变量 `BANANA_HOME` 隔离。

| 文件 | 内容 |
|---|---|
| `config.toml` | 默认后端、超时和目录等。`timeout` 范围为 1 秒至 1 小时 |
| `credentials.dat` | Windows 当前用户 DPAPI 加密的 API Key，仅配置后存在 |
| `history.db` | SQLite 成功记录，含文件路径、时间、尺寸、后端和 SHA-256 |
| `logs\日期.jsonl` | 可选的本地诊断记录，含时间、耗时、操作类型、后端和是否成功 |

默认启用历史，关闭提示词记录和日志。`banana config set store_prompts true` 会在历史中以明文保存后续提示词。`banana config set logs true` 可开启诊断日志。`--no-history` 跳过本次 Banana 历史和诊断日志。关闭记录不会删除既有数据。终端历史、进程参数、Antigravity 自身的对话与产物以及 Google 的服务数据另行管理。

## 本地构建与验证

Windows x64、Go 1.26.4、PowerShell 7。在项目根目录执行 `.\tools\build.ps1`。脚本校验 Go 模块、运行 go vet 和测试、生成便携包，重新解压后验证跨进程操作。测试使用合成图片、模拟 agy 子进程和本机回环 HTTPS，使用真实 Windows DPAPI 和 SQLite。不会使用你的密钥或向 Google 提交生图任务。

本项目使用 GPL-3.0-only，详见 `LICENSE`。随包提供第三方依赖声明。官方 Antigravity CLI 独立安装并遵循其自身许可条款。
