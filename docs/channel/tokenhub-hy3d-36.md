# 腾讯 TokenHub Hy3D 3.6

NewAPI 通过原生异步任务接口接入腾讯广州的 `hy-3d-3.6`。2026-11-27 核对的接口支持单图、多视角、带纹理模型和纯几何模型。[腾讯调用指南](https://cloud.tencent.com/document/product/1823/141364)

## 渠道与计费

在 NewAPI 选择「腾讯云 TokenHub 3D」（类型 `65`），填写腾讯 TokenHub API Key。Base URL 可留空或填 `https://tokenhub.tencentmaas.com`。声明模型 `hy-3d-3.6`。如需给客户使用不同名称，将该名称映射到 `hy-3d-3.6`，并为客户实际请求的名称设置按次模型价格。

NewAPI 预扣配置的单次价格并应用分组倍率。查询不再次扣费，成功后保持单次费用，后台确认任务失败后退款。混元积分为腾讯侧成本，和 NewAPI 的客户价格独立。[TokenHub 计费说明](https://cloud.tencent.com/document/product/1823/130054)

## 调用

```bash
curl "$NEWAPI_BASE/v1/api/3d/submit" \
  -H "Authorization: Bearer $NEWAPI_KEY" \
  -H 'Content-Type: application/json' \
  --data '{"model":"hy-3d-3.6","image_url":"https://example.com/front.png","generate_type":"Geometry","result_format":"stl"}'

curl "$NEWAPI_BASE/v1/api/3d/query" \
  -H "Authorization: Bearer $NEWAPI_KEY" \
  -H 'Content-Type: application/json' \
  --data '{"id":"task_..."}'
```

提交可传 `image_url` 或 `image_base64` 二选一。Base64 原图支持 JPEG、PNG、WebP，每边 128–5000 像素，解码后最大 6 MB。多视角提交需要在 `image_url` 放正面图，其他视角放在 `multi_view_images`，每个视角限一张。图片 URL 由腾讯读取。省略 `prompt`、`style` 和 `stream`。

默认生成带纹理的 `Normal`，选 `Geometry` 生成白模。目标面数 `face_count` 范围为 1,000–2,000,000。多视角的 `Normal` 可用 `ao_strength`，范围为 0–1。明确传入的 `false` 和 `0` 会保留。`result_format` 可指定 `stl`、`usdz` 或 `fbx`。省略时 `Normal` 返回 OBJ 和 GLB，`Geometry` 返回 GLB。

用 NewAPI 返回的 `id` 查任务，可省略 `model`。负责轮询的主节点需要启用 `UPDATE_TASK`。后台每 15 秒启动一轮轮询，查询返回最近一次保存的状态，结果在 `completed` 后出现在 `data`。已有任务在令牌额度用完后仍可查询，过期或停用的令牌无法查询。任务只对所属 NewAPI 用户开放，24 小时后过期。后台查询绑定原渠道和原 Key，提交请求发出后不会自动重发。结果文件和预览使用腾讯给出的下载地址。

提交失败时，响应的 `data.upstream_code` 和 `data.upstream_request_id` 会保留腾讯返回的错误标识，便于对照腾讯日志。后台查询若收到 `FailedOperation.JobNotFound`，会保留已有任务状态并等待下一轮轮询。任务达到本地超时后按原有规则处理。 [腾讯错误码](https://cloud.tencent.com/document/product/1823/131595)
