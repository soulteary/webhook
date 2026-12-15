# 迁移指南

## 从 7.4.3 升级到 7.4.4

保留当前镜像变体，将版本更新到 7.4.4。触发规则安全修复和依赖变化见[发行说明](../releases/7.4.4.md)。使用 `not` 触发规则的部署应验证：缺少所引用参数的请求现在会被拒绝。

如果直接从 7.4.2 升级，本版本还包含 7.4.3 发布的 Go 1.27.5 工具链和 `golang.org/x/net` v0.64.0 更新。

## 从 7.4.1 升级到 7.4.2

保留当前镜像变体，将版本更新到 7.4.2。依赖和文件监听器的变化见[发行说明](../releases/7.4.2.md)。

## 从 7.3.4 升级到 7.4.0

Hook 定义无需迁移，但本次版本有以下默认行为变化，切换生产流量前请逐项确认：

- Config UI：在配置 `-config-ui-token` / `CONFIG_UI_TOKEN` 之前，“保存到目录”不可用。配置后，保存接口要求在 `X-Config-UI-Token` 请求头中携带该令牌。
- 反向代理之后的限流：只有请求来自 `-trusted-proxies` / `TRUSTED_PROXIES` 列出的地址时，才会采用 `X-Forwarded-For` / `X-Real-IP`。未配置时，所有请求共用代理地址的单 IP 配额。
- 异步 Hook：所有执行槽位在获取超时时间内持续占满时，请求会收到带 `Retry-After` 的 `503`，而不再返回成功。发送方应当重试。
- 可信代理列表：`-trusted-proxies` / `TRUSTED_PROXIES` 中只要有一项不是 IP 地址或 CIDR 网段，整个列表都会被忽略，并在启动时输出警告，此时不会采用转发请求头。
- Multipart 请求：`multipart/form-data` 请求体在解析前会完整读入内存，上限为 `-max-request-body-size`，以便签名规则覆盖原始请求体。请按可接受的最大上传调整该上限和进程内存。
- 启用 Redis 时的健康与就绪检查：Redis 不响应 `PING` 期间，`/health` 和 `/readyz` 会报告不健康。依据就绪探针调度的编排系统会在 Redis 故障期间将实例移出服务。

还需检查依赖了本次被收紧行为的配置：按字符串前缀匹配、或通过符号链接指向目录之外的 `-allowed-command-paths` 目录条目；配置值为空的 `value` 匹配规则；`multipart/form-data` 请求的签名（现在按原始请求体计算）；以及未启用 `-x-request-id` 时由客户端传入的 `X-Request-Id`。

保留原有容器变体和持久化挂载，仅将版本后缀更新为 `7.4.0`，验证 Hook 并测试代表性的签名请求。完整变更见 [CHANGELOG](https://github.com/soulteary/webhook/blob/7.4.0/CHANGELOG.md)。

## 从 7.3.3 升级到 7.3.4

本次是依赖维护版本，无需迁移 Hook 或配置。保留原有容器变体和持久化挂载，仅将版本后缀更新为 `7.3.4`。切换生产流量前验证 Hook 并测试代表性的签名请求；使用 Redis 分布式限流的部署还应检查共享配额。


本指南帮助您从 Webhook 的先前版本或原始 webhook 项目迁移到此 fork。

## 目录

1. [从原始 Webhook 迁移](#从原始-webhook-迁移)
2. [版本间升级](#版本间升级)
3. [破坏性更改](#破坏性更改)
4. [配置迁移](#配置迁移)
5. [功能添加](#功能添加)
6. [迁移检查清单](#迁移检查清单)

---

## 从原始 Webhook 迁移

此 fork (soulteary/webhook) 基于原始 webhook 项目 (adnanh/webhook)，在安全性、性能和功能方面有显著改进。

### 主要差异

1. **安全增强:**
   - 命令路径白名单
   - 参数验证和限制
   - 严格模式防止命令注入
   - 改进的日志记录和脱敏

2. **性能改进:**
   - 更好的并发控制
   - 可配置的超时
   - 速率限制支持
   - 优化的请求处理

3. **新功能:**
   - Prometheus 指标端点
   - 健康检查端点
   - 增强的错误处理
   - 更好的日志记录和调试

4. **配置兼容性:**
   - 兼容原始 Hook 配置是持续维护目标，但不代表跨 Major Version 的无条件保证
   - 提供额外的安全和性能参数
   - 默认 `compat` Profile 保持历史运行时默认行为；`secure` 是显式启用的更严格模式

### 兼容性契约

项目会测试 Hook JSON/YAML 兼容性，并将回归视为缺陷。但 Major Version 仍可能调整运行时行为、HTTP 错误契约、CLI 参数、默认值和 Release 资产命名。升级时应阅读跨越版本的全部 Release Notes，并在预发布环境校验；不能仅凭 Hook Schema 兼容就判断升级无风险。

### 迁移步骤

1. **备份当前配置:**
   ```bash
   cp hooks.json hooks.json.backup
   cp /path/to/webhook /path/to/webhook.backup
   ```

2. **下载新版本:**
   ```bash
   # 下载带版本号的 Release 压缩包
   VERSION=7.4.0
   wget "https://github.com/soulteary/webhook/releases/download/${VERSION}/webhook_${VERSION}_linux_amd64.tar.gz"
   tar -xzf "webhook_${VERSION}_linux_amd64.tar.gz"
   
   # 或使用 Docker
   docker pull soulteary/webhook:latest
   ```

3. **测试配置:**
   ```bash
   # 验证配置
   ./webhook -validate-config -hooks hooks.json
   ```

4. **逐步迁移:**
   - 从测试环境开始
   - 如果可能，并行运行两个版本
   - 监控问题
   - 逐步迁移生产环境

5. **更新配置（可选）:**
   - 添加安全参数（推荐）
   - 配置速率限制
   - 设置监控端点

### 推荐的安全更新

迁移后，增强安全性：

```bash
# 添加命令路径白名单
webhook \
  -allowed-command-paths="/usr/bin,/opt/scripts" \
  -strict-mode \
  -hooks hooks.json

# 或通过环境变量
export ALLOWED_COMMAND_PATHS="/usr/bin,/opt/scripts"
export STRICT_MODE=true
webhook -hooks hooks.json
```

---

## 版本间升级

### 一般升级流程

1. **审查发布说明:**
   - 检查破坏性更改
   - 审查新功能
   - 注意已弃用的功能

2. **备份:**
   ```bash
   # 备份配置
   cp hooks.json hooks.json.backup
   
   # 备份二进制文件
   cp /usr/local/bin/webhook /usr/local/bin/webhook.backup
   ```

3. **在预发布环境测试:**
   - 将新版本部署到预发布环境
   - 运行完整测试套件
   - 验证所有 hook 正常工作

4. **更新:**
   ```bash
   # 下载新版本
   VERSION=X.X.X
   wget "https://github.com/soulteary/webhook/releases/download/${VERSION}/webhook_${VERSION}_linux_amd64.tar.gz"
   tar -xzf "webhook_${VERSION}_linux_amd64.tar.gz"
   
   # 替换二进制文件
   sudo install -m 0755 webhook /usr/local/bin/webhook
   ```

5. **重启服务:**
   ```bash
   # systemd
   sudo systemctl restart webhook
   
   # Docker
   docker restart webhook-container
   ```

6. **验证:**
   ```bash
   # 检查版本
   webhook -version
   
   # 检查健康状态
   curl http://localhost:9000/health
   
   # 测试 hook
   curl http://localhost:9000/hooks/test-hook
   ```

### 特定版本升级

#### 升级到 3.6.x

**新功能:**
- Prometheus 指标端点
- 健康检查端点
- 增强的错误响应
- 改进的日志记录

**配置更改:**
- 无破坏性更改
- 可选：添加安全参数
- 可选：配置速率限制

**迁移:**
```bash
# 无需配置更改
# 可选：添加安全设置
webhook \
  -allowed-command-paths="/usr/bin,/opt/scripts" \
  -strict-mode \
  -hooks hooks.json
```

#### 升级到 3.5.x

**新功能:**
- 速率限制支持
- 增强的超时配置
- 改进的并发控制

**配置更改:**
- 速率限制的新可选参数
- 新的超时参数

**迁移:**
```bash
# 现有配置按原样工作
# 可选：启用速率限制
webhook \
  -rate-limit-enabled \
  -rate-limit-rps=100 \
  -rate-limit-burst=20 \
  -hooks hooks.json
```

---

## 破坏性更改

### 配置文件格式

**状态:** Hook 配置兼容是项目目标，但不能代替对 Major Version 变化的审查。

现有 adnanh/webhook 配置在 `compat` Profile 下通常可以直接通过校验。升级生产环境前，仍应对准确配置执行校验，并测试触发、拒绝和错误路径。

### 命令行参数

**状态:** 向后兼容，有新增。

所有原始命令行参数都受支持。新参数是可选的，具有合理的默认值。

### API 端点

**状态:** 完全向后兼容。

所有原始端点按以前的方式工作。新端点（`/health`、`/metrics`）是新增的，不影响现有功能。

### 行为更改

1. **错误响应:**
   - 错误响应现在包括带请求 ID 的 JSON 格式
   - 仍支持纯文本格式以保持向后兼容
   - 更详细的错误消息

2. **日志记录:**
   - 增强的日志格式
   - 请求 ID 跟踪
   - 更好的错误上下文

3. **安全性:**
   - `compat` 保持历史默认行为
   - `secure` 默认启用仅 POST、严格参数检查、限流、请求 ID 与审计日志，并要求命令白名单
   - 增强的验证
   - 更好的错误处理

---

## 配置迁移

### 添加安全参数

**之前:**
```bash
webhook -hooks hooks.json
```

**之后（推荐）:**
```bash
webhook \
  -allowed-command-paths="/usr/bin,/opt/scripts" \
  -strict-mode \
  -max-arg-length=1048576 \
  -max-total-args-length=10485760 \
  -max-args-count=1000 \
  -hooks hooks.json
```

### 添加性能参数

**之前:**
```bash
webhook -hooks hooks.json
```

**之后（可选）:**
```bash
webhook \
  -max-concurrent-hooks=20 \
  -hook-timeout-seconds=60 \
  -rate-limit-enabled \
  -rate-limit-rps=100 \
  -hooks hooks.json
```

### 环境变量

您可以从命令行参数迁移到环境变量：

**之前:**
```bash
webhook -hooks hooks.json -verbose -port 9000
```

**之后:**
```bash
export HOOKS=/path/to/hooks.json
export VERBOSE=true
export PORT=9000
webhook
```

### Docker 迁移

**之前（原始）:**
```bash
docker run -d \
  -p 9000:9000 \
  -v /path/to/hooks.json:/etc/webhook/hooks.json \
  adnanh/webhook:latest
```

**之后（此 Fork）:**
```bash
docker run -d \
  -p 9000:9000 \
  -v /path/to/hooks.json:/etc/webhook/hooks.json \
  -e ALLOWED_COMMAND_PATHS="/usr/bin,/opt/scripts" \
  -e STRICT_MODE=true \
  soulteary/webhook:latest
```

---

## 功能添加

### 新端点

1. **健康检查:**
   ```bash
   curl http://localhost:9000/health
   # 响应: {"status":"ok"}
   ```

2. **指标:**
   ```bash
   curl http://localhost:9000/metrics
   # Prometheus 格式指标
   ```

### 新配置选项

1. **安全:**
  - `-allowed-command-paths`
  - `-strict-mode`
  - `-max-arg-length`
  - `-max-total-args-length`
  - `-max-args-count`

2. **性能:**
  - `-rate-limit-enabled`
  - `-rate-limit-rps`
  - `-rate-limit-burst`
  - `-max-concurrent-hooks`
  - `-hook-timeout-seconds`
  - `-hook-execution-timeout`

3. **HTTP 服务器:**
  - `-read-header-timeout-seconds`
  - `-read-timeout-seconds`
  - `-write-timeout-seconds`
  - `-idle-timeout-seconds`
  - `-max-header-bytes`

### 增强功能

1. **错误处理:**
   - JSON 错误响应
   - 请求 ID 跟踪
   - 更好的错误上下文

2. **日志记录:**
   - 结构化日志
   - 请求 ID 关联
   - 增强的调试输出

3. **监控:**
   - Prometheus 指标
   - 健康检查端点
   - 系统指标

### 可观测与合规

本 fork 还支持：

- **分布式追踪（OpenTelemetry/OTLP）：** 将追踪数据导出到任意兼容 OTLP 的后端。使用 `-tracing-enabled`、`-otlp-endpoint`、`-tracing-service-name`。
- **审计日志：** 将 hook 执行与请求记录到 file、Redis 或 database。使用 `-audit-enabled`、`-audit-storage-type`、`-audit-file-path` 及相关选项。
- **基于 Redis 的分布式限流：** 在多实例间共享限流状态。使用 `-redis-enabled`、`-redis-addr`、`-rate-limit-window` 及相关选项。

完整参数与环境变量说明见 [配置参数](Webhook-Parameters.md)。

---

## 迁移检查清单

### 迁移前

- [ ] 审查发布说明和变更日志
- [ ] 备份当前配置
- [ ] 备份当前二进制文件/容器
- [ ] 在预发布环境测试
- [ ] 记录当前设置

### 迁移步骤

- [ ] 下载新版本
- [ ] 验证配置
- [ ] 更新配置（如需要）
- [ ] 部署到预发布环境
- [ ] 运行测试套件
- [ ] 监控问题
- [ ] 部署到生产环境
- [ ] 验证功能

### 迁移后

- [ ] 验证所有 hook 工作
- [ ] 检查监控端点
- [ ] 审查日志中的错误
- [ ] 更新文档
- [ ] 培训团队新功能
- [ ] 设置告警（如果使用指标）

### 安全增强（推荐）

- [ ] 添加命令路径白名单
- [ ] 启用严格模式
- [ ] 设置参数限制
- [ ] 配置速率限制
- [ ] 审查和更新触发规则
- [ ] 设置监控

### 性能调优（可选）

- [ ] 配置并发限制
- [ ] 设置适当的超时
- [ ] 启用速率限制
- [ ] 设置指标收集
- [ ] 配置告警

---

## 回滚程序

如果需要回滚：

1. **停止当前服务:**
   ```bash
   sudo systemctl stop webhook
   # 或
   docker stop webhook-container
   ```

2. **恢复备份:**
   ```bash
   # 恢复二进制文件
   sudo cp /usr/local/bin/webhook.backup /usr/local/bin/webhook
   
   # 恢复配置（如果已更改）
   cp hooks.json.backup hooks.json
   ```

3. **重启服务:**
   ```bash
   sudo systemctl start webhook
   # 或
   docker start webhook-container
   ```

4. **验证:**
   ```bash
   curl http://localhost:9000/health
   ```

---

## 获取帮助

如果在迁移过程中遇到问题：

1. **查看文档:**
   - [故障排查指南](Troubleshooting.md)
   - [API 参考](API-Reference.md)
   - [配置参数](Webhook-Parameters.md)

2. **审查日志:**
   ```bash
   # 启用详细日志
   webhook -hooks hooks.json -verbose
   
   # 检查错误
   grep -i error /var/log/webhook.log
   ```

3. **测试配置:**
   ```bash
   webhook -validate-config -hooks hooks.json
   ```

4. **报告问题:**
   - 包含版本信息
   - 提供配置（已脱敏）
   - 包含相关日志
   - 描述采取的迁移步骤

---

## 其他资源

- [安全最佳实践](Security-Best-Practices.md) - 安全建议
- [性能调优](Performance-Tuning.md) - 性能优化
- [故障排查指南](Troubleshooting.md) - 常见问题和解决方案
- [API 参考](API-Reference.md) - API 文档
