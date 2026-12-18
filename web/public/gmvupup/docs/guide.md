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
| 提交 Seedance 视频   | `POST /doubao/api/v3/contents/generations/tasks`          | `id`                                   |
| 查询 Seedance 视频   | `GET /doubao/api/v3/contents/generations/tasks/{task_id}` | `status`、`content.video_url`          |
| 提交 MiniMax-H3 视频 | `POST /v2/video_generation`                               | `task_id`                              |
| 查询 MiniMax-H3 视频 | `GET /v2/query/video_generation/{task_id}`                | `task.status`、`task.content.url`      |

公开 OpenAPI 文件覆盖模型目录、对话、图片和 Seedance。MiniMax-H3 的调用示例见模型广场中该模型的「详情 → API」。 [OpenAPI JSON](https://gmvupup.com/gmvupup/docs/openapi.json) · [模型广场](https://gmvupup.com/pricing)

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

## 4. 生成或编辑图片

### 文字生成商品图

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
