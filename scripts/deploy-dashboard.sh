#!/bin/bash
# MyRouter Dashboard 部署脚本
# 用法: ./deploy-dashboard.sh [dev|prod]

set -e

ENV=${1:-dev}
DEPLOY_HOST=${2:-192.168.88.100}
DEPLOY_USER=${3:-root}
PROJECT_DIR="~/code/myrouter"
BACKUP_DIR="~/myrouter-backup"

echo "🚀 MyRouter Dashboard 部署脚本"
echo "================================"
echo "环境: $ENV"
echo "目标: $DEPLOY_HOST"
echo ""

# 1. 编译
echo "📦 步骤 1/5: 编译..."
cd "$PROJECT_DIR"
go build -o gateway ./cmd/gateway
echo "✅ 编译完成"

# 2. 备份
echo "📋 步骤 2/5: 备份现有版本..."
ssh "$DEPLOY_USER@$DEPLOY_HOST" "mkdir -p $BACKUP_DIR && cp ~/myrouter-test/gateway $BACKUP_DIR/gateway.$(date +%Y%m%d_%H%M%S) 2>/dev/null || true"
echo "✅ 备份完成"

# 3. 传输
echo "📤 步骤 3/5: 传输文件..."
scp gateway "$DEPLOY_USER@$DEPLOY_HOST:~/myrouter-test/"
echo "✅ 传输完成"

# 4. 更新配置
echo "⚙️  步骤 4/5: 更新配置..."
ssh "$DEPLOY_USER@$DEPLOY_HOST" "
cd ~/myrouter-test

# 检查配置是否存在
if ! grep -q 'observability:' config.yaml 2>/dev/null; then
    echo '' >> config.yaml
    echo '# 可观测性 Dashboard 配置' >> config.yaml
    echo 'observability:' >> config.yaml
    echo '  enabled: true' >> config.yaml
    echo '  dashboard_addr: \":8081\"' >> config.yaml
    echo '  retention: \"1h\"' >> config.yaml
    echo '  max_requests: 1000' >> config.yaml
    echo '  snapshot_interval: \"5s\"' >> config.yaml
    echo '✅ 配置已追加'
else
    echo '✅ 配置已存在，跳过'
fi
"

# 5. 重启服务
echo "🔄 步骤 5/5: 重启服务..."
ssh "$DEPLOY_USER@$DEPLOY_HOST" "
cd ~/myrouter-test

# 停止现有服务
pkill -f gateway || true
sleep 2

# 启动服务
nohup ./gateway -config=config.yaml -port=8080 > gateway.log 2>&1 &
sleep 3

# 验证
if curl -s http://localhost:8080/health | grep -q 'healthy'; then
    echo '✅ 网关服务启动成功'
else
    echo '❌ 网关服务启动失败'
    exit 1
fi

if curl -s http://localhost:8081/api/v1/health | grep -q 'healthy'; then
    echo '✅ Dashboard 服务启动成功'
    echo '🌐 Dashboard: http://$DEPLOY_HOST:8081/'
else
    echo '❌ Dashboard 服务启动失败'
    exit 1
fi
"

echo ""
echo "🎉 部署完成！"
echo "================================"
echo "网关地址: http://$DEPLOY_HOST:8080/"
echo "Dashboard: http://$DEPLOY_HOST:8081/"
echo ""
echo "验证命令:"
echo "  curl http://$DEPLOY_HOST:8080/health"
echo "  curl http://$DEPLOY_HOST:8081/api/v1/snapshot"
