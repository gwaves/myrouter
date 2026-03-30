// API 封装
const API = {
    baseURL: '',

    async get(path) {
        const response = await fetch(`${this.baseURL}${path}`);
        if (!response.ok) {
            throw new Error(`HTTP error! status: ${response.status}`);
        }
        return response.json();
    },

    // 实时快照
    getSnapshot() {
        return this.get('/api/v1/snapshot');
    },

    // 历史趋势
    getTrend(range = '1h') {
        return this.get(`/api/v1/metrics/trend?range=${range}`);
    },

    // 最近请求
    getRecentRequests(limit = 20) {
        return this.get(`/api/v1/requests/recent?limit=${limit}`);
    },

    // 模型统计
    getModelStats() {
        return this.get('/api/v1/analytics/models');
    },

    // 路由统计
    getRoutingStats() {
        return this.get('/api/v1/analytics/routing');
    },

    // 健康检查
    getHealth() {
        return this.get('/api/v1/health');
    }
};
