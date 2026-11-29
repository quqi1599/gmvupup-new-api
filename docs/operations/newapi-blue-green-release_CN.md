# NewAPI 先启动后切流发布

2026-11-21 旧流程在单实例上先关闭监听、等待在途请求，再创建候选容器。NewAPI 在关停期默认等待 120 秒，候选启动后还要初始化数据库，服务器状态探针测到 138.095 秒不可用。

新版由固定的 HAProxy origin 转发每个 HTTP 请求。现役容器仍可用时，候选在独立端口启动。验证通过后，HAProxy Runtime API 一次更新活动后端，无须重载代理。旧 SSE 和 WebSocket 继续走原后端，最多等 60 秒，从切流开始计时。到期可中断仍未完成的请求。HAProxy 不重放模型请求。

## 首次迁入固定入口

1. 确认生产主机、现役镜像、`/opt/new-api/docker-compose.yml` 及所有 origin 使用方。盘点公网和内部 Caddy、Nginx、监控与直连调用，核对实际使用 3000 的源地址和转发客户端 IP 的规则。
2. 验证 SQL、Redis、内存和磁盘容量足以承载两实例并行。确认现役和基础 Compose 使用同步写入。若启用了 `BATCH_UPDATE_ENABLED`，首迁前先安排停用，核对旧版进程内待写用量已刷完再切换，以免强制停旧容器时丢账。准备受限的平台测试令牌，可访问 `/v1/models`，文件仅管理员可读。两实例使用相同的 `SESSION_SECRET` 和必要的 `CRYPTO_SECRET`。旧实例若使用启动时生成的会话密钥，首次配置固定密钥可能要求现有网页会话重新登录。
3. 在 origin 主机安装 HAProxy，创建管理员专用目录 `/opt/new-api/blue-green`，将 `scripts/newapi-release/haproxy.cfg` 放入该目录，写入初始映射 `active legacy`。通过防火墙只准现有可信入口访问 13000。保留原 3000 用于迁移和回退。13001/13002 只绑定 loopback。核对 HAProxy 安装路径，验证并启用 `newapi-origin.service`，确认本机 13000 返回现役版本。
4. 逐一把各入口的 NewAPI origin 目标改到 13000。每处验证公开 Host/SNI 上的 `/api/status`、认证模型列表及流式请求，再处理下一处。通过各入口的有效配置及 HAProxy 转发计数确认请求经过固定代理。若迁移失败，恢复该入口到原 3000。全部迁完才允许停止原容器。
5. 停用原先先停后起的发布脚本、自动拉取工具及针对旧 Compose 服务的自愈操作。保留基础 Compose 和旧容器作为首次迁移回退材料。新容器复用基础 Compose 的业务环境、网络和已有挂载。

## 每次发布

沿用现有工作流构建和签名镜像，核验 CI 成功、固定 digest 和 OCI revision。候选必须包含发布激活机制。蓝绿实例共享业务数据库，候选启动时跳过自动结构迁移。若依赖新结构，先完成可与现役版本并存的迁移，再验证两版兼容性。

```sh
python3 scripts/newapi-release/deploy.py \
  --image "$VERIFIED_IMAGE_DIGEST" --revision "$VERIFIED_COMMIT_SHA" \
  --probe-token-file /opt/new-api/secrets/release-probe-token \
  --ingress https://gpt-agent.cc --ingress https://api.llm-token.cn \
  --schema-compatible
```

把所有已迁移的公开入口传入 `--ingress`。脚本读回活动后端和现役版本，再启动另一槽。候选通过带版本约束的 `/api/status` 和认证的 `/v1/models` 后才切流。切流后验证固定入口与公网版本。失败则先恢复原后端，确认原版本生效，再停止候选。成功后等待旧后端在途请求，按剩余时间停止旧实例。旧实例退出后才打开候选的周期任务，避免两个实例同时更新渠道、刷新凭据或重置订阅。发布后使用平台测试令牌验证实际流式任务并核对公网错误率。

## 中断与回退

- `pending.json` 存在时禁止第二次发布。先读取 HAProxy 运行态、磁盘映射、两个容器和公网实际版本。两份映射可能在进程意外退出时暂时不同，判断流量走向以运行态为准。旧容器 ID、候选槽和版本在该记录中。
- 旧容器在运行而候选不健康时，恢复磁盘和运行态映射到旧槽，验证旧版本后停止候选。旧容器已停止、候选正常时，确认原容器仍已停止，再补写候选槽的 `active` 文件，核对日志出现 `release background jobs activated`。确认版本及后台任务后归档待处理记录。
- 完整切换后需回退时，用上一已签名且兼容的蓝绿镜像按同一流程发布。首次迁移的 legacy 容器不具备激活机制，回退到 legacy 需单独处理后台任务交接和现役会话。
- 正式首发记录候选启动、代理切流、旧实例停止及连续公网探针失败区间。生产中断时间和在途表现以正式首发实测为准。

本机验证命令为 `HAPROXY=/path/to/haproxy python3 scripts/newapi-release/test_deploy.py -v`。测试使用真实 HAProxy、两个 HTTP 后端和 Docker 替身，覆盖旧 SSE 续完和入口验收失败后回退。
