// 图表配置
const Charts = {
    qpsChart: null,
    routingPie: null,
    latencyChart: null,
    modelCompareChart: null,

    init() {
        // QPS趋势图
        this.qpsChart = echarts.init(document.getElementById('qps-chart'));
        this.qpsChart.setOption({
            backgroundColor: 'transparent',
            grid: { left: 40, right: 20, top: 20, bottom: 30 },
            xAxis: {
                type: 'category',
                data: [],
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 11 }
            },
            yAxis: {
                type: 'value',
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 11 },
                splitLine: { lineStyle: { color: '#1e2937' } }
            },
            series: [{
                data: [],
                type: 'line',
                smooth: true,
                symbol: 'none',
                lineStyle: { color: '#00d4aa', width: 2 },
                areaStyle: {
                    color: {
                        type: 'linear',
                        x: 0, y: 0, x2: 0, y2: 1,
                        colorStops: [
                            { offset: 0, color: 'rgba(0, 212, 170, 0.3)' },
                            { offset: 1, color: 'rgba(0, 212, 170, 0)' }
                        ]
                    }
                }
            }],
            tooltip: {
                trigger: 'axis',
                backgroundColor: '#1a2332',
                borderColor: '#2a3441',
                textStyle: { color: '#e6e6e6' }
            }
        });

        // 路由分布饼图
        this.routingPie = echarts.init(document.getElementById('routing-pie'));
        this.routingPie.setOption({
            backgroundColor: 'transparent',
            series: [{
                type: 'pie',
                radius: ['40%', '70%'],
                center: ['50%', '45%'],
                data: [
                    { value: 60, name: 'Small', itemStyle: { color: '#00d4aa' } },
                    { value: 35, name: 'Big', itemStyle: { color: '#3b82f6' } },
                    { value: 5, name: 'Fast', itemStyle: { color: '#f59e0b' } }
                ],
                label: { color: '#9ca3af', fontSize: 12 },
                labelLine: { lineStyle: { color: '#2a3441' } }
            }],
            legend: {
                bottom: 0,
                textStyle: { color: '#9ca3af', fontSize: 11 },
                itemWidth: 12,
                itemHeight: 12
            },
            tooltip: {
                backgroundColor: '#1a2332',
                borderColor: '#2a3441',
                textStyle: { color: '#e6e6e6' }
            }
        });

        // 延迟分布图
        this.latencyChart = echarts.init(document.getElementById('latency-chart'));
        this.latencyChart.setOption({
            backgroundColor: 'transparent',
            grid: { left: 50, right: 20, top: 20, bottom: 30 },
            xAxis: {
                type: 'category',
                data: ['P50', 'P90', 'P99'],
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 12 }
            },
            yAxis: {
                type: 'value',
                name: 'ms',
                nameTextStyle: { color: '#5a6b7d' },
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 11 },
                splitLine: { lineStyle: { color: '#1e2937' } }
            },
            series: [{
                data: [180, 450, 890],
                type: 'bar',
                barWidth: 40,
                itemStyle: {
                    color: {
                        type: 'linear',
                        x: 0, y: 0, x2: 0, y2: 1,
                        colorStops: [
                            { offset: 0, color: '#00a8e8' },
                            { offset: 1, color: '#00d4aa' }
                        ]
                    },
                    borderRadius: [4, 4, 0, 0]
                }
            }],
            tooltip: {
                backgroundColor: '#1a2332',
                borderColor: '#2a3441',
                textStyle: { color: '#e6e6e6' }
            }
        });

        // 模型延迟对比图
        this.modelCompareChart = echarts.init(document.getElementById('model-compare'));
        this.modelCompareChart.setOption({
            backgroundColor: 'transparent',
            grid: { left: 100, right: 30, top: 20, bottom: 30 },
            xAxis: {
                type: 'value',
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 11 },
                splitLine: { lineStyle: { color: '#1e2937' } }
            },
            yAxis: {
                type: 'category',
                data: ['Fast (qwen-7b)', 'Small (qwen-32b)', 'Big (deepseek-v3)'],
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#9ca3af', fontSize: 11 }
            },
            series: [{
                data: [
                    { value: 45, itemStyle: { color: '#f59e0b' } },
                    { value: 320, itemStyle: { color: '#00d4aa' } },
                    { value: 2500, itemStyle: { color: '#3b82f6' } }
                ],
                type: 'bar',
                barWidth: 25,
                label: {
                    show: true,
                    position: 'right',
                    formatter: '{c}ms',
                    color: '#9ca3af',
                    fontSize: 11
                },
                itemStyle: { borderRadius: [0, 4, 4, 0] }
            }],
            tooltip: {
                backgroundColor: '#1a2332',
                borderColor: '#2a3441',
                textStyle: { color: '#e6e6e6' }
            }
        });

        // 响应式处理
        window.addEventListener('resize', () => {
            this.qpsChart.resize();
            this.routingPie.resize();
            this.latencyChart.resize();
            this.modelCompareChart.resize();
        });
    },

    // 更新QPS趋势
    updateQPSTrend(points) {
        const times = points.map(p => {
            const date = new Date(p.timestamp);
            return `${date.getHours()}:${date.getMinutes().toString().padStart(2, '0')}`;
        });
        const values = points.map(p => p.qps);

        this.qpsChart.setOption({
            xAxis: { data: times },
            series: [{ data: values }]
        });
    },

    // 更新路由分布
    updateRoutingDistribution(bigRatio, smallRatio, fastRatio) {
        this.routingPie.setOption({
            series: [{
                data: [
                    { value: Math.round(smallRatio * 100), name: 'Small' },
                    { value: Math.round(bigRatio * 100), name: 'Big' },
                    { value: Math.round(fastRatio * 100), name: 'Fast' }
                ]
            }]
        });
    },

    // 更新延迟分布
    updateLatency(p50, p90, p99) {
        this.latencyChart.setOption({
            series: [{ data: [p50, p90, p99] }]
        });
    }
};
