# PRD: OpenClaw 智能模型路由网关

## 1. 背景与目标
### 1.1 背景
OpenClaw 当前调用大模型时面临两难选择：
- 使用大参数模型（如 1T+）：能力强但响应慢、成本高
- 使用小参数模型（如 70B）：响应快但复杂任务处理能力差
### 1.2 目标
构建一个**智能模型路由网关**，作为 OpenClaw 的模型提供方：
- 通过 Fast 模型预判任务复杂度
- 简单任务路由至 Small 模型，快速响应
- 复杂任务路由至 Big 模型，保证质量
- 实现上下文在模型间的无缝同步
### 1.3 价值

| 指标 | 预期收益 |
|------|----------|
| 平均响应时间 | 降低 40-60% |
| 模型调用成本 | 降低 30-50% |
| 复杂任务成功率 | 保持 >95% |

---

## 2. 用户故事
### 2.1 作为 OpenClaw 用户
- 我希望日常简单查询响应更快
- 我不希望感受到模型切换的存在
- 我希望复杂问题依然能得到高质量回答
### 2.2 作为 OpenClaw 开发者
- 我希望通过配置灵活调整三档模型
- 我希望网关提供路由决策的可观测性
- 我希望支持自定义路由规则
---

## 3. 功能需求
### 3.1 核心功能
#### FR-001 智能路由决策
- **描述**: Fast 模型分析用户请求，输出复杂度评分（1-10）和路由建议
- **验收标准**:
  - 决策延迟 < 100ms
  - 提供路由决策理由（可配置是否返回）
  - 支持自定义复杂度阈值
#### FR-002 动态模型选择（SSE 流式支持）
- **描述**: 根据复杂度评分自动选择 Small 或 Big 模型执行，支持 SSE 流式返回。对外暴露单一模型名称 `my-model`，隐藏内部路由细节。
- **验收标准**:
  - 评分 ≤ 阈值 → 路由至 Small 模型
  - 评分 > 阈值 → 路由至 Big 模型
  - 阈值可配置（默认 5）
  - **MVP 必须支持 SSE 流式响应**
  - **对外统一暴露模型名称 `my-model`**
  - **内部模型细节不暴露给客户端**
#### FR-003 上下文透传
- **描述**: OpenClaw 模式下，网关仅做透传，不额外管理上下文
- **验收标准**:
  - 验证请求完整传递给目标模型
  - 不丢失 messages、tools 等字段
  - 响应格式符合 OpenClaw 预期（含 reasoning_content 字段）
#### FR-004 降级回退机制
- **描述**: Small 模型执行失败或输出质量不达标时，自动升级至 Big 模型
- **验收标准**:
  - 检测失败条件（空输出/错误码/超时）
  - 自动重试至多 1 次
  - 记录降级事件
#### FR-005 可配置化设计
- **描述**: 通过配置文件灵活指定三档模型
- **验收标准**:
  - YAML/JSON 配置文件支持
  - 支持任意 OpenAI-compatible API 端点
  - 支持模型专属参数（temperature, max_tokens 等）
#### FR-006 Bypass 开关（新增）
- **描述**: 支持绕过 Fast 模型判断，直接走默认模型
- **验收标准**:
  - 配置文件支持 `bypass_fast_model: true/false`
  - Header 支持 `X-Force-Model: fast/small/big/default`
  - Bypass 时默认路由至 Big 模型（保守策略）

#### FR-007 可观测性 Dashboard
- **描述**: 提供轻量级 Web Dashboard，实时展示模型路由的运行指标
- **验收标准**:
  - 提供实时 QPS、延迟、错误率指标
  - 展示 Big/Small 模型路由分布
  - 支持最近请求列表查询
  - 展示 P50/P90/P99 延迟分位值
  - 零外部依赖，嵌入式部署
  - 支持 1h/6h/24h 时间范围查看历史趋势
### 3.2 配置示例
```yaml
# config.yaml
router:
  # 复杂度阈值（1-10）
  complexity_threshold: 5
  
  # 是否返回路由决策理由
  return_routing_reason: false
  
  # 降级检测配置
  fallback:
    enabled: true
    retry_on_empty: true
    retry_on_error: true

models:
  # Fast 模型：用于复杂度预判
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

# 复杂度评分规则（OpenClaw 优化版）
complexity_rules:
  # 维度1: Tools 数量（权重最高，OpenClaw 特性）
  tool_count:
    weight: 0.4
    score:
      "<=10": 2       # 基础 agent
      "<=30": 5       # 一般 skill
      "<=50": 7       # 复杂 agent
      ">50": 9        # 超多 tools（如 coding-agent）
  
  # 维度2: 历史轮数（上下文复杂度）
  history_turns:
    weight: 0.3
    score:
      "<=5": 2
      "<=15": 5
      ">15": 7
  
  # 维度3: 最后一轮内容长度（当前任务复杂度）
  last_message_length:
    weight: 0.2
    score:
      "<500": 2       # 简单查询
      "<3000": 5      # 一般任务
      ">=3000": 7      # 长内容（含 memories/skills）

# 最终评分计算
# final_score = max(dim_scores) * 0.6 + avg(dim_scores) * 0.4
# 确保复杂场景不会被低估

# 可观测性 Dashboard 配置
observability:
  enabled: true                   # 启用可观测性
  dashboard_addr: ":8081"        # Dashboard 监听地址
  retention: "1h"                 # 原始数据保留时长
  max_requests: 1000              # 内存保留请求数
  snapshot_interval: "5s"         # 快照更新间隔
  default_timerange: "1h"         # 默认时间范围
```

---

## 4. 非功能需求
### 4.1 性能要求

| 指标 | 目标 |
|------|------|
| Fast 模型决策延迟 | P99 < 100ms |
| 网关总延迟 overhead | < 150ms |
| 并发处理能力 | > 100 QPS |

### 4.2 可靠性要求
- 网关自身可用性 > 99.9%
- Fast 模型失败时，默认路由至 Big 模型（保守策略）
- 支持健康检查 /health 端点
### 4.3 安全要求
- API Key 支持环境变量注入
- 支持请求速率限制
- 敏感日志脱敏
---

## 5. 技术架构
### 5.1 系统架构图
```plaintext
┌─────────────────────────────────────────────────────────┐
│                    OpenClaw Agent                       │
│                 (OpenAI-compatible)                     │
└─────────────────────┬───────────────────────────────────┘
                      │
                      ▼
┌─────────────────────────────────────────────────────────┐
│              Model Router Gateway                       │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐    │
│  │   Config    │  │   Router    │  │   Cache     │    │
│  │   Manager   │  │   Engine    │  │   Layer     │    │
│  └─────────────┘  └──────┬──────┘  └─────────────┘    │
│                          │                             │
│           ┌──────────────┼──────────────┐             │
│           ▼              ▼              ▼             │
│     ┌──────────┐   ┌──────────┐   ┌──────────┐       │
│     │  Fast    │   │  Small   │   │   Big    │       │
│     │  Model   │   │  Model   │   │  Model   │       │
│     └──────────┘   └──────────┘   └──────────┘       │
└─────────────────────────────────────────────────────────┘

```

### 5.2 核心流程
#### 正常路由流程
```plaintext
1. 接收 OpenClaw 请求（/v1/chat/completions）
2. 检查 Bypass 开关（Header 或配置）
   - Bypass 开启 → 直接路由至默认模型
   - Bypass 关闭 → 继续步骤 3
3. Fast 模型分析请求复杂度（1-10）
4. 根据阈值选择目标模型（Small/Big）
5. 透传完整请求至目标模型（SSE 流式）
6. 返回结果给 OpenClaw

```

#### 降级回退流程
```plaintext
1. Small 模型返回空/错误/超时
2. 触发降级机制
3. 将相同请求转发至 Big 模型
4. 返回 Big 模型结果（SSE 流式）
5. 记录降级事件到日志

```

### 5.3 API 接口
兼容 OpenAI Chat Completions API，额外支持以下 Header：

| Header | 说明 |
|--------|------|
| X-Force-Model | 强制指定内部模型（fast/small/big/default），不暴露给最终用户 |
| X-Return-Routing | 是否在响应中返回路由信息 |

**模型名称规范**：
- 客户端必须使用模型名称 `my-model` 发送请求
- 网关内部根据路由策略选择实际的 Fast/Small/Big 模型
- 响应中的 `model` 字段会被替换为 `my-model`，确保客户端只感知单一模型

**响应格式适配**：
- 对于返回 `reasoning_content` 的模型（如 DeepSeek），正确透传该字段
- 对于不返回 `reasoning_content` 的模型，该字段被省略（omitempty）
- 响应中的 `model` 字段统一为 `my-model`

---

## 6. 数据埋点
### 6.1 核心指标

| 指标名 | 类型 | 说明 |
|--------|------|------|
| router.decision.duration | Histogram | 路由决策耗时 |
| router.model.selected | Counter | 各模型被选中次数（标签：model=fast/small/big） |
| router.complexity.score | Histogram | 复杂度评分分布 |
| router.fallback.triggered | Counter | 降级触发次数 |
| request.duration | Histogram | 端到端请求耗时 |
| request.tokens.in/out | Counter | Token 消耗量 |

### 6.2 日志字段
```json
{
  "timestamp": "2024-03-27T14:00:00Z",
  "request_id": "req_xxx",
  "routing": {
    "complexity_score": 7,
    "selected_model": "big",
    "decision_duration_ms": 45,
    "fallback_triggered": false
  },
  "models": {
    "fast": { "name": "qwen2.5-7b", "latency_ms": 45 },
    "selected": { "name": "deepseek-v3", "latency_ms": 2300 }
  }
}

```

---

## 7. 验收标准
### 7.1 功能验收

| 用例 | 步骤 | 预期结果 |
|------|------|----------|
| 模型名称统一 | 发送请求，model 字段为 `my-model` | 返回成功，响应 model 字段为 `my-model` |
| 无效模型名 | 发送请求，model 字段为 `gpt-4` | 返回 400 错误 |
| 简单查询路由 | Tools < 10，发送"你好" | 路由至 Small 模型 |
| 复杂任务路由 | Tools > 50，多轮对话 | 路由至 Big 模型 |
| SSE 流式 | 任意请求 | 返回 SSE 流，首包可选包含路由决策 |
| Bypass 开关 | Header: X-Force-Model=big | 跳过 Fast 判断，直接路由至 Big |
| 降级触发 | Small 模型超时/返回空 | 自动重试 Big 模型，返回结果 |
| 配置热更新 | 修改 config.yaml | 配置自动生效，无需重启 |

### 7.2 性能验收
- 并发 100 QPS 场景下，P99 延迟 < 3s
- Fast 模型决策 P99 < 100ms
- 内存占用 < 500MB
---

## 8. 风险评估

| 风险 | 概率 | 影响 | 缓解措施 |
|------|------|------|----------|
| Fast 模型误判复杂度 | 中 | 高 | 支持自定义规则 + 人工调优阈值 |
| 上下文同步 bug | 低 | 高 | 完整集成测试 + 降级兜底 |
| 模型 API 不稳定 | 中 | 中 | 超时配置 + 自动重试 + 熔断 |
| 配置格式不兼容 | 低 | 中 | 配置校验 + 详细错误提示 |

---

## 9. 排期计划

| 阶段 | 任务 | 工期 | 交付物 |
|------|------|------|--------|
| Phase 1 | 基础框架 + Bypass 开关 + SSE 透传 | 5 天 | 可运行的网关原型 |
| Phase 2 | 智能路由 + 复杂度分析 | 5 天 | 完整智能路由功能 |
| Phase 3 | 降级机制 + 配置管理 | 3 天 | 生产就绪版本 |
| Phase 4 | 可观测性 Dashboard | 3 天 | 带监控面板的完整版本 |

**总工期：约 2 周**

### 里程碑
- **Day 5**: MVP 可用（Bypass 模式 + SSE 支持）
- **Day 10**: 智能路由可用（基于规则）
- **Day 14**: 生产就绪（含降级、监控）
---

## 10. 后续迭代方向
1. **自适应阈值**：根据历史数据自动优化复杂度阈值
2. **多级缓存**：缓存常见简单查询结果
3. **质量评分**：Small 模型输出后，Fast 模型评估质量，不达标触发降级
4. **模型 A/B 测试**：支持同档位模型对比实验
5. **用户反馈闭环**：收集用户对路由结果的反馈，优化决策模型

---

## 附录 A: Fast 模型 Prompt 设计（草案）

### 任务
分析 OpenClaw 请求的复杂度，输出 1-10 的评分和路由建议。

### 输入
```json
{
  "tool_count": 60,
  "history_turns": 25,
  "last_message_length": 5200,
  "user_query_preview": "你好"
}
```

### Prompt 模板
```
你是一个请求复杂度分析器。请根据以下维度评估请求的复杂度：

评分维度（1-10分）：
1. Tools 数量: {{tool_count}} 个
   - 0-10个: 简单 (+1-2分)
   - 11-30个: 中等 (+3-5分)
   - 31-50个: 复杂 (+6-7分)
   - 50+个: 非常复杂 (+8-9分)

2. 历史轮数: {{history_turns}} 轮
   - 0-5轮: 简单 (+1-2分)
   - 6-15轮: 中等 (+3-5分)
   - 15+轮: 复杂 (+6-7分)

3. 当前消息长度: {{last_message_length}} 字符
   - <500: 简单 (+1分)
   - 500-3000: 中等 (+2-4分)
   - 3000+: 复杂 (+5-7分)

综合评分 = max(各维度评分) * 0.6 + avg(各维度评分) * 0.4

输出格式（仅 JSON，不要有其他内容）：
{
  "complexity_score": 8,
  "reason": "Tools 数量 60 个属于复杂场景，建议路由至 Big 模型",
  "recommended_model": "big"
}
```

### 输出示例
```json
{
  "complexity_score": 8.2,
  "reason": "Tools 数量 60 个(权重40%)，历史25轮(权重30%)，内容较长5200字符(权重20%)。综合评估为复杂任务",
  "recommended_model": "big"
}
```
---

**PM-Lead 出品 📋**
