# GMVUPUP API 调用指南

用一把 GMVUPUP API Key 查询可用模型、生成商品文案与图片，或提交视频任务并下载成片。示例采用服务端调用，模型名、权限与报价以你的密钥和线上目录为准。 [在线文档](https://gmvupup.com/docs) · [模型与价格](https://gmvupup.com/pricing)

## 1. 创建密钥并确认模型

在控制台创建 API Key，在服务端通过环境变量 `GMVUPUP_API_KEY` 读取。使用 OpenAI 兼容客户端时，Base URL 填 `https://gmvupup.com/v1`，避免重复拼接 `/v1`。Doubao 和 MiniMax 原生视频接口使用下文给出的完整 URL。 [创建 API 密钥](https://gmvupup.com/keys) · [身份验证](https://gmvupup.com/docs/authentication)

在 Bash 或 Zsh 中执行下面的命令。终端会等你粘贴密钥并按回车，输入不会回显。下文用 `jq` 提取 JSON 字段，也可以直接查看响应正文。

```bash
printf 'GMVUPUP API Key: '
read -r -s GMVUPUP_API_KEY
printf '\n'
export GMVUPUP_API_KEY

curl -sS --fail-with-body --max-time 30 'https://gmvupup.com/v1/models' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY"
```

收到 HTTP 200 后，在 `data[].id` 中确认准确的模型 ID，包括大小写和标点。再到模型详情查看它支持的接口及参数。API Key 放在服务端或密钥管理器里，避免写进前端、仓库或排障截图。 [模型目录](https://gmvupup.com/docs/models)

## 2. 选择接口

以下路径都相对于 `https://gmvupup.com`。涉及生成的 POST 会产生用量。首次验证可从一段短文案、一张图或一条短视频开始。

| 要做什么             | HTTP 接口                                                 | 结果字段                               |
| -------------------- | --------------------------------------------------------- | -------------------------------------- |
| 查当前密钥可用的模型 | `GET /v1/models`                                          | `data[].id`                            |
| 写文案或发起对话     | `POST /v1/chat/completions`                               | `choices[0].message.content`（非流式） |
| 从文字生成图片       | `POST /v1/images/generations`                             | `data[].url` 或 `data[].b64_json`      |
| 上传参考图并编辑     | `POST /v1/images/edits`                                   | `data[].url` 或 `data[].b64_json`      |
| 反推视频分镜 | `POST /v1beta/models/gemini-3.8-flash:generateContent` | `candidates[].content.parts` |
| 提交 HappyWan 视频 | `POST /v1/videos` | `id` |
| 查询 HappyWan 视频 | `GET /v1/videos/{task_id}` | `status` |
| 提交 Seedance 视频   | `POST /doubao/api/v3/contents/generations/tasks`          | `id`                                   |
| 查询 Seedance 视频   | `GET /doubao/api/v3/contents/generations/tasks/{task_id}` | `status`、`content.video_url`          |
| 提交 MiniMax-H3 视频 | `POST /v2/video_generation`                               | `task_id`                              |
| 查询 MiniMax-H3 视频 | `GET /v2/query/video_generation/{task_id}`                | `task.status`、`task.content.url`      |

公开 OpenAPI 文件覆盖模型目录、对话、图片、Gemini 视频理解、HappyWan 和 Seedance。MiniMax-H3 的调用示例见模型广场中该模型的「详情 → API」。 [OpenAPI JSON](https://gmvupup.com/gmvupup/docs/openapi.json) · [模型广场](https://gmvupup.com/pricing)

### 公开模型速查

以下是默认分组当前规格。批量调用前请以 [模型广场](https://gmvupup.com/pricing) 和密钥权限为准。

| 模型 ID | 输入与规格 | 计费 |
|---|---|---|
| `gpt-image-2.6` | 文字或图片，1K、2K、4K | ¥0.06/张 |
| `nanobanana-3` | 文字或图片，1K、2K、4K、8K | ¥0.15/张 |
| `happywan` | 文字、首尾帧或参考素材，2–45 秒，16:9 或 9:16 | 480P ¥0.29/秒，720P ¥0.58/秒，有视频参考时，按输入与输出合计秒数收费 |
| `doubao-seedance-2.5` | 文字、图片或视频，示例使用 480P | 按视频 Token 结算，区分分辨率及有无视频参考 |
| `MiniMax-H3` | 文字、图片或视频，4–15 秒 | 768P ¥0.50/秒，2K ¥0.80/秒。输入视频同价，参考图片超过 5 张后每张 ¥0.20 |
| `gemini-3.8-flash` | 对话、图片或视频理解，短片实测至 70 MB | 每百万 Token 输入 ¥0.80，输出 ¥4.00 |
| `deepseek-v4.1-flash` | 文本与图片，支持推理、工具调用 | 每百万 Token 闲时未缓存输入 ¥0.50、缓存命中 ¥0.01、输出 ¥2。高峰依次为 ¥1、¥0.02、¥4 |

DeepSeek 高峰为北京时间周一至周五 09:00–12:00、14:00–18:00。其他时段使用闲时价。

## 3. 生成对话和文案

`model` 填模型 ID，`messages` 按顺序放入消息。首次调用用 `stream: false`，收到成功响应后读 `choices[0].message.content`。流式输出、图片输入和工具调用的支持情况见模型详情。 [对话接口](https://gmvupup.com/docs/chat)

```bash
curl -sS --fail-with-body --max-time 120 'https://gmvupup.com/v1/chat/completions' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "deepseek-v4.1-flash",
    "messages": [{"role": "user", "content": "为一只白色陶瓷杯写三条电商卖点，每条不超过15字。"}],
    "stream": false
  }'
```

已安装 `openai` Python SDK 的项目可以复用现有客户端。示例将自动重试次数设为 0，便于按业务请求判断失败后是否需要重试。

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url="https://gmvupup.com/v1",
    api_key=os.environ["GMVUPUP_API_KEY"],
    timeout=120,
    max_retries=0,
)
reply = client.chat.completions.create(
    model="deepseek-v4.1-flash",
    messages=[{"role": "user", "content": "为一只白色陶瓷杯写三条电商卖点。"}],
    stream=False,
)
print(reply.choices[0].message.content)
```

### Gemini 3.8 Flash · 从短片反推分镜

将 MP4 文件以 Base64 放在 `inlineData.data`，与文字指令一起发送，不添加 Data URL 前缀。示例读取当前目录的 `product.mp4`。费用按实际输入和输出 Token 计算，包括计费的思考 Token。文件大小不能直接换算费用。

```python
import base64
import os
from pathlib import Path
import requests

video = Path("product.mp4")
if video.stat().st_size > 70_000_000:
    raise ValueError("建议先压缩或分段再提交")
parts = [
    {"inlineData": {"mimeType": "video/mp4", "data": base64.b64encode(video.read_bytes()).decode("ascii")}},
    {"text": "按时间顺序逐镜写出商品、颜色、场景、运镜和起止时间，再给出可复拍的提示词。"},
]
r = requests.post(
    "https://gmvupup.com/v1beta/models/gemini-3.8-flash:generateContent",
    headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},
    json={"contents": [{"role": "user", "parts": parts}], "generationConfig": {"maxOutputTokens": 2048}},
    timeout=300,
)
r.raise_for_status()
candidate = r.json()["candidates"][0]
print("".join(p.get("text", "") for p in candidate["content"]["parts"] if not p.get("thought")))
print(candidate.get("finishReason"))
```

本站用 1、15、50、70 MB 的 H.264 MP4 各完成一次视频反推，样片为 8–20 秒静音商品短片。70 MB 指原文件 70,000,000 字节，是本次最大成功样本。示例的大小检查是客户端建议。更大的视频请先分段或压缩。长视频、密集转场和音频会影响处理时间及费用。推拉方向、时间点请对照原片复核。

## 4. 生成或编辑图片

### 文字生成商品图

GPT Image 2.6（Flare）支持 1K、2K、4K，标准组 ¥0.06/张。Nano Banana 3 支持 1K、2K、4K、8K，标准组 ¥0.15/张。不同画幅的实际像素请以下载文件为准。

用 JSON 发送 `model` 和 `prompt`。示例生成一张方图。`n`、`size`、`response_format` 等参数按所选模型的支持范围填写。 [图像生成](https://gmvupup.com/docs/images)

```bash
curl -sS --fail-with-body --max-time 240 'https://gmvupup.com/v1/images/generations' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2.6",
    "prompt": "白色陶瓷杯，米灰背景，柔和侧光，保留真实釉面质感，电商主图。",
    "n": 1,
    "size": "1024x1024"
  }' \
  -o image-response.json
```

### 用参考图换背景

把 `reference.png` 换成实际文件。用 `multipart/form-data` 上传，`curl -F` 会自动设置带边界值的 Content-Type。 [图像编辑](https://gmvupup.com/docs/image-edits)

```bash
curl -sS --fail-with-body --max-time 240 'https://gmvupup.com/v1/images/edits' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -F 'model=gpt-image-2.6' \
  -F 'image=@reference.png' \
  -F 'prompt=把背景改成浅灰，保持杯子的轮廓、颜色和材质。' \
  -F 'n=1' \
  -o image-response.json
```

### 保存图片

图片接口同步返回结果。确认请求成功后读取 `data`。如果首张图返回 `url`，下载到本地。如果返回 `b64_json`，解码后保存二进制。下面的文件名使用 `.img`，可按实际文件格式改成 `.png`、`.jpg` 或 `.webp`。

```bash
if IMAGE_URL=$(jq -er '.data[0].url | select(type == "string" and length > 0)' image-response.json); then
  curl -fsSL --max-time 120 "$IMAGE_URL" -o product.img
else
  python3 - <<'PY'
import base64
import json
from pathlib import Path

response = json.loads(Path("image-response.json").read_text(encoding="utf-8"))
encoded = response["data"][0]["b64_json"]
Path("product.img").write_bytes(base64.b64decode(encoded, validate=True))
PY
fi
```

## 5. 提交视频任务并下载

视频提交成功后先保存任务 ID，再用同一把密钥查询。排队或生成期间约每 10 秒查一次。应用达到等待上限时保留 ID，后续可以继续查。取到视频链接后尽快保存，下载链接时省略 `Authorization` 请求头。 [视频任务](https://gmvupup.com/docs/videos)

### HappyWan · 商品图、首尾帧和参考视频

**直接从电脑开始**　登录[视频工作台](https://gmvupup.com/happywan)，选择已开通 HappyWan 的令牌。商品替换需要一张商品图和一段参考视频，视频复刻只需视频。先核对时长、方向和估价，再确认生成。刷新或关闭页面后，使用同一账号和令牌在历史任务中继续查看。十分钟未完成时可稍后再查，勿重复提交。生成成功后请尽快下载，供应商文件有有效期。

**程序上传**　使用同一把模型密钥向 `POST /v1/files` 发送 multipart 表单，一次一个 `file`。图片支持 JPG、PNG、WebP，最大 30 MB。视频支持 MP4、MOV，最大 200 MB。取响应中的 `url` 作为 `metadata.media` 中的素材地址。上传不会发起生成。素材链接有效期为 6 小时，持链接可读，请仅上传有权使用的素材，勿公开转发。

```bash
curl -sS --fail-with-body 'https://gmvupup.com/v1/files' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -F 'file=@clip.mp4' | jq '{url, type, duration, expires_at}'
```

**防止重复计费**　每次新的 HappyWan JSON 生成请求先保存唯一的 `Idempotency-Key`（建议 UUID），作为请求头发送。按 `GET /v1/wan/tasks?idempotency_key=原编号` 恢复任务。响应丢失时仅查询原单，不要更换编号重新生成。相同账号、令牌、编号和完全相同的请求体只受理一次。用相同编号改素材或参数会返回 409。在途返回 202 时等待后再查询。如果长时间无法确认，请先核账。`GET /v1/wan/tasks?page=1&page_size=20` 可查当前密钥的历史任务，完成后用 `GET /v1/videos/{task_id}/content` 下载。

调用 `POST /v1/videos`，模型填 `happywan`。使用 JSON 和可公开读取的 HTTPS 素材直链，保留链接至任务结束。请只使用有权处理的素材。传入非空 `prompt`，最长 20,000 个字符。支持 480P、720P，横屏 16:9 或竖屏 9:16，时长为 2–45 的整数秒。默认横屏 480P、5 秒。建议只填 `metadata.duration`，同时传 `seconds` 时二者必须一致。

| 用途 | metadata.media 传法 |
|---|---|
| 文生视频 | 省略 media |
| 图生视频 | 一张 first_frame，或用 reference_image 提供参考图 |
| 首尾帧 | 各一张 first_frame 和 last_frame，建议与目标比例一致 |
| 视频参考 | reference_video，可与 reference_image 组合，reference_task_type 填 reference |

首尾帧和参考素材不能混用。首尾帧各最多 1 张，参考图最多 50 张，每张最多 30 MB。参考视频最多 10 段，合计不超过 45 秒，每段 MP4 或 MOV、2–45 秒、24–60 fps、最多 200 MB。以上是素材限制，与 Gemini 视频反推的样片大小分开计算。

**无参考视频**　文字、商品图、首尾帧和参考图按输出秒数计费。默认分组 480P ¥0.29/秒，720P ¥0.58/秒。3 秒 480P 费用 ¥0.87。

**有参考视频**　输入视频与输出视频的秒数相加，按输出分辨率计费。默认分组 480P ¥0.29/秒、720P ¥0.58/秒。3 秒输入加 3 秒输出，480P 合计 ¥1.74，720P 合计 ¥3.48。请提供可重复访问、可读取时长的直链，建议 MP4 开启 faststart 并支持 HTTP Range。系统在提交前读取素材时长预扣，任务完成后根据可核实的用量调整。未取得有效结算明细时按系统读取的时长计费。请勿自行传入参考秒数。实际金额以适用分组和消费明细为准。

**竖屏首尾帧示例**　用实际商品图 URL 替换示例地址。只传第一张就是单图生视频。

```bash
curl -sS --fail-with-body 'https://gmvupup.com/v1/videos' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"happywan","prompt":"沿木桌缓慢靠近杯子，保持杯柄和釉色不变，过渡至尾帧。","metadata":{"duration":3,"ratio":"9:16","resolution":"480P","audio":false,"media":[{"type":"first_frame","url":"https://example.com/first.jpg"},{"type":"last_frame","url":"https://example.com/last.jpg"}]}}'
```

**视频参考示例**　这是一笔独立请求。参考的是镜头的节奏和运动方式。

```bash
curl -sS --fail-with-body 'https://gmvupup.com/v1/videos' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"happywan","prompt":"参考视频1的运镜，拍摄薄荷绿色咖啡杯。","metadata":{"duration":3,"ratio":"16:9","resolution":"480P","reference_task_type":"reference","audio":false,"media":[{"type":"reference_video","url":"https://example.com/product.mp4"}]}}'
```

**查询与下载**　将响应的 `id` 保存为 `TASK_ID`，用同一把密钥轮询。仅在 `status` 为 `completed` 后下载。提交超时先核对任务日志，避免重复付费。下载重定向时不要向第三方转发密钥。

```bash
curl -sS --fail-with-body "https://gmvupup.com/v1/videos/$TASK_ID" \
  -H "Authorization: Bearer $GMVUPUP_API_KEY"
# 任务完成后执行下一条
curl -fsSL --proto '=https' --proto-redir '=https' "https://gmvupup.com/v1/tasks/$TASK_ID/artifacts/video/content" \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" -o product.mp4
```

### Seedance 2.5 / 2.0

用 Doubao 原生接口提交。必填 `model` 和 `content`。下面选择 `doubao-seedance-2.5`，生成 4 秒 480p 视频。换用 `doubao-seedance-2.0` 前先确认密钥有权限。参考图、视频和音频按模型支持的原生媒体类型加入 `content`。 [Seedance 接口和参数](https://gmvupup.com/docs/videos)

```bash
curl -sS --fail-with-body --max-time 120 \
  'https://gmvupup.com/doubao/api/v3/contents/generations/tasks' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "doubao-seedance-2.5",
    "content": [{"type": "text", "text": "白色陶瓷杯静置在桌面，镜头缓慢推近，柔和自然光。"}],
    "duration": 4,
    "resolution": "480p",
    "ratio": "16:9",
    "generate_audio": false
  }' \
  -o seedance-submit.json &&
jq -er '.id' seedance-submit.json
```

成功提交后，运行查询命令。读 `status` 判断进度。`queued`、`running` 时继续查，`succeeded` 时取 `content.video_url`，`failed`、`cancelled` 或 `expired` 时停止轮询并记录响应正文。

```bash
SEEDANCE_ID=$(jq -er '.id' seedance-submit.json) &&
curl -sS --fail-with-body --max-time 30 \
  "https://gmvupup.com/doubao/api/v3/contents/generations/tasks/$SEEDANCE_ID" \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -o seedance-task.json &&
jq -r '.status' seedance-task.json
```

```bash
SEEDANCE_URL=$(jq -er 'select(.status == "succeeded") | .content.video_url' seedance-task.json) &&
curl -fsSL --max-time 300 "$SEEDANCE_URL" -o seedance.mp4
```

### MiniMax-H3

使用 MiniMax 原生 `/v2` 接口。成片支持 4–15 秒，分辨率为 `768P` 或 `2K`。示例从正文的 `task_id` 取 ID。 [MiniMax-H3 模型详情](https://gmvupup.com/pricing)

```bash
curl -sS --fail-with-body --max-time 120 'https://gmvupup.com/v2/video_generation' \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "MiniMax-H3",
    "content": [{"type": "text", "text": "白色陶瓷杯静置在桌面，镜头缓慢推近，柔和自然光。"}],
    "duration": 4,
    "resolution": "768P",
    "ratio": "16:9"
  }' \
  -o h3-submit.json &&
jq -er '.task_id' h3-submit.json
```

查询响应里读 `task.status`。`queued`、`running` 时继续查。`succeeded` 时从 `task.content.url` 下载。任务失败时读 `task.error.message`，HTTP 错误另看根级 `error`。

```bash
H3_ID=$(jq -er '.task_id' h3-submit.json) &&
curl -sS --fail-with-body --max-time 30 \
  "https://gmvupup.com/v2/query/video_generation/$H3_ID" \
  -H "Authorization: Bearer $GMVUPUP_API_KEY" \
  -o h3-task.json &&
jq -r '.task.status' h3-task.json
```

```bash
H3_URL=$(jq -er 'select(.task.status == "succeeded") | .task.content.url' h3-task.json) &&
curl -fsSL --max-time 300 "$H3_URL" -o minimax-h3.mp4
```

### 估价和核对扣费

Seedance 页面显示的是参考秒价，实际按视频 Token 及适用分组结算，分辨率和参考视频都会影响费用。MiniMax-H3 页面按成片与参考视频合计时长估算视频费用，输入图片超过 5 张的部分另计。生成前看模型广场，完成后到控制台的使用日志核对实际扣费。 [实时价格](https://gmvupup.com/pricing) · [控制台](https://gmvupup.com/dashboard)

## 6. 排查错误和超时

先读 HTTP 状态和响应正文。保存调用时间、模型 ID、HTTP 状态、`error.code` 与 `error.message`（如有）、视频任务 ID，以及响应头中的 `x-oneapi-request-id`（如有）。任务 ID 用于查询生成状态，请求 ID 用于排障。 [错误与重试](https://gmvupup.com/docs/errors)

| 情况                 | 处理方式                                                                                                            |
| -------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `400` 请求参数错误   | 检查模型 ID、接口路径、JSON 或表单格式和字段值，修正后重发。                                                        |
| `401` 身份验证失败   | 检查环境变量是否为空、密钥是否有效、Bearer 请求头是否完整。                                                         |
| `403` 权限或额度问题 | 按响应检查模型权限、分组、额度以及密钥的访问限制。                                                                  |
| 查询返回 `404`       | 核对接口路径、任务 ID 和提交该任务使用的密钥。                                                                      |
| `429` 限流           | 降低并发。有 `Retry-After` 时遵循该值。状态查询可做有上限的退避重试。                                               |
| `5xx` 或提交超时     | 保存响应和请求 ID。有任务 ID 就查询原任务。提交结果不明时，先核查任务和使用记录再决定是否重发，避免重复生成和扣费。 |
| 查询超时             | 保留任务 ID，延迟后重试 GET。应用侧等待超时后，服务端任务可能仍在运行。                                             |
| 结果链接失效         | 查询原任务，看是否返回可用的新链接。及时把可用结果保存到自己的存储。                                                |
