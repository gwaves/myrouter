# 单元测试用例: router 模块

## 测试目标
验证路由决策逻辑，包括 Header 强制路由、Config Bypass、默认路由等

## 测试文件
`internal/router/router_test.go`

---

## 用例列表

### TC-ROUT-001: Header 强制路由 - fast
| 属性 | 内容 |
|------|------|
| 场景 | X-Force-Model: fast 强制路由到 fast 模型 |
| 前置条件 | fast 模型已配置且 APIBase 不为空 |
| 操作步骤 | 1. 创建 Router 实例<br>2. 调用 MakeDecision 传入 ForceModel="fast" |
| 预期结果 | SelectedModel="fast", Bypassed=true, Reason 包含 "X-Force-Model=fast" |
| 优先级 | P0 |

### TC-ROUT-002: Header 强制路由 - small
| 属性 | 内容 |
|------|------|
| 场景 | X-Force-Model: small 强制路由到 small 模型 |
| 前置条件 | small 模型已配置 |
| 操作步骤 | 1. 调用 MakeDecision 传入 ForceModel="small" |
| 预期结果 | SelectedModel="small", Bypassed=true |
| 优先级 | P0 |

### TC-ROUT-003: Header 强制路由 - big
| 属性 | 内容 |
|------|------|
| 场景 | X-Force-Model: big 强制路由到 big 模型 |
| 前置条件 | big 模型已配置 |
| 操作步骤 | 1. 调用 MakeDecision 传入 ForceModel="big" |
| 预期结果 | SelectedModel="big", Bypassed=true |
| 优先级 | P0 |

### TC-ROUT-004: Header 强制路由 - 模型未配置
| 属性 | 内容 |
|------|------|
| 场景 | 强制路由到未配置的模型 |
| 前置条件 | ForceModel="fast" 但 fast 模型未配置 |
| 操作步骤 | 1. 调用 MakeDecision 传入 ForceModel="fast" |
| 预期结果 | 返回错误 "invalid X-Force-Model: fast (model not configured)" |
| 优先级 | P1 |

### TC-ROUT-005: Config Bypass 开启 - 默认 big
| 属性 | 内容 |
|------|------|
| 场景 | bypass_fast_model=true，default_model=big |
| 前置条件 | RouterConfig.BypassFastModel=true, DefaultModel="big" |
| 操作步骤 | 1. 调用 MakeDecision 传入 ForceModel="" 或 "default" |
| 预期结果 | SelectedModel="big", Bypassed=true, Reason 包含 "bypass_fast_model=true" |
| 优先级 | P0 |

### TC-ROUT-006: Config Bypass 开启 - 默认 small
| 属性 | 内容 |
|------|------|
| 场景 | bypass_fast_model=true，default_model=small |
| 前置条件 | RouterConfig.BypassFastModel=true, DefaultModel="small" |
| 操作步骤 | 1. 调用 MakeDecision |
| 预期结果 | SelectedModel="small", Bypassed=true |
| 优先级 | P0 |

### TC-ROUT-007: Config Bypass - 默认模型未配置时回退
| 属性 | 内容 |
|------|------|
| 场景 | default_model=big 但 big 未配置，small 已配置 |
| 前置条件 | BypassFastModel=true, DefaultModel="big", big.APIBase="", small.APIBase="http://..." |
| 操作步骤 | 1. 调用 MakeDecision |
| 预期结果 | SelectedModel="small"（自动回退到已配置的模型） |
| 优先级 | P1 |

### TC-ROUT-008: Config Bypass - 无任何模型配置
| 属性 | 内容 |
|------|------|
| 场景 | bypass 开启但所有模型都未配置 |
| 前置条件 | BypassFastModel=true，所有模型 APIBase 为空 |
| 操作步骤 | 1. 调用 MakeDecision |
| 预期结果 | 返回错误 "no available model configured" |
| 优先级 | P1 |

### TC-ROUT-009: Phase 1 默认路由 - small
| 属性 | 内容 |
|------|------|
| 场景 | 无 Header 强制，无 Config Bypass |
| 前置条件 | BypassFastModel=false，small 已配置 |
| 操作步骤 | 1. 调用 MakeDecision 传入 ForceModel="default" |
| 预期结果 | SelectedModel="small", Bypassed=false, Reason="Phase 1 default routing to small model" |
| 优先级 | P0 |

### TC-ROUT-010: Phase 1 默认路由 - small 未配置时回退 big
| 属性 | 内容 |
|------|------|
| 场景 | small 未配置，big 已配置 |
| 前置条件 | small.APIBase="", big.APIBase="http://..." |
| 操作步骤 | 1. 调用 MakeDecision |
| 预期结果 | SelectedModel="big", Bypassed=false, Reason="Small model not configured, fallback to Big" |
| 优先级 | P1 |

### TC-ROUT-011: Phase 1 默认路由 - 无任何模型配置
| 属性 | 内容 |
|------|------|
| 场景 | 所有模型都未配置 |
| 前置条件 | small.APIBase="", big.APIBase="" |
| 操作步骤 | 1. 调用 MakeDecision |
| 预期结果 | 返回错误 "no model configured" |
| 优先级 | P1 |

### TC-ROUT-012: ParseForceModel 工具函数
| 属性 | 内容 |
|------|------|
| 场景 | 解析各种 ForceModel 字符串 |
| 前置条件 | 无 |
| 操作步骤 | 1. 测试 "fast", "SMALL", "  big  ", "default", "invalid", "" |
| 预期结果 | "fast"/"small"/"big"/"default" 返回对应值，其他返回 "" |
| 优先级 | P2 |

### TC-ROUT-013: ShouldReturnRouting 工具函数
| 属性 | 内容 |
|------|------|
| 场景 | 解析 X-Return-Routing 头值 |
| 前置条件 | 无 |
| 操作步骤 | 1. 测试 "true", "1", "yes", "false", "0" |
| 预期结果 | "true"/"1"/"yes" 返回 true，其他返回 false |
| 优先级 | P2 |

### TC-ROUT-014: 决策结果字段完整性
| 属性 | 内容 |
|------|------|
| 场景 | 验证 Decision 结构所有字段都被正确填充 |
| 前置条件 | 任意有效路由场景 |
| 操作步骤 | 1. 调用 MakeDecision 获取结果<br>2. 验证所有字段非零值 |
| 预期结果 | SelectedModel, TargetConfig, ComplexityScore, Reason, Bypassed 都有值 |
| 优先级 | P1 |

---

## 覆盖率目标
- 语句覆盖率: >90%
- 分支覆盖率: >85%
