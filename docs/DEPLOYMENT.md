# 部署指南

> 本文档详细介绍 MyRouter 在生产环境的部署方案

## 📋 目录

- [环境要求](#环境要求)
- [快速部署](#快速部署)
- [Docker 部署](#docker-部署)
- [Systemd 部署](#systemd-部署)
- [配置详解](#配置详解)
- [监控与告警](#监控与告警)
- [故障排查](#故障排查)

---

## 环境要求

### 最低配置

| 资源 | 要求 |
|------|------|
| CPU | 2 核 |
| 内存 | 512 MB |
| 磁盘 | 1 GB（日志需要更多）|
| 网络 | 内网可访问模型服务 |

### 软件依赖

- **OS**: Linux (Ubuntu 20.04+/CentOS 7+) / macOS 12+
- **Go**: 1.21+ (如需从源码编译)
- **Docker**: 20.10+ (如使用容器部署)

### 端口说明

| 端口 | 用途 | 说明 |
|------|------|------|
| 8080 | Gateway API | 对外提供 OpenAI-compatible API |
| 8081 | Dashboard | 监控面板（可选）|

---

## 快速部署

### 方式一：Docker Compose（最简单）

```bash
# 1. 创建工作目录
mkdir -p ~/myrouter && cd ~/myrouter

# 2. 创建配置文件
cat > config.yaml << 'EOF'
router:
  bypass_fast_model: true
  default_model: "big"

models:
  small:
    name: "qwen2.5-32b"
    api_base: "http://host.docker.internal:8001/v1"
    api_key: "${SMALL_API_KEY}"
  
  big:
    name: "deepseek-v3"
    api_base: "http://host.docker.internal:8002/v1"
    api_key: "${BIG_API_KEY}"

logging:
  level: "info"
  log_dir: "logs"

observability:
  enabled: true
  dashboard_addr: ":8081"
EOF

# 3. 创建 docker-compose.yml
cat > docker-compose.yml << 'EOF'
version: '3.8'

services:
  gateway:
    image: ghcr.io/yourusername/myrouter:latest
    container_name: myrouter
    restart: unless-stopped
    ports:
      - "8080:8080"
      - "8081:8081"
    volumes:
      - ./config.yaml:/app/config.yaml:ro
      - ./logs:/app/logs
      - ./data:/app/data
    environment:
      - SMALL_API_KEY=${SMALL_API_KEY}
      - BIG_API_KEY=${BIG_API_KEY}
    command: ["./gateway", "--config", "config.yaml", "--port", "8080"]
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost:8080/health"]
      interval: 30s
      timeout: 10s
      retries: 3
EOF

# 4. 启动服务
export SMALL_API_KEY="sk-xxx"
export BIG_API_KEY="sk-yyy"
docker-compose up -d

# 5. 验证
curl http://localhost:8080/health
```

### 方式二：二进制部署

```bash
# 1. 下载预编译二进制
wget https://github.com/yourusername/myrouter/releases/latest/download/myrouter-linux-amd64
chmod +x myrouter-linux-amd64

# 2. 准备配置文件（同上）
mkdir -p logs data

# 3. 启动（前台运行测试）
export SMALL_API_KEY="sk-xxx"
export BIG_API_KEY="sk-yyy"
./myrouter-linux-amd64 --config config.yaml --port 8080

# 4. 后台运行（生产环境用 systemd）
```

---

## Docker 部署

### 直接使用 Docker

```bash
# 拉取镜像
docker pull ghcr.io/yourusername/myrouter:latest

# 运行容器
docker run -d \
  --name myrouter \
  --restart unless-stopped \
  -p 8080:8080 \
  -p 8081:8081 \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  -v $(pwd)/logs:/app/logs \
  -v $(pwd)/data:/app/data \
  -e SMALL_API_KEY="sk-xxx" \
  -e BIG_API_KEY="sk-yyy" \
  ghcr.io/yourusername/myrouter:latest
```

### 常用 Docker 命令

```bash
# 查看日志
docker logs -f myrouter

# 重启服务
docker restart myrouter

# 停止服务
docker stop myrouter

# 进入容器
docker exec -it myrouter sh
```

---

## Systemd 部署

适用于生产环境的 Linux 服务器。

### 1. 安装二进制

```bash
# 创建目录
sudo mkdir -p /opt/myrouter/{bin,logs,data}

# 下载二进制
sudo wget -O /opt/myrouter/bin/gateway \
  https://github.com/yourusername/myrouter/releases/latest/download/myrouter-linux-amd64
sudo chmod +x /opt/myrouter/bin/gateway

# 创建配置文件
sudo tee /opt/myrouter/config.yaml > /dev/null << 'EOF'
router:
  bypass_fast_model: true
  default_model: "big"

models:
  small:
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "${SMALL_API_KEY}"
    timeout_ms: 30000

  big:
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "${BIG_API_KEY}"
    timeout_ms: 120000

logging:
  level: "info"
  log_dir: "logs"
  content_log:
    enabled: true
    filename: "content.log"

observability:
  enabled: true
  dashboard_addr: ":8081"
  db_path: "data/metrics.db"
EOF
```

### 2. 创建 systemd 服务

```bash
sudo tee /etc/systemd/system/myrouter.service > /dev/null << 'EOF'
[Unit]
Description=MyRouter Model Gateway
After=network.target
Documentation=https://github.com/yourusername/myrouter

[Service]
Type=simple
User=root
Group=root
WorkingDirectory=/opt/myrouter
ExecStart=/opt/myrouter/bin/gateway \
  --config /opt/myrouter/config.yaml \
  --port 8080 \
  --host 0.0.0.0
Restart=always
RestartSec=5

# 环境变量
Environment="SMALL_API_KEY=your-small-key"
Environment="BIG_API_KEY=your-big-key"

# 资源限制
LimitNOFILE=65535
MemoryMax=1G

# 日志
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF
```

### 3. 启动服务

```bash
# 重载 systemd
sudo systemctl daemon-reload

# 启动服务
sudo systemctl start myrouter

# 设置开机自启
sudo systemctl enable myrouter

# 查看状态
sudo systemctl status myrouter

# 查看日志
sudo journalctl -u myrouter -f
```

### 4. 服务管理命令

```bash
# 启动
sudo systemctl start myrouter

# 停止
sudo systemctl stop myrouter

# 重启
sudo systemctl restart myrouter

# 查看状态
sudo systemctl status myrouter

# 查看日志（实时）
sudo journalctl -u myrouter -f

# 查看最近 100 行日志
sudo journalctl -u myrouter -n 100
```

---

## 配置详解

### 完整配置示例

```yaml
# router - 路由策略配置
router:
  # 复杂度阈值（1-10），超过阈值路由至 Big 模型
  complexity_threshold: 5
  
  # 是否在响应中返回路由决策理由
  return_routing_reason: false
  
  # 是否开启 Bypass 模式（跳过复杂度分析）
  bypass_fast_model: false
  
  # Bypass 时的默认模型
  default_model: "big"
  
  # 降级配置
  fallback:
    enabled: true
    retry_on_empty: true    # 空响应时重试
    retry_on_error: true    # 错误时重试

# models - 模型配置
models:
  # Fast 模型：复杂度预判
  fast:
    name: "qwen2.5-7b"
    api_base: "http://localhost:8000/v1"
    api_key: "${FAST_API_KEY}"
    timeout_ms: 5000
    parameters:
      temperature: 0.1
      max_tokens: 256
  
  # Small 模型：处理简单任务
  small:
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "${SMALL_API_KEY}"
    timeout_ms: 30000
    parameters:
      temperature: 0.7
      max_tokens: 4096
  
  # Big 模型：处理复杂任务
  big:
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "${BIG_API_KEY}"
    timeout_ms: 120000
    parameters:
      temperature: 0.7
      max_tokens: 8192

# logging - 日志配置
logging:
  level: "info"              # debug | info | warn | error
  log_dir: "logs"
  content_log:
    enabled: true            # 记录请求/响应内容
    filename: "content.log"

# observability - 可观测性配置
observability:
  enabled: true
  dashboard_addr: ":8081"
  db_path: "data/metrics.db"
  retention: "168h"          # 数据保留 7 天
  snapshot_interval: "5s"
```

### 环境变量

配置文件支持环境变量替换：

| 语法 | 说明 |
|------|------|
| `${VAR}` | 必需变量，未设置会报错 |
| `${VAR:default}` | 带默认值的变量 |

常用变量：

```bash
export FAST_API_KEY="sk-xxx"    # Fast 模型 API Key
export SMALL_API_KEY="sk-xxx"   # Small 模型 API Key
export BIG_API_KEY="sk-xxx"     # Big 模型 API Key
```

---

## 监控与告警

### 健康检查

```bash
# 基础健康检查
curl http://localhost:8080/health

# Dashboard 健康
curl http://localhost:8081/api/v1/health
```

### 指标端点

```bash
# 实时快照
curl http://localhost:8081/api/v1/snapshot

# 最近请求
curl http://localhost:8081/api/v1/requests/recent?limit=10
```

### 日志查看

```bash
# 标准日志
tail -f logs/gateway.log

# 内容日志（JSONL）
tail -f logs/content.log | jq .

# 错误日志
tail -f logs/gateway.error.log
```

---

## 故障排查

### 常见问题

#### 1. 服务无法启动

```bash
# 检查端口占用
netstat -tlnp | grep 8080

# 检查配置文件
./gateway --config config.yaml --dry-run

# 查看详细日志
./gateway --config config.yaml 2>&1 | tee debug.log
```

#### 2. 模型连接失败

```bash
# 测试模型连通性
curl http://localhost:8001/v1/models

# 检查 API Key
curl -H "Authorization: Bearer ${SMALL_API_KEY}" \
  http://localhost:8001/v1/models
```

#### 3. Dashboard 无法访问

```bash
# 检查端口
netstat -tlnp | grep 8081

# 检查配置
grep dashboard_addr config.yaml

# 检查 observability 是否启用
grep -A5 observability config.yaml
```

### 性能调优

```yaml
# 优化超时配置
models:
  big:
    timeout_ms: 180000  # 大模型可能需要更长时间

# 降低日志级别
logging:
  level: "warn"  # 生产环境减少日志量

# 调整保留时间
observability:
  retention: "24h"  # 减少数据保留时间
```

---

## 升级与回滚

### 升级

```bash
# Docker
docker-compose pull
docker-compose up -d

# Systemd
sudo systemctl stop myrouter
sudo wget -O /opt/myrouter/bin/gateway \
  https://github.com/yourusername/myrouter/releases/latest/download/myrouter-linux-amd64
sudo systemctl start myrouter
```

### 回滚

```bash
# 备份当前版本
cp /opt/myrouter/bin/gateway /opt/myrouter/bin/gateway.bak

# 使用指定版本
wget -O /opt/myrouter/bin/gateway \
  https://github.com/yourusername/myrouter/releases/download/v0.2.0/myrouter-linux-amd64

sudo systemctl restart myrouter
```

---

**文档维护**: MyRouter Team  
**最后更新**: 2026-04-05