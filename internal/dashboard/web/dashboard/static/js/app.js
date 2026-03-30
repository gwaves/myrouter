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
        } catch (err) {
            console.error('Failed to load snapshot:', err);
        }
    },

    // 更新卡片数据
    updateCards(data) {
        document.getElementById('qps').textContent = data.qps?.toFixed(1) || '--';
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
                <td>${req.ttfb_ms}ms</td>
                <td>${req.input_tokens} → ${req.output_tokens}</td>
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
    }
};

// 页面加载完成后初始化
document.addEventListener('DOMContentLoaded', () => {
    App.init();
});
