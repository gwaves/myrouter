// 图表配置
const Charts = {
    qpsChart: null,
    routingPie: null,
    latencyChart: null,
    modelCompareChart: null,
    modelConfig: {
        fast: { name: 'fast', display: 'Fast Model' },
        small: { name: 'small', display: 'Small Model' },
        big: { name: 'big', display: 'Big Model' }
    },

    async init() {
        // 先加载模型配置
        await this.loadModelConfig();
        
        // TPM趋势图 (Token Per Minute 柱状图)
        this.qpsChart = echarts.init(document.getElementById('qps-chart'));
        this.qpsChart.setOption({
            backgroundColor: 'transparent',
            grid: { left: 80, right: 20, top: 20, bottom: 30 },
            xAxis: {
                type: 'category',
                data: [],
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#5a6b7d', fontSize: 11 }
            },
            yAxis: {
                type: 'value',
                name: 'Tokens',
                nameLocation: 'end',
                nameGap: 10,
                nameTextStyle: { color: '#5a6b7d', fontSize: 11, padding: [0, 0, 10, 0] },
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { 
                    color: '#5a6b7d', 
                    fontSize: 10,
                    formatter: function(value) {
                        if (value >= 1000000) return (value / 1000000).toFixed(1) + 'M';
                        if (value >= 1000) return Math.round(value / 1000) + 'K';
                        return value;
                    }
                },
                splitLine: { lineStyle: { color: '#1e2937' } }
            },
            series: [{
                data: [],
                type: 'bar',
                barWidth: '60%',
                itemStyle: {
                    color: {
                        type: 'linear',
                        x: 0, y: 0, x2: 0, y2: 1,
                        colorStops: [
                            { offset: 0, color: '#00d4aa' },
                            { offset: 1, color: '#008f6a' }
                        ]
                    },
                    borderRadius: [4, 4, 0, 0]
                }
            }],
            tooltip: {
                trigger: 'axis',
                backgroundColor: '#1a2332',
                borderColor: '#2a3441',
                textStyle: { color: '#e6e6e6' },
                formatter: function(params) {
                    const data = params[0];
                    const point = data.data.point || {};
                    const time = data.name;
                    const tpm = data.value;
                    const input = point.input_tokens || 0;
                    const output = point.output_tokens || 0;
                    const qpm = point.qps || 0;
                    return `<div style="font-weight:bold;margin-bottom:5px">${time}</div>
                            <div>TPM: <span style="color:#00d4aa;font-weight:bold">${tpm.toLocaleString()}</span></div>
                            <div style="font-size:11px;color:#9ca3af;margin-top:3px">
                              Input: ${input.toLocaleString()}<br/>
                              Output: ${output.toLocaleString()}<br/>
                              QPM: ${qpm}
                            </div>`;
                }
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
                data: [
                    this.modelConfig.fast.display, 
                    this.modelConfig.small.display, 
                    this.modelConfig.big.display
                ],
                axisLine: { lineStyle: { color: '#2a3441' } },
                axisLabel: { color: '#9ca3af', fontSize: 11 }
            },
            series: [{
                data: [
                    { value: 0, itemStyle: { color: '#f59e0b' } },
                    { value: 0, itemStyle: { color: '#00d4aa' } },
                    { value: 0, itemStyle: { color: '#3b82f6' } }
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

    // 更新TPM趋势 (柱状图)
    updateQPSTrend(points) {
        const times = points.map(p => {
            const date = new Date(p.timestamp);
            return `${date.getHours()}:${date.getMinutes().toString().padStart(2, '0')}`;
        });
        const values = points.map(p => ({
            value: p.tpm || 0,
            point: p  // 保留完整数据用于 tooltip
        }));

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
    },

    // 更新模型延迟对比（使用真实数据）
    updateModelCompare(models) {
        if (!models || models.length === 0) return;

        // 按平均延迟排序
        models.sort((a, b) => a.avg_latency_ms - b.avg_latency_ms);

        const names = models.map(m => m.model_name);
        const latencies = models.map(m => ({
            value: Math.round(m.avg_latency_ms),
            itemStyle: { color: this.getModelColor(m.model_name) }
        }));

        this.modelCompareChart.setOption({
            yAxis: { data: names },
            series: [{ data: latencies }]
        });
    },

    // 加载模型配置
    async loadModelConfig() {
        try {
            const response = await fetch('/api/v1/config/models');
            if (response.ok) {
                const config = await response.json();
                this.modelConfig = config;
            }
        } catch (e) {
            console.log('Using default model config');
        }
    },

    // 获取模型颜色
    getModelColor(modelName) {
        const name = (modelName || '').toLowerCase();
        if (name.includes('fast')) return '#f59e0b';
        if (name.includes('small')) return '#00d4aa';
        if (name.includes('big')) return '#3b82f6';
        return '#9ca3af';
    }
};
