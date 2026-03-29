# OpenClaw + myrouter 集成测试方案

## 测试目标
验证 OpenClaw (192.168.88.100) → myrouter (192.168.88.100:8080) → bifrost (192.168.88.174) 完整链路

---

## 测试架构

```
飞书用户消息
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

## 测试准备

### 1. 配置 OpenClaw 添加 myrouter provider

编辑 `~/.openclaw/openclaw.json`，在 `models.providers` 中添加：

```json
{
  "models": {
    "providers": {
      // ... 现有 providers ...
      
      "myrouter": {
        "baseUrl": "http://127.0.0.1:8080/v1",
        "apiKey": "sk-test-key",
        "api": "openai-completions",
        "models": [
          {
            "id": "small",
            "name": "myrouter-small (kimi-k2.5)",
            "reasoning": true,
            "input": ["text"],
            "contextWindow": 256000,
            "maxTokens": 8192
          },
          {
            "id": "big", 
            "name": "myrouter-big (kimi-code)",
            "reasoning": true,
            "input": ["text"],
            "contextWindow": 256000,
            "maxTokens": 32768
          }
        ]
      }
    }
  }
}
```

### 2. 创建测试 Agent

在 `agents.list` 中添加：

```json
{
  "id": "myrouter-test",
  "name": "myrouter-test-agent",
  "workspace": "/home/gwaves/.openclaw/agents/myrouter-test",
  "model": "myrouter/small",
  "systemPrompt": "你是一个测试助手，用于验证 myrouter 网关功能。"
}
```

### 3. 绑定测试群组

在 `bindings` 中添加（使用独立测试群）：

```json
{
  "agentId": "myrouter-test",
  "match": {
    "channel": "feishu",
    "group": "oc_test_group_id"
  }
}
```

---

## 测试用例

### TC-INT-001: 基础连通性测试

| 属性 | 内容 |
|------|------|
| **场景** | OpenClaw 通过 myrouter 成功调用 small 模型 |
| **前置条件** | 1. OpenClaw 已配置 myrouter provider<br>2. myrouter 服务运行正常<br>3. bifrost 后端可用 |
| **操作步骤** | 1. 在测试群发送消息 "你好"<br>2. 观察响应 |
| **预期结果** | 1. OpenClaw 通过 myrouter 路由到 small 模型<br>2. 返回 kimi-k2.5 的响应<br>3. myrouter 日志显示路由决策 |
| **验证点** | - 响应正常<br>- myrouter 日志: `Selected model: small` |
| **优先级** | P0 |

### TC-INT-002: 模型切换测试

| 属性 | 内容 |
|------|------|
| **场景** | 通过 X-Force-Model 强制切换模型 |
| **前置条件** | myrouter 配置 bypass_fast_model=true |
| **操作步骤** | 1. 配置 agent 使用 myrouter/big<br>2. 发送消息测试 |
| **预期结果** | 路由到 big 模型 (kimi-code)，响应包含 coding 能力 |
| **验证点** | - myrouter 日志: `Selected model: big`<br>- 响应质量符合 kimi-code 特征 |
| **优先级** | P0 |

### TC-INT-003: 流式响应测试

| 属性 | 内容 |
|------|------|
| **场景** | OpenClaw 通过 myrouter 获取 SSE 流式响应 |
| **前置条件** | OpenClaw streaming=true |
| **操作步骤** | 1. 发送长文本生成请求<br>2. 观察流式输出 |
| **预期结果** | 消息分块返回，无卡顿，最终响应完整 |
| **验证点** | - 流式输出正常<br>- 无超时中断 |
| **优先级** | P1 |

### TC-INT-004: 超时与降级测试

| 属性 | 内容 |
|------|------|
| **场景** | 大模型超时时的错误处理 |
| **前置条件** | 配置短超时时间（如 5s） |
| **操作步骤** | 1. 发送复杂推理请求<br>2. 观察超时处理 |
| **预期结果** | 超时后返回友好错误信息，不崩溃 |
| **验证点** | - 返回 timeout 错误<br>- OpenClaw 不崩溃 |
| **优先级** | P1 |

### TC-INT-005: 并发请求测试

| 属性 | 内容 |
|------|------|
| **场景** | 多用户同时通过 myrouter 请求 |
| **前置条件** | 多个测试账号同时发送消息 |
| **操作步骤** | 1. 3个用户同时发送消息<br>2. 观察响应时间和正确性 |
| **预期结果** | 所有请求正常返回，无串号、无错误 |
| **验证点** | - 响应时间正常<br>- 数据不混淆 |
| **优先级** | P2 |

### TC-INT-006: 路由信息返回测试

| 属性 | 内容 |
|------|------|
| **场景** | 验证 myrouter 返回路由决策信息 |
| **前置条件** | myrouter 配置 return_routing_reason=true |
| **操作步骤** | 1. 发送请求<br>2. 检查响应 metadata |
| **预期结果** | OpenClaw 能获取并记录路由信息 |
| **验证点** | - routing_info 包含 selected_model<br>- OpenClaw 日志记录路由决策 |
| **优先级** | P2 |

---

## 测试执行步骤

### Step 1: 备份配置
```bash
ssh gwaves@192.168.88.100
cp ~/.openclaw/openclaw.json ~/.openclaw/openclaw.json.bak.$(date +%s)
```

### Step 2: 添加 myrouter provider
```bash
# 编辑 openclaw.json，添加 myrouter provider
# 重启 OpenClaw 服务
systemctl --user restart openclaw  # 或使用对应的重启命令
```

### Step 3: 验证配置加载
```bash
# 检查 OpenClaw 日志
tail -f ~/.openclaw/logs/openclaw.log | grep -i "myrouter"
```

### Step 4: 执行测试用例
- 在测试飞书群发送消息
- 观察响应和日志
- 记录结果

### Step 5: 恢复配置（测试完成后）
```bash
cp ~/.openclaw/openclaw.json.bak.xxx ~/.openclaw/openclaw.json
systemctl --user restart openclaw
```

---

## 验证检查表

| 检查项 | 状态 | 备注 |
|--------|------|------|
| OpenClaw 配置更新 | ⬜ | |
| myrouter 服务运行 | ⬜ | 已部署 192.168.88.100:8080 |
| bifrost 后端可用 | ⬜ | 192.168.88.174:8080 |
| 基础消息响应 | ⬜ | TC-INT-001 |
| 模型切换 | ⬜ | TC-INT-002 |
| 流式响应 | ⬜ | TC-INT-003 |
| 错误处理 | ⬜ | TC-INT-004 |
| 配置恢复 | ⬜ | |

---

## 风险评估

| 风险 | 影响 | 缓解措施 |
|------|------|----------|
| 配置错误导致 OpenClaw 无法启动 | 高 | 备份配置，准备回滚方案 |
| 影响现有飞书服务 | 中 | 使用独立测试群，避免修改 main/starflow-agent |
| 后端服务不可用 | 低 | 已有 bifrost 运行正常 |

---

**QA-Engineer 出品** 🐞  
**测试方案版本**: 1.0  
**创建时间**: 2026-03-29
