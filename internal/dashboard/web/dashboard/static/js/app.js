// 主应用逻辑
const App = {
    refreshInterval: 5000, // 5秒

    init() {
        Charts.init();
        this.loadSnapshot();
        this.loadTrends();
        this.loadRecentRequests();
        this.startPolling();
    },

    // 加载实时快照
    async loadSnapshot() {
        try {
            const data = await API.getSnapshot();
            this.updateCards(data);
            Charts.updateRoutingDistribution(data.big_ratio, data.small_ratio, data.fast_ratio);
            Charts.updateLatency(data.p50_latency_ms, data.p90_latency_ms, data.p99_latency_ms);
            
            // 加载模型统计
            const modelData = await API.getModelStats();
            Charts.updateModelCompare(modelData.models);
        } catch (err) {
            console.error('Failed to load snapshot:', err);
        }
    },

    // 更新卡片数据
    updateCards(data) {
        document.getElementById('qpm').textContent = data.qpm?.toFixed(1) || '--';
        document.getElementById('avg-latency').textContent = Math.round(data.avg_latency_ms) || '--';
        document.getElementById('p99-latency').textContent = Math.round(data.p99_latency_ms) || '--';
        document.getElementById('error-rate').textContent = ((data.error_rate || 0) * 100).toFixed(1);
        document.getElementById('big-ratio').textContent = Math.round((data.big_ratio || 0) * 100);
        document.getElementById('total-req').textContent = this.formatNumber(data.total_requests);
    },

    // 加载趋势数据
    async loadTrends() {
        try {
            const data = await API.getTrend('1h');
            Charts.updateQPSTrend(data.points);
        } catch (err) {
            console.error('Failed to load trends:', err);
        }
    },

    // 加载最近请求
    async loadRecentRequests() {
        try {
            const requests = await API.getRecentRequests(20);
            this.updateRequestTable(requests);
        } catch (err) {
            console.error('Failed to load requests:', err);
        }
    },

    // 更新请求表格
    updateRequestTable(requests) {
        const tbody = document.getElementById('request-list');
        tbody.innerHTML = '';

        requests.forEach(req => {
            const row = document.createElement('tr');
            const time = new Date(req.timestamp).toLocaleTimeString('zh-CN', {
                hour: '2-digit',
                minute: '2-digit',
                second: '2-digit'
            });

            row.innerHTML = `
                <td>${time}</td>
                <td><span class="badge ${req.model_type}">${this.capitalize(req.model_type)}</span></td>
                <td>${req.complexity}/10</td>
                <td>${req.duration_ms}ms</td>
                <td>${this.calculateTPM(req.output_tokens, req.duration_ms, true)}</td>
                <td>${req.input_tokens} → ${req.output_tokens || this.estimateTokens(req.duration_ms)}</td>
                <td><span class="badge ${req.status_code === 200 ? 'success' : 'warning'}">${req.status_code}</span></td>
            `;
            tbody.appendChild(row);
        });
    },

    // 开始轮询
    startPolling() {
        setInterval(() => {
            this.loadSnapshot();
            this.loadRecentRequests();
        }, this.refreshInterval);

        // 趋势图每分钟更新
        setInterval(() => {
            this.loadTrends();
        }, 60000);
    },

    // 格式化数字
    formatNumber(num) {
        if (num >= 1000000) {
            return (num / 1000000).toFixed(1) + 'M';
        } else if (num >= 1000) {
            return (num / 1000).toFixed(1) + 'K';
        }
        return num?.toString() || '0';
    },

    // 首字母大写
    capitalize(str) {
        if (!str) return '';
        return str.charAt(0).toUpperCase() + str.slice(1);
    },

    // 计算 Token Per Minute (TPM)
    // 当 useEstimate 为 true 且 output_tokens 为 0 时，使用估算值
    calculateTPM(outputTokens, durationMs, useEstimate = false) {
        if (!durationMs || durationMs <= 0) return '--';
        
        let tokens = outputTokens;
        // 如果 outputTokens 为 0 且允许估算，使用估算值
        if ((!tokens || tokens === 0) && useEstimate) {
            tokens = Math.round((durationMs / 1000) * 50); // 估算：50 tokens/秒
        }
        
        if (!tokens || tokens <= 0) return '--';
        
        const tpm = Math.round((tokens / durationMs) * 60000);
        return tpm >= 1000 ? (tpm / 1000).toFixed(1) + 'K' : tpm.toString();
    },

    // 估算输出 token 数（当实际统计为0时）
    estimateTokens(durationMs) {
        if (!durationMs || durationMs <= 0) return '0';
        // 基于典型生成速度估算：约 50 tokens/秒
        const estimated = Math.round((durationMs / 1000) * 50);
        return estimated + '~';
    }
};

// 页面加载完成后初始化
document.addEventListener('DOMContentLoaded', () => {
    App.init();
});
