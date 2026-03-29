# 单元测试用例: config 模块

## 测试目标
验证配置解析、验证、默认值设置等功能

## 测试文件
`internal/config/config_test.go`

---

## 用例列表

### TC-CFG-001: 正常配置加载
| 属性 | 内容 |
|------|------|
| 场景 | 从有效 YAML 文件加载配置 |
| 前置条件 | config.yaml 文件存在且格式正确 |
| 操作步骤 | 1. 调用 config.Load("config.yaml") |
| 预期结果 | 返回 *Config 对象，无错误，配置值正确解析 |
| 优先级 | P0 |

### TC-CFG-002: 环境变量替换
| 属性 | 内容 |
|------|------|
| 场景 | 配置中包含 ${VAR} 和 ${VAR:default} 格式 |
| 前置条件 | 设置环境变量 TEST_API_KEY=secret123 |
| 操作步骤 | 1. 创建临时配置文件含 `${TEST_API_KEY}` 和 `${MISSING:default_val}`<br>2. 调用 config.Load() |
| 预期结果 | 正确替换为环境变量值，缺失变量使用默认值 |
| 优先级 | P0 |

### TC-CFG-003: 配置文件不存在
| 属性 | 内容 |
|------|------|
| 场景 | 加载不存在的配置文件 |
| 前置条件 | 文件路径不存在 |
| 操作步骤 | 1. 调用 config.Load("/nonexistent/config.yaml") |
| 预期结果 | 返回错误，包含 "failed to read config file" |
| 优先级 | P1 |

### TC-CFG-004: YAML 格式错误
| 属性 | 内容 |
|------|------|
| 场景 | 配置文件 YAML 格式非法 |
| 前置条件 | 配置文件内容格式错误 |
| 操作步骤 | 1. 调用 config.Load() 加载非法 YAML |
| 预期结果 | 返回错误，包含 "failed to parse config" |
| 优先级 | P1 |

### TC-CFG-005: 验证 - 无模型配置
| 属性 | 内容 |
|------|------|
| 场景 | small 和 big 模型都未配置 |
| 前置条件 | 配置文件中 models.small.api_base 和 models.big.api_base 为空 |
| 操作步骤 | 1. 调用 cfg.Validate() |
| 预期结果 | 返回错误 "at least one of small or big model must be configured" |
| 优先级 | P1 |

### TC-CFG-006: 验证 - 非法 default_model
| 属性 | 内容 |
|------|------|
| 场景 | default_model 不是 small/big |
| 前置条件 | router.default_model = "invalid" |
| 操作步骤 | 1. 调用 cfg.Validate() |
| 预期结果 | 返回错误 "default_model must be 'small' or 'big'" |
| 优先级 | P2 |

### TC-CFG-007: 验证 - 复杂度阈值越界
| 属性 | 内容 |
|------|------|
| 场景 | complexity_threshold 不在 1-10 范围 |
| 前置条件 | router.complexity_threshold = 15 |
| 操作步骤 | 1. 调用 cfg.Validate() |
| 预期结果 | 返回错误 "complexity_threshold must be between 1 and 10" |
| 优先级 | P2 |

### TC-CFG-008: 默认值设置
| 属性 | 内容 |
|------|------|
| 场景 | 部分配置缺失时使用默认值 |
| 前置条件 | 配置文件中省略 complexity_threshold、default_model、timeout_ms 等 |
| 操作步骤 | 1. 调用 cfg.SetDefaults() |
| 预期结果 | complexity_threshold=5, default_model="big", timeout_ms=30000(small)/120000(big)/5000(fast) |
| 优先级 | P0 |

### TC-CFG-009: GetModelConfig 方法
| 属性 | 内容 |
|------|------|
| 场景 | 获取不同模型的配置 |
| 前置条件 | 已加载有效配置 |
| 操作步骤 | 1. 调用 cfg.GetModelConfig("fast/small/big/invalid") |
| 预期结果 | fast/small/big 返回对应配置，invalid 返回 nil |
| 优先级 | P1 |

### TC-CFG-010: String() 脱敏验证
| 属性 | 内容 |
|------|------|
| 场景 | 配置字符串输出不包含 API Key |
| 前置条件 | 配置包含 api_key 字段 |
| 操作步骤 | 1. 调用 cfg.String() |
| 预期结果 | 输出不包含 api_key 明文 |
| 优先级 | P1 |

### TC-CFG-011: ParseBool 工具函数
| 属性 | 内容 |
|------|------|
| 场景 | 解析各种布尔值字符串 |
| 前置条件 | 无 |
| 操作步骤 | 1. 测试 "true", "1", "yes", "on", "false", "0", "" 等输入 |
| 预期结果 | true输入返回true，其他返回false |
| 优先级 | P2 |

### TC-CFG-012: ParseInt 工具函数
| 属性 | 内容 |
|------|------|
| 场景 | 解析整数字符串，支持默认值 |
| 前置条件 | 无 |
| 操作步骤 | 1. 测试 "123", "", "abc" 等输入 |
| 预期结果 | 有效数字返回对应值，无效返回默认值 |
| 优先级 | P2 |

---

## 覆盖率目标
- 语句覆盖率: >85%
- 分支覆盖率: >80%
