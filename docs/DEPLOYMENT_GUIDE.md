# MyRouter Observability Dashboard 部署文档

**版本**: v0.2.0  
**日期**: 2026-03-30  
**作者**: Architect 🏗️

---

## 1. 部署概述

### 1.1 新增组件
本次部署在 myrouter 网关基础上增加**可观测性 Dashboard**，提供实时指标监控。

### 1.2 端口说明
| 端口 | 服务 | 说明 |
|------|------|------|
| 8080 | myrouter 代理服务 | OpenAI-compatible API |
| 8081 | Dashboard Web UI | 指标监控界面 |

### 1.3 资源需求
- **内存**: 额外 +200MB（Dashboard + 指标存储）
- **CPU**: 开销 < 1%
- **存储**: 无磁盘写入（纯内存）

---

## 2. 部署前准备

### 2.1 环境要求
- **OS**: Linux/macOS
- **Go**: 1.21+ (编译依赖)
- **网络**: 可访问 ECharts CDN (cdn.jsdelivr.net)

### 2.2 配置文件更新
在现有 `config.yaml` 中新增 `observability` 配置段：

```yaml
# 原有配置保持不变
router:
  complexity_threshold: 5
  # ...

models:
  fast:
    # ...
  small:
    # ...
  big:
    # ...

# 新增可观测性配置
observability:
  enabled: true                   # 启用 Dashboard
  dashboard_addr: ":8081"        # Dashboard 监听地址
  retention: "1h"                 # 原始数据保留时长
  max_requests: 1000              # 内存保留请求数
  snapshot_interval: "5s"         # 快照更新间隔
```

### 2.3 配置检查清单
- [ ] `observability.enabled` 设置为 `true`
- [ ] `dashboard_addr` 端口未被占用
- [ ] 防火墙开放 Dashboard 端口（如需外部访问）

---

## 3. 部署步骤

### 3.1 编译构建

```bash
# 进入项目目录
cd ~/code/myrouter

# 拉取最新代码
git pull origin main

# 编译（交叉编译到 Linux，如部署目标为 Linux）
GOOS=linux GOARCH=amd64 go build -o gateway ./cmd/gateway

# 验证编译结果
./gateway --help
```

### 3.2 配置文件部署

```bash
# 备份现有配置
cp config.yaml config.yaml.bak.$(date +%Y%m%d)

# 合并新配置（将 observability 段追加到 config.yaml）
cat >> config.yaml << 'EOF'

# 可观测性 Dashboard 配置
observability:
  enabled: true
  dashboard_addr: ":8081"
  retention: "1h"
  max_requests: 1000
  snapshot_interval: "5s"
EOF

# 验证配置格式
gateway -config=config.yaml --dry-run 2>&1 || echo "配置验证失败"
```

### 3.3 服务部署

#### 方式一：直接启动（测试环境）

```bash
# 启动服务
./gateway -config=config.yaml -port=8080 &

# 检查进程
ps aux | grep gateway

# 检查端口监听
netstat -tlnp | grep -E '8080|8081'
```

#### 方式二：systemd 服务（生产环境）

创建服务文件 `/etc/systemd/system/myrouter.service`：

```ini
[Unit]
Description=MyRouter Model Gateway
After=network.target

[Service]
Type=simple
User=app
Group=app
WorkingDirectory=/opt/myrouter
ExecStart=/opt/myrouter/gateway -config=/opt/myrouter/config.yaml -port=8080
Restart=always
RestartSec=5

# 资源限制
LimitNOFILE=65535
MemoryMax=512M

[Install]
WantedBy=multi-user.target
```

启动服务：

```bash
# 重载 systemd
systemctl daemon-reload

# 启动服务
systemctl start myrouter

# 设置开机自启
systemctl enable myrouter

# 查看状态
systemctl status myrouter
```

---

## 4. 验证方法

### 4.1 健康检查

```bash
# 检查网关健康
 curl http://localhost:8080/health

# 预期输出
{
  "status": "healthy",
  "version": "v0.2.0",
  "timestamp": "2024-03-30T10:00:00Z"
}

# 检查 Dashboard 健康
 curl http://localhost:8081/api/v1/health

# 预期输出
{
  "status": "healthy",
  "version": "v0.2.0",
  "uptime": "running",
  "timestamp": "2024-03-30T10:00:00Z"
}
```

### 4.2 Dashboard 访问

```bash
# 浏览器打开 Dashboard
open http://localhost:8081/
# 或
xdg-open http://localhost:8081/
```

### 4.3 API 测试

```bash
# 发送测试请求
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "my-model",
    "messages": [{"role": "user", "content": "hello"}]
  }'

# 检查 Dashboard 是否记录到请求
curl http://localhost:8081/api/v1/snapshot

# 查看最近请求
curl http://localhost:8081/api/v1/requests/recent?limit=10
```

### 4.4 验证检查清单
- [ ] 网关服务正常启动（8080端口）
- [ ] Dashboard 服务正常启动（8081端口）
- [ ] 健康检查接口返回 200
- [ ] Dashboard 页面可正常访问
- [ ] 发送测试请求后 Dashboard 能看到指标

---

## 5. 故障排查

### 5.1 常见问题

#### 问题1: Dashboard 无法访问
```bash
# 检查端口监听
netstat -tlnp | grep 8081

# 检查防火墙
iptables -L -n | grep 8081

# 查看日志
journalctl -u myrouter -f | grep dashboard
```

#### 问题2: 指标不更新
```bash
# 检查指标采集是否启用
 curl http://localhost:8081/api/v1/snapshot

# 发送测试请求，检查是否被记录
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "my-model", "messages": [{"role": "user", "content": "test"}]}'

# 检查最近请求列表
curl http://localhost:8081/api/v1/requests/recent
```

#### 问题3: 内存占用过高
```bash
# 查看内存使用
ps aux | grep gateway

# 调整配置，减少保留请求数
# 修改 config.yaml:
# observability:
#   max_requests: 500  # 从 1000 减少到 500
```

### 5.2 日志位置

```bash
# 标准输出/日志
journalctl -u myrouter -f

# 自定义日志目录（如配置中指定）
tail -f logs/gateway.log
tail -f logs/content.log
```

### 5.3 紧急回滚

如需回滚到无 Dashboard 版本：

```bash
# 停止服务
systemctl stop myrouter

# 修改配置，禁用 Dashboard
sed -i 's/enabled: true/enabled: false/' config.yaml

# 重启服务
systemctl start myrouter

# 或使用旧版本二进制
# cp gateway.backup gateway
# systemctl restart myrouter
```

---

## 6. 配置参考

### 6.1 完整配置示例

```yaml
# config.yaml 完整示例

router:
  complexity_threshold: 5
  return_routing_reason: false
  bypass_fast_model: false
  default_model: "big"
  fallback:
    enabled: true
    retry_on_empty: true
    retry_on_error: true

models:
  fast:
    name: "qwen2.5-7b"
    api_base: "http://localhost:8000/v1"
    api_key: "${FAST_API_KEY}"
    timeout_ms: 5000
    parameters:
      temperature: 0.1
      max_tokens: 256

  small:
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "${SMALL_API_KEY}"
    timeout_ms: 30000
    parameters:
      temperature: 0.7
      max_tokens: 4096

  big:
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "${BIG_API_KEY}"
    timeout_ms: 120000
    parameters:
      temperature: 0.7
      max_tokens: 8192

logging:
  level: "info"
  log_dir: "logs"
  content_log:
    enabled: true
    filename: "content.log"

# 可观测性 Dashboard 配置
observability:
  enabled: true
  dashboard_addr: ":8081"
  retention: "1h"
  max_requests: 1000
  snapshot_interval: "5s"
```

### 6.2 环境变量

| 变量 | 说明 | 示例 |
|------|------|------|
| `FAST_API_KEY` | Fast 模型 API Key | `sk-xxx` |
| `SMALL_API_KEY` | Small 模型 API Key | `sk-xxx` |
| `BIG_API_KEY` | Big 模型 API Key | `sk-xxx` |

---

## 7. 联系信息

如有问题，请联系：
- **开发团队**: myrouter-dev@company.com
- **值班人员**: SRE 值班群

---

**文档版本**: v1.0  
**最后更新**: 2026-03-30  
**维护者**: Architect 🏗️
