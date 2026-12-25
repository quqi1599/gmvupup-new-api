/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { SEEDANCE_MODELS } from '@/features/gmvupup/api-examples'
import {
  MODEL_API_ENDPOINTS,
  SEEDANCE_API_EXAMPLES,
} from '@/features/gmvupup/model-api'

export type CodeExamples = Record<'curl' | 'python' | 'javascript', string>
export type DocField = {
  name: string
  type: string
  required: boolean
  description: string
}
export type DocPage = {
  title: string
  summary: string
  group: 'start' | 'reference' | 'help'
  keywords: string
  body?: string[]
  method?: string
  endpoint?: string
  models?: string[]
  conditional?: string
  fields?: DocField[]
  examples?: CodeExamples
  response?: string
  followUp?: string
  notes: string[]
}
export const DOC_IDS = [
  'quick-start',
  'integration-guide',
  'agent-skills',
  'authentication',
  'models',
  'images',
  'image-edits',
  'chat',
  'videos',
  'errors',
] as const
export type DocTopic = (typeof DOC_IDS)[number]
export const API_ORIGIN = 'https://gmvupup.com'
export const API_BASE_URL = `${API_ORIGIN}/v1`
export const DOC_PAGES: Record<DocTopic, DocPage> = {
  'quick-start': {
    title: 'Quick start',
    summary: 'A clear path from your first API key to your first response.',
    group: 'start',
    keywords: 'start 开始 入门 base url 地址 接口',
    examples: {
      curl: 'curl "https://gmvupup.com/v1/models" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY"',
      python:
        'import os\nimport requests\n\nresponse = requests.get(\n    "https://gmvupup.com/v1/models",\n    headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},\n    timeout=30,\n)\nresponse.raise_for_status()\nprint(response.json())',
      javascript:
        'const response = await fetch("https://gmvupup.com/v1/models", {\n  headers: {\n    Authorization: "Bearer " + process.env.GMVUPUP_API_KEY,\n  },\n  signal: AbortSignal.timeout(30000),\n});\nif (!response.ok) throw new Error("HTTP " + response.status);\nconsole.log(await response.json());',
    },
    notes: [
      'Keep API keys on your server or in environment variables. Never include a live key in frontend code or public repositories.',
    ],
  },
  'integration-guide': {
    title: 'API integration guide',
    summary: 'End-to-end examples for chat, images, and video.',
    group: 'start',
    keywords: 'guide 指南 接入 调用 SDK cURL Python',
    notes: [],
  },
  'agent-skills': {
    title: 'Agent Skills',
    summary:
      'Copy a skill into your agent to generate images and videos with GMVUPUP.',
    group: 'start',
    keywords:
      'agent skill prompt 复制 提示词 生图 视频 Seedance Wan GPT Image Nano Banana',
    body: [
      'Use an agent with HTTP or terminal tools. Configure GMVUPUP_API_KEY in its environment or secret settings first.',
    ],
    notes: [
      'Only the models returned by GET /v1/models are available to your key. Check live pricing before generation.',
    ],
  },
  authentication: {
    title: 'Authentication',
    summary: 'Use one GMVUPUP API key to authenticate your requests.',
    group: 'start',
    keywords: 'key token 密钥 认证 bearer authorization',
    body: [
      'Create a key in the console and include it in the Authorization header. The key must be allowed to use the selected model and group.',
    ],
    examples: {
      curl: 'export GMVUPUP_API_KEY="YOUR_GMVUPUP_API_KEY"\n\ncurl "https://gmvupup.com/v1/models" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY"',
      python:
        'import os\n\nheaders = {\n    "Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"],\n    "Content-Type": "application/json",\n}',
      javascript:
        'const headers = {\n  Authorization: "Bearer " + process.env.GMVUPUP_API_KEY,\n  "Content-Type": "application/json",\n};',
    },
    fields: [
      {
        name: 'Authorization',
        type: 'header',
        required: true,
        description: 'Bearer followed by one space and your GMVUPUP API key.',
      },
      {
        name: 'Content-Type',
        type: 'header',
        required: false,
        description:
          'Use application/json for JSON requests. Let your client set the boundary for multipart uploads.',
      },
    ],
    notes: [
      'Your console password and your API key serve different purposes. Requests use an API key, not your sign-in password.',
      'If a key is exposed, revoke it in the console and create a replacement. Update the server configuration before resuming requests.',
    ],
  },
  models: {
    title: 'Model directory',
    summary: 'Find the exact model ID and the interfaces available for it.',
    group: 'start',
    keywords: 'model models 模型 目录 GPT nano deepseek',
    method: 'GET',
    endpoint: '/v1/models',
    body: [
      'The directory below reads the public model catalog. Your API key may have a narrower model scope; GET /v1/models returns the list visible to that key.',
    ],
    examples: {
      curl: 'curl "https://gmvupup.com/v1/models" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY"',
      python:
        'import os\nimport requests\n\nresponse = requests.get(\n    "https://gmvupup.com/v1/models",\n    headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},\n    timeout=30,\n)\nresponse.raise_for_status()\nprint(response.json())',
      javascript:
        'const response = await fetch("https://gmvupup.com/v1/models", {\n  headers: {\n    Authorization: "Bearer " + process.env.GMVUPUP_API_KEY,\n  },\n  signal: AbortSignal.timeout(30000),\n});\nif (!response.ok) throw new Error("HTTP " + response.status);\nconsole.log(await response.json());',
    },
    response:
      '{\n  "object": "list",\n  "data": [\n    {\n      "id": "gpt-image-2.6",\n      "object": "model"\n    }\n  ]\n}',
    notes: [
      'Copy the model ID exactly, including punctuation and capitalization. Use the GMVUPUP model ID rather than a provider alias.',
      'Availability and pricing can change. Check the live catalog and your key permissions before starting a batch.',
    ],
  },
  images: {
    title: 'Image generation',
    summary:
      'Turn a text prompt into an image with an OpenAI-compatible request.',
    group: 'reference',
    keywords: 'images 图片 文生图 gpt-image-2.6 nanobanana-3',
    method: 'POST',
    endpoint: '/v1/images/generations',
    body: [
      'Send a JSON request with a model ID and a prompt. The example starts with a single image and a 1024x1024 request size.',
    ],
    models: ['gpt-image-2.6', 'nanobanana-3'],
    examples: {
      curl: 'curl "https://gmvupup.com/v1/images/generations" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  --max-time 240 \\\n  -d \'{\n  "model": "gpt-image-2.6",\n  "prompt": "A lavender sneaker on pale sand, soft studio lighting.",\n  "n": 1,\n  "size": "1024x1024"\n}\'',
      python:
        'import os\nimport requests\n\nresponse = requests.post(\n    "https://gmvupup.com/v1/images/generations",\n    headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},\n    json={\n      "model": "gpt-image-2.6",\n      "prompt": "A lavender sneaker on pale sand, soft studio lighting.",\n      "n": 1,\n      "size": "1024x1024"\n    },\n    timeout=240,\n)\nresponse.raise_for_status()\nprint(response.json())',
      javascript:
        'const response = await fetch("https://gmvupup.com/v1/images/generations", {\n  method: "POST",\n  headers: {\n    Authorization: "Bearer " + process.env.GMVUPUP_API_KEY,\n    "Content-Type": "application/json",\n  },\n  body: JSON.stringify({\n    "model": "gpt-image-2.6",\n    "prompt": "A lavender sneaker on pale sand, soft studio lighting.",\n    "n": 1,\n    "size": "1024x1024"\n  }),\n  signal: AbortSignal.timeout(240000),\n});\nif (!response.ok) throw new Error("HTTP " + response.status);\nconsole.log(await response.json());',
    },
    fields: [
      {
        name: 'model',
        type: 'string',
        required: true,
        description: 'Exact model ID from the GMVUPUP catalog.',
      },
      {
        name: 'prompt',
        type: 'string',
        required: true,
        description:
          'Describe the subject, composition, materials and lighting.',
      },
      {
        name: 'n',
        type: 'integer',
        required: false,
        description:
          'The number of images; start with 1. Limits depend on the model.',
      },
      {
        name: 'size',
        type: 'string',
        required: false,
        description:
          'Requested size, for example 1024x1024. Read the actual dimensions of the returned image.',
      },
      {
        name: 'response_format',
        type: 'string',
        required: false,
        description:
          'Use url or b64_json when supported by the selected model.',
      },
    ],
    response:
      '{\n  "created": 1794096000,\n  "data": [\n    {\n      "b64_json": "BASE64_IMAGE_DATA"\n    }\n  ]\n}',
    notes: [
      'Read data[].url or data[].b64_json according to the actual response. A returned URL may expire; download and store the asset promptly.',
      'This page documents synchronous image requests. Do not assume an upstream async flag or polling URL is available on GMVUPUP.',
      'Advanced quality, format and transparency options depend on the model. Confirm support before using them in production.',
    ],
  },
  'image-edits': {
    title: 'Image editing',
    summary: 'Upload a reference image and describe the change you want.',
    group: 'reference',
    keywords:
      'edit edits 图生图 图片编辑 上传 multipart gpt-image-2.6 nanobanana-3',
    method: 'POST',
    endpoint: '/v1/images/edits',
    body: [
      'Use multipart/form-data for a local image upload. Preserve the parts you want to keep in your prompt, then describe the requested edit.',
    ],
    models: ['gpt-image-2.6', 'nanobanana-3'],
    examples: {
      curl: 'curl "https://gmvupup.com/v1/images/edits" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY" \\\n  --max-time 240 \\\n  -F "model=gpt-image-2.6" \\\n  -F "image=@reference.png" \\\n  -F "prompt=Change the background to pale lavender. Keep the product unchanged." \\\n  -F "n=1"',
      python:
        'import os\nimport requests\n\nwith open("reference.png", "rb") as image:\n    response = requests.post(\n        "https://gmvupup.com/v1/images/edits",\n        headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},\n        files={"image": ("reference.png", image, "image/png")},\n        data={\n            "model": "gpt-image-2.6",\n            "prompt": "Change the background to pale lavender.",\n            "n": "1",\n        },\n        timeout=240,\n    )\nresponse.raise_for_status()\nprint(response.json())',
      javascript:
        'import { readFile } from "node:fs/promises";\n\nconst form = new FormData();\nform.set("model", "gpt-image-2.6");\nform.set("image", new Blob([await readFile("reference.png")], {\n  type: "image/png",\n}), "reference.png");\nform.set("prompt", "Change the background to pale lavender.");\nform.set("n", "1");\nconst response = await fetch("https://gmvupup.com/v1/images/edits", {\n  method: "POST",\n  headers: { Authorization: "Bearer " + process.env.GMVUPUP_API_KEY },\n  body: form,\n  signal: AbortSignal.timeout(240000),\n});\nif (!response.ok) throw new Error("HTTP " + response.status);\nconsole.log(await response.json());',
    },
    fields: [
      {
        name: 'model',
        type: 'string',
        required: true,
        description: 'A model with image editing support in the catalog.',
      },
      {
        name: 'image',
        type: 'file',
        required: true,
        description: 'A local PNG, JPEG or WebP reference image.',
      },
      {
        name: 'prompt',
        type: 'string',
        required: true,
        description:
          'Describe the edit and the details that should stay unchanged.',
      },
    ],
    notes: [
      'Replace reference.png with your own file. Do not manually set Content-Type: application/json for this upload.',
      'Image editing support is declared in the model catalog. Check file and parameter limits for the selected model before sending.',
    ],
  },
  chat: {
    title: 'Chat completions',
    summary: 'Send messages and receive an assistant response.',
    group: 'reference',
    keywords:
      'Gemini 3.8 Flash 视频反推 分镜 MP4 chat messages 文本 对话 deepseek-v4.1-flash',
    method: 'POST',
    endpoint: '/v1/chat/completions',
    body: [
      'The example uses deepseek-v4.1-flash with a non-streaming response. Store your key server-side and send messages in order.',
    ],
    examples: {
      curl: 'curl "https://gmvupup.com/v1/chat/completions" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  --max-time 240 \\\n  -d \'{\n  "model": "deepseek-v4.1-flash",\n  "messages": [\n    {\n      "role": "user",\n      "content": "Write three short headlines for a new running shoe."\n    }\n  ],\n  "stream": false\n}\'',
      python:
        'import os\nimport requests\n\nresponse = requests.post(\n    "https://gmvupup.com/v1/chat/completions",\n    headers={"Authorization": "Bearer " + os.environ["GMVUPUP_API_KEY"]},\n    json={\n      "model": "deepseek-v4.1-flash",\n      "messages": [\n        {\n          "role": "user",\n          "content": "Write three short headlines for a new running shoe."\n        }\n      ],\n      "stream": False\n    },\n    timeout=240,\n)\nresponse.raise_for_status()\nprint(response.json())',
      javascript:
        'const response = await fetch("https://gmvupup.com/v1/chat/completions", {\n  method: "POST",\n  headers: {\n    Authorization: "Bearer " + process.env.GMVUPUP_API_KEY,\n    "Content-Type": "application/json",\n  },\n  body: JSON.stringify({\n    "model": "deepseek-v4.1-flash",\n    "messages": [\n      {\n        "role": "user",\n        "content": "Write three short headlines for a new running shoe."\n      }\n    ],\n    "stream": false\n  }),\n  signal: AbortSignal.timeout(240000),\n});\nif (!response.ok) throw new Error("HTTP " + response.status);\nconsole.log(await response.json());',
    },
    fields: [
      {
        name: 'model',
        type: 'string',
        required: true,
        description: 'A chat model available to your API key.',
      },
      {
        name: 'messages',
        type: 'array',
        required: true,
        description:
          'An ordered array of messages containing role and content.',
      },
      {
        name: 'stream',
        type: 'boolean',
        required: false,
        description:
          'The example uses false. Stream support depends on the model and interface.',
      },
    ],
    response:
      '{\n  "choices": [\n    {\n      "index": 0,\n      "message": {\n        "role": "assistant",\n        "content": "Example assistant response."\n      },\n      "finish_reason": "stop"\n    }\n  ],\n  "usage": {\n    "prompt_tokens": 18,\n    "completion_tokens": 8,\n    "total_tokens": 26\n  }\n}',
    notes: [
      'For a non-streaming response, read choices[0].message.content. Check the error body before treating the request as successful.',
      'Multimodal input, tools and streaming are separate capabilities. A model appearing in the catalog does not imply support for every optional feature.',
    ],
  },
  videos: {
    title: 'Video tasks',
    summary:
      'Create a video with HappyWan, Seedance or MiniMax. Track the task and download the result.',
    group: 'reference',
    keywords:
      'HappyWan 参考视频 首尾帧 图生视频 竖屏 video seedance 2.5 2.0 视频 异步 任务 价格 轮询',
    method: 'POST',
    endpoint: MODEL_API_ENDPOINTS.doubao.path,
    models: SEEDANCE_MODELS,
    body: [
      'Use the GMVUPUP API key with the Doubao endpoint and send a JSON body.',
    ],
    examples: SEEDANCE_API_EXAMPLES,
    fields: [
      {
        name: 'model',
        type: 'string',
        required: true,
        description:
          'Use doubao-seedance-2.5 or doubao-seedance-2.0 with your GMVUPUP API key.',
      },
      {
        name: 'content',
        type: 'object[]',
        required: true,
        description:
          'For text-to-video, send a text item in content. For references, use the native media item types supported by the model.',
      },
      {
        name: 'duration',
        type: 'integer',
        required: false,
        description:
          'Output duration in whole seconds. The example uses 4 seconds.',
      },
      {
        name: 'resolution',
        type: 'string',
        required: false,
        description:
          'Choose a resolution supported by the selected model. Both models support 480p, 720p and 1080p on GMVUPUP.',
      },
      {
        name: 'ratio',
        type: 'string',
        required: false,
        description:
          'Output aspect ratio. The text-to-video example uses 16:9.',
      },
    ],
    response: '{\n  "id": "task_YOUR_TASK_ID",\n  "status": "queued"\n}',
    followUp:
      'curl "https://gmvupup.com/doubao/api/v3/contents/generations/tasks/$TASK_ID" \\\n  -H "Authorization: Bearer $GMVUPUP_API_KEY"',
    notes: [
      'Save the task ID from the JSON body. Poll about every 10 seconds while queued or running. When succeeded, read content.video_url. The x-oneapi-request-id header is for support.',
      'A timeout does not cancel an existing task. Check the saved task ID before considering another submission.',
      'Download the signed result URL without your GMVUPUP API key.',
    ],
  },
  errors: {
    title: 'Errors & retries',
    summary: 'Understand the response before deciding what to retry.',
    group: 'help',
    keywords: 'error errors 400 401 403 429 500 错误 重试 超时',
    body: [
      'Check the HTTP status together with error.message and error.code when present. Save the request time, model and any returned request ID for troubleshooting.',
    ],
    response:
      '{\n  "error": {\n    "message": "Example error message",\n    "type": "invalid_request_error",\n    "code": "example_code"\n  }\n}',
    fields: [
      {
        name: '400',
        type: 'HTTP',
        required: false,
        description:
          'Check JSON syntax, required fields and model parameters before retrying.',
      },
      {
        name: '401 / 403',
        type: 'HTTP',
        required: false,
        description:
          'Check the API key, model access, group and available quota.',
      },
      {
        name: '429',
        type: 'HTTP',
        required: false,
        description: 'Reduce concurrency and follow Retry-After when provided.',
      },
      {
        name: '500 / 502 / 503',
        type: 'HTTP',
        required: false,
        description:
          'Inspect the error message and request record; use bounded retries when appropriate.',
      },
    ],
    notes: [
      'Do not retry a paid generation blindly after a timeout. The first request may still be running.',
      'Use exponential backoff with an upper limit for retryable failures. Stop retrying until you fix invalid parameters or permissions.',
    ],
  },
}

export function isDocTopic(value: string): value is DocTopic {
  return Object.hasOwn(DOC_PAGES, value)
}
