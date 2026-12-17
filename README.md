# Banana CLI · Windows x64

独立的 Windows 命令行工具，提供文生图、图片编辑、多张参考图、历史续改和 API 批处理。可以从 PowerShell、CMD 或自动化工具中使用。无需打开 Gemini 聊天网页，无需安装 Python 或 Node.js。0.2.0 版支持官方 agy、Google API 及自定义 Gemini 和 OpenAI Images 兼容服务。图片由所选服务生成，本工具与这些服务商无隶属关系。

## 第一次使用

安装版请新开终端。在便携包中，请先完整解压，在 `banana.exe` 所在目录打开终端，将下列命令的 `banana` 换成 `.\banana.exe`。

~~~powershell
banana version
banana doctor
banana models
banana provider list
banana draw "夜空下的一座天文台" -o sky.png --dry-run
~~~

上述命令不生图。`doctor` 显示本机客户端、配置目录和凭据来源，不能验证云端模型、配额或密钥是否有效。

## 设置模型和图片参数

~~~powershell
banana config set model nb3
banana config set size 4K
banana config set ratio 16:9
banana config
banana draw "极光下的湖面" --provider google --model nb2 --size 2K --ratio 3:2 --dry-run
~~~

前三条命令会保存默认值。最后一条只在预览时覆盖这些值。用 `banana config set size auto`、`banana config set ratio auto` 和 `banana config set model auto` 分别恢复默认值。单次可用 `--size auto` 或 `--ratio auto` 忽略对应配置。

| 别名 | 请求的模型 ID | Gemini 尺寸 | 透明背景 |
|---|---|---|---|
| `nb3` | `gemini-nano-banana-3` | 1K、2K、4K、8K | 支持 |
| `nb2.1` | `gemini-nano-banana-2.1` | 1K、2K、4K | 不支持 |
| `nb2` | `gemini-3.1-flash-image` | 512、1K、2K、4K | 不支持 |
| `pro` | `gemini-3-pro-image` | 1K、2K、4K | 不支持 |

`banana models` 离线显示内置预设，参数参考 [Google 图片生成文档](https://aistudio.google.com/docs/image-generation)。API 模式按以下顺序选择模型，先找到的值生效。

1. JSONL 任务行的 `model` 或单次 `--model`
2. 中转站的默认模型
3. `banana config set model` 的全局设置
4. 内置 `nb3`

也可直接填写中转站提供的模型 ID。OpenAI Images 和 Interactions 接受 `vendor/model-id` 格式，Gemini 原生请求请填写不含 `models/` 前缀的 ID。第三方服务决定实际可用模型、尺寸与收费。API 结果和历史显示提交的模型 ID，无法核实中转站实际选择的底层模型。

## 选择生图服务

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

Google 已[宣布将 Nano Banana 3 接入 Antigravity](https://antigravity.google/blog/nano-banana-3/)。在 agy 模式下，`--model` 和全局设置中的内置模型仅表示偏好，JSON 输出使用 `model_preference`。实际模型和额度由官方客户端及账号决定。分辨率、比例和透明背景会写入图片任务说明。单个任务可能包含官方客户端自己的多次尝试。请遵守 [Antigravity 使用条款](https://antigravity.google/terms/)。不要将它用作通用模型转发服务或共享账号池。

### 方式二 · Gemini 付费 API

需要开启计费的 Gemini API 项目。通过 [Google AI Studio](https://aistudio.google.com/apikey) 获取密钥。请先核对[官方价格](https://aistudio.google.com/docs/pricing#gemini-nano-banana-3)。此方式不依赖 agy。API 调用按项目的计费规则结算。

~~~powershell
banana login --provider google
banana draw "月球车图标" --provider google --model nb3 --size 2K --transparent -o rover.png --dry-run
banana draw "月球车图标" --provider google --model nb3 --size 2K --transparent -o rover.png
~~~

`login --provider google` 隐藏输入并用当前用户的 Windows DPAPI 加密保存，离线检查基本格式，不验证密钥有效性。更新已有密钥加 `--replace`。密码管理器可通过管道向 `banana login --provider google --key-stdin` 提供单个密钥。内置 Google 服务优先读取 `GEMINI_API_KEY`。`banana logout --provider google` 只删除本机加密文件。不要将密钥写入命令行、配置、脚本、仓库或聊天消息。使用 API 的登录操作不会改变默认后端。

内置 `google` 服务通过 HTTPS 直接请求 [Gemini Interactions API](https://aistudio.google.com/docs/image-generation)，指定 `store=false`。所有 API 生图任务在发送前都会请求确认。脚本或 JSON 模式需明确加 `--yes`。程序拒绝重定向，不自动重试计费请求。网络中断、取消或验证图片失败时，服务端可能已经计费，请先核对用量。

### 方式三 · 中转站

请先从站点文档核对基础地址、协议、模型 ID、计费和数据保留规则。只有实际生图时才会将提示词和参考图交给所选站点。请只用你信任的站点，使用该站单独签发的密钥。以下 `.example` 域名仅作示例，请换成服务商提供的地址。

**Gemini 原生接口**

~~~powershell
banana provider add relay --type gemini --base-url https://relay.example/v1beta --model nb3
banana login --provider relay
banana draw "夜空中的天文台" --provider relay --size 4K --ratio 16:9 --dry-run
~~~

**OpenAI Images 接口**

~~~powershell
banana provider add studio --type openai --base-url https://images.example/v1 --model vendor/image-model
banana login --provider studio
banana draw "水彩风景" --provider studio --size 1536x1024 --quality high --dry-run
banana edit sky.png "让天空变成粉紫色" --provider studio --size 1024x1536 -o new.png --dry-run
~~~

预览会列出服务名、完整目标地址、模型和实际提交尺寸。确认无误后去掉 `--dry-run`，再按提示确认。只填写域名时会补上表中的默认版本路径。填写路径时程序保留整个路径，例如 `https://relay.example/gateway/v1`。请勿填写完整操作路径、密钥、查询字符串或用户名。

| `--type` | 默认版本路径 | 自动拼接的接口 | 默认认证 |
|---|---|---|---|
| `gemini` | `/v1beta` | [`/models/{模型}:generateContent`](https://aistudio.google.com/api-reference/generate-content) | `x-goog-api-key` |
| `interactions` | `/v1beta` | `/interactions` | `x-goog-api-key` |
| `openai` | `/v1` | [`/images/generations` 或 `/images/edits`](https://developers.openai.com/api/docs/guides/image-generation) | `Authorization: Bearer` |

- 站点要求 Bearer 认证时，添加服务时加 `--auth bearer`。也可指定 `--auth x-goog-api-key`。
- OpenAI Images 使用像素宽高。`--size 1536x1024` 会忽略全局比例，不能同时指定 `--ratio`。也可使用档位和比例，例如 `--size 2K --ratio 16:9` 换算为 `2048x1152`，4K 同比例为 `3840x2160`。`--quality` 支持 `auto`、`low`、`medium`、`high`、`xhigh`、`max`。具体以所选模型为准。带图时自动使用 multipart 编辑接口。
- 默认读取内联图片数据。如果服务支持 `response_format`，可在添加时指定 `--b64`，要求返回 `b64_json`。若站点仅返回下载链接，可在添加时用 `--image-host cdn.example.com` 指定唯一可信的下载域名。下载仅访问该域名的公网 HTTPS 地址，不使用代理、Cookie 或认证头，不跟随跳转。默认拒绝外部链接。

**查看和切换**

~~~powershell
banana provider list
banana provider show relay
banana models --provider relay --remote
banana provider set-model relay nb2
banana provider use relay
banana draw "光学实验台" --via api --dry-run
banana provider use google
~~~

`models --remote` 会带上所选服务的密钥读取 `GET /models` 第一页，不生图，可能包含非图片模型。部分站点不提供此接口。`provider set-model relay auto` 清除该站模型设置。

`--provider 名称` 只为本次操作选择 API。`provider use` 改变 `--via api` 使用的服务，保留默认后端。要让普通 `banana draw` 使用所选 API，执行 `banana config set via api`。用 `banana config set via agy` 切回官方客户端。没有自动切换或故障转发。

每个站点的本地密钥与名称、协议、地址和认证方式绑定。站点不读取 `GEMINI_API_KEY`、`OPENAI_API_KEY` 或 agy 登录信息。脚本可从 `banana provider show relay --json` 的 `key_env` 取得该服务专属环境变量名。设置后该变量优先于本地密钥。移除站点前，先切换到其他服务，再执行 `banana logout --provider relay` 和 `banana provider remove relay`。如需换地址，可用新名称添加。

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
- `--ratio` 例如 1:1、4:3、16:9、9:16、21:9、8:1。Gemini 尺寸是档位，实际宽高随比例而变化。解码前限制在 7200 万像素以内。`--transparent` 检查是否存在透明像素，不能判断透明区域是否符合创意。
- `--from` 根据历史记录在本机寻找图片，并比较 SHA-256。图片被移动或修改后，用 `edit 文件名` 明确指定。续改会再次发送原图。
- `--dry-run` 执行参数、路径和图片检查，不发起生图请求。它不验证配额、权限或实际输出质量。
- `--json` 将机器可读的结果写到标准输出，将错误写到标准错误。成功为 0，运行失败为 1，用法错误或未确认操作为 2，超时为 124，Ctrl+C 为 130。

## 处理多张图片

每行一个 JSON 对象，保存为 UTF-8 文件 `jobs.jsonl`。相对路径以该文件的目录为准。

~~~jsonl
{"prompt":"深蓝色光谱仪图标","output":"icons/blue.png","model":"nb3","size":"1K","transparent":true}
{"prompt":"橙色光谱仪图标","output":"icons/orange.png","model":"nb2","size":"1K"}
~~~

~~~powershell
banana batch jobs.jsonl --via api --dry-run
banana batch jobs.jsonl --via api --yes --json
~~~

第二条命令会产生 API 请求。每批最多 100 项，先检查所有输入、输出和参数，再逐项发送标准 API 请求。没有使用折扣 Batch API。可用字段有 `prompt`、`output`、`action`（draw 或 edit）、`inputs`（路径数组）、`model`、`size`、`ratio`、`quality`、`transparent`。可通过 `--provider` 为整批选定服务，任务行不能修改服务。命令行的模型、尺寸、比例和质量是整批默认值，单行可覆盖。已存在的文件不会被覆盖。失败即停止，已完成的图片会保留。JSON 模式每个成功任务输出一行。重试前请移除已完成的任务。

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
| `config.toml` | 默认后端、API 服务、模型、图片参数、超时和目录等。`timeout` 范围为 1 秒至 1 小时 |
| `credentials.dat` | Windows 当前用户 DPAPI 加密的 Google API Key，与 0.1.0 兼容 |
| `providers\*.dat` | 各中转站独立的 DPAPI 密钥文件 |
| `history.db` | SQLite 成功记录，含文件路径、时间、尺寸、后端和 SHA-256。新版 API 历史还保存服务名和请求模型 |
| `logs\日期.jsonl` | 可选的本地诊断记录，含时间、耗时、操作类型、后端和是否成功 |

默认启用历史，关闭提示词记录和日志。`banana config set store_prompts true` 会在历史中以明文保存后续提示词。`banana config set logs true` 可开启诊断日志。`--no-history` 跳过本次 Banana 历史和诊断日志。关闭记录不会删除既有数据。终端历史、进程参数、Antigravity 自身的对话与产物以及 Google 的服务数据另行管理。

## 本地构建与验证

Windows x64、Go 1.26.4、PowerShell 7。在项目根目录执行 `.\tools\build.ps1 -OutputDir dist\v0.2.0`。脚本校验 Go 模块、运行 go vet 和测试、生成便携包，重新解压后验证跨进程操作。测试使用合成图片、模拟 agy 子进程和本机回环 HTTPS，使用真实 Windows DPAPI 和 SQLite。不会使用你的密钥或向外部服务提交生图任务。

本项目使用 GPL-3.0-only，详见 `LICENSE`。随包提供第三方依赖声明。官方 Antigravity CLI 独立安装并遵循其自身许可条款。
