# OpenClaw + myrouter 集成测试方案（协作版）

## 测试目标
验证 OpenClaw (192.168.88.100) → myrouter (192.168.88.100:8080) → bifrost (192.168.88.174) 完整链路

---

## 测试架构

```
飞书用户消息 (你发送)
    ↓
OpenClaw (192.168.88.100:18789)
    ↓ (配置 myrouter 为 provider)
myrouter (192.168.88.100:8080)
    ↓ (路由决策)
bifrost (192.168.88.174:8080)
    ↓
大模型 (kimi-k2.5 / kimi-code)
```

---

## 测试分工

| 步骤 | 执行方 | 操作 |
|------|--------|------|
1 | 🤖 QA | 备份 OpenClaw 配置
2 | 🤖 QA | 添加 myrouter provider
3 | 👤 你 | **确认配置，决定是否重启 OpenClaw**
4 | 🤖 QA | 重启 OpenClaw（等你确认）
5 | 👤 你 | **在飞书发送测试消息**
6 | 🤖 QA | 检查日志，验证结果
7 | 🤖 QA | 恢复配置（测试完成后）

---

## 测试用例（需你配合执行）

### TC-INT-001: 基础连通性测试

| 属性 | 内容 |
|------|------|
| **场景** | OpenClaw 通过 myrouter 成功调用 small 模型 |
| **前置条件** | 1. OpenClaw 已配置 myrouter provider<br>2. myrouter 服务运行正常<br>3. bifrost 后端可用 |
| **你的操作** | 在飞书群发送消息: **"myrouter 测试 1 - 你好"** |
| **预期结果** | 1. 收到 AI 回复<br>2. 回复来自 kimi-k2.5 (small 模型) |
| **验证方式** | 我检查 myrouter 日志确认 `Selected model: small` |
| **优先级** | P0 |

---

### TC-INT-002: 模型切换测试

| 属性 | 内容 |
|------|------|
| **场景** | 切换到 big 模型 (kimi-code) |
| **前置条件** | TC-INT-001 通过 |
| **你的操作** | 在飞书群发送消息: **"myrouter 测试 2 - 请用 big 模型回答"** |
| **配置调整** | 我将临时修改 agent 配置使用 myrouter/big |
| **预期结果** | 1. 收到 AI 回复<br>2. 回复质量体现 kimi-code 特征（代码能力更强） |
| **验证方式** | myrouter 日志显示 `Selected model: big` |
| **优先级** | P0 |

---

### TC-INT-003: 流式响应测试

| 属性 | 内容 |
|------|------|
| **场景** | 长文本流式输出 |
| **前置条件** | OpenClaw streaming=true |
| **你的操作** | 发送消息: **"myrouter 测试 3 - 请详细解释什么是 SSE 流式传输"** |
| **观察要点** | 消息是否分块出现？有无卡顿？最终是否完整？ |
| **预期结果** | 消息逐字/逐句出现，无中断，最终响应完整 |
| **优先级** | P1 |

---

### TC-INT-004: 复杂推理测试

| 属性 | 内容 |
|------|------|
| **场景** | 大模型处理复杂任务 |
| **前置条件** | TC-INT-002 通过 |
| **你的操作** | 发送消息: **"myrouter 测试 4 - 写一个快速排序的 Go 代码并解释"** |
| **预期结果** | 1. 返回正确、完整的代码<br>2. 解释清晰专业 |
| **验证点** | 响应质量符合 kimi-code 预期 |
| **优先级** | P1 |

---

### TC-INT-005: 路由信息验证

| 属性 | 内容 |
|------|------|
| **场景** | 验证路由决策是否正确记录 |
| **你的操作** | 发送消息: **"myrouter 测试 5 - 验证路由信息"** |
| **我的操作** | 检查 myrouter 日志中的 routing_info |
| **验证点** | 日志显示 `routing_info.selected_model` 字段 |
| **优先级** | P2 |

---

## 测试执行流程

### Phase 1: 准备阶段（我执行）

```bash
# 1. 备份配置
ssh gwaves@192.168.88.100
cp ~/.openclaw/openclaw.json ~/.openclaw/openclaw.json.bak.$(date +%s)

# 2. 添加 myrouter provider 到 openclaw.json
# 3. 等待你确认...
```

### Phase 2: 重启确认（需要你确认）

> **涛哥，配置已更新。是否重启 OpenClaw？**
> 
> 重启命令：`systemctl --user restart openclaw`
> 
> **请回复：** "重启" 或 "再等等"

### Phase 3: 测试执行（你配合）

你按顺序在飞书发送 5 条测试消息：

1. `myrouter 测试 1 - 你好`
2. `myrouter 测试 2 - 请用 big 模型回答`
3. `myrouter 测试 3 - 请详细解释什么是 SSE 流式传输`
4. `myrouter 测试 4 - 写一个快速排序的 Go 代码并解释`
5. `myrouter 测试 5 - 验证路由信息`

### Phase 4: 验证阶段（我执行）

我实时检查日志并反馈结果：
```bash
# 检查 myrouter 日志
ssh gwaves@192.168.88.100 "tail -f /tmp/myrouter.log"
```

### Phase 5: 恢复（测试完成后）

```bash
# 恢复 OpenClaw 配置
cp ~/.openclaw/openclaw.json.bak.xxx ~/.openclaw/openclaw.json
# 重启（等你确认）
```

---

## 测试状态跟踪

| 用例 | 你的操作 | 我的验证 | 状态 | 备注 |
|------|---------|---------|------|------|
| TC-INT-001 | 发送 "测试 1" | 检查 small 路由 | ⬜ | |
| TC-INT-002 | 发送 "测试 2" | 检查 big 路由 | ⬜ | |
| TC-INT-003 | 发送 "测试 3" | 观察流式输出 | ⬜ | |
| TC-INT-004 | 发送 "测试 4" | 验证代码质量 | ⬜ | |
| TC-INT-005 | 发送 "测试 5" | 检查路由信息 | ⬜ | |

---

## 配置变更详情（供你审核）

### 变更 1: 添加 myrouter provider
```json
{
  "myrouter": {
    "baseUrl": "http://127.0.0.1:8080/v1",
    "apiKey": "sk-test-key",
    "api": "openai-completions",
    "models": [
      { "id": "small", "name": "myrouter-small (kimi-k2.5)", ... },
      { "id": "big", "name": "myrouter-big (kimi-code)", ... }
    ]
  }
}
```

### 变更 2: 创建测试 agent（可选）
```json
{
  "id": "myrouter-test",
  "model": "myrouter/small",
  "systemPrompt": "测试助手"
}
```

### 变更 3: 绑定到当前群（可选）
- 绑定群: `oc_137b1775e7596a6ffae5af2c6cdb7c39`

---

## 风险评估

| 风险 | 影响 | 缓解措施 |
|------|------|----------|
| 配置错误 | 高 | 完整备份，可秒级回滚 |
| 影响现有服务 | 中 | 使用测试前缀消息，不修改现有 agent |
| 测试消息干扰 | 低 | 5 条消息，测试完即恢复 |

---

**涛哥，这个方案你觉得如何？**

1. **是否开始？** → 我先备份配置并添加 myrouter provider
2. **是否在当前群测试？** → 还是你指定其他测试群？
3. **是否创建独立测试 agent？** → 还是直接修改现有 agent 的 model？

等你确认！🐞
