# 词易速度响应头接入交付

日期：2026-11-29。项目：`C:\project\sub2api`。协议依据为用户提供的 `speed-response-headers.zh-CN.md`。

代码接入已完成；本次没有部署服务、修改运行中账号配置或调用词易模型接口。供应商实际上线情况与最终账单仍需发布后核对。

## 配置入口

发布后，在 OpenAI API Key 账号的创建／编辑窗口中设置“词易速度响应头”：

| 选项 | 账号 extra 值 | 行为 |
| --- | --- | --- |
| 关闭（默认） | 不设置 `chiyi_speed_mode` | 保持原有计费，不采纳词易声明 |
| 仅记录上游声明 | `chiyi_speed_mode: observe` | 保存速度声明并用于标签，不修改原有计费 |
| 跟随上游速度倍率计费 | `chiyi_speed_mode: follow` | 有效 HTTP 响应按本次声明定价；不重复叠加本地速度倍率 |

该配置只对 OpenAI API Key 账号生效，适用于词易或实现同一协议的上游。没有全局自动启用，也没有按域名猜测后修改既有账号。

## 本次实现

- 集中解析 `X-Chiyi-Speed`、`X-Chiyi-Speed-Billing`、`X-Chiyi-Speed-Multiplier`，支持 HTTP 头名称大小写差异、小数倍率和未知的未来速度名称。
- 每个 HTTP 尝试保留状态码与原始响应头，只采纳 2xx 模型响应；协议转换之后仍保留这份元数据。
- 跟随模式从 Standard token 定价计算，再应用一次速度倍率。模型／渠道原有 Fast、Ultrafast 加价不会重复叠加；独立搜索附加费不乘速度倍率。
- 上游免费时，跟随模式应用 Standard 价格并记录本地免费结果；上游 paid、本地分组主动赠送时，仅减客户费用，保留上游声明和账号成本。
- 付费 Fast／Flex 缺少倍率时使用现有模型价卡；不会擅自补成固定 2 倍或 8 倍。
- 三头全缺失、声明不完整、冲突头、非法数字或收费状态互相矛盾时，仅对已启用跟随模式的 HTTP 请求按 Standard 处理，并记录异常状态。普通账号与真实 WebSocket 上游不走这个回退。
- 超大但有限的倍率若将费用推到数据库可表示范围外，会记录异常并回退 Standard，保留用量行。
- 真实 WebSocket 上游不使用握手头作为每轮依据；下游 WS→上游逐轮 HTTP 的桥接使用各轮独立响应头。
- 修正响应体档位观察器对 `ultrafast` 的识别，保留原有“响应体不能擅自抬高计费档位”的规则。

## 记录与展示

新增迁移：`backend/migrations/256_usage_upstream_speed_metadata.sql`。为 `usage_logs` 增加可空 JSONB 列 `upstream_speed_metadata`，不回填历史数据。

| 内容 | 记录方式 |
| --- | --- |
| 供应商声明 | source、basis、status、speed、billing、multiplier |
| 异常与冲突 | issue、body_tier_conflict |
| 本地采用结果 | applied、customer_multiplier |
| 响应体原始观察 | 继续使用 `upstream_service_tier`，不被响应头静默覆盖 |
| 本地最终免费结果 | 继续使用 `free_service_tier`，不直接复制供应商 free 字符串 |

原始供应商速度、收费方式、倍率和声明状态保留在用量记录中供管理员排查，不在价格详情中展开。普通用户仅获得速度声明和自己的采用结果，不暴露供应商原始收费倍率。

价格标签支持响应体 `default`、头部 `ultrafast/free/1` 的情况：本地确实按普通价计算后显示 `Ultrafast · 免费`。仅记录模式下，上游 free 不会被误标为本地已免费。

头部明确 standard 或未知速度时，不使用旧计费档位伪造 Fast 命中；声明异常并采用普通价回退时不显示加速标签。旧记录没有新字段时沿用已有显示。

档位标签悬停只显示档位和实际免费结果。词易内部流中重试后可能改变最终速度和扣费，不能据此承诺精确对账；最终仍以供应商用量记录为准。

## 验证证据

已通过：

- 前端 6 个测试文件、194 项测试：账号创建／编辑真实挂载表单提交、模式切换／清除、既有账号设置兼容、速度标签、用量表及中英文词条完整性。
- 前端类型检查、改动文件 ESLint 检查、生产构建。
- 后端目标回归覆盖 service、repository、DTO、admin handler 和 response header filtering 五个包：协议组合、类型／数字校验、计费／减免、账号成本与配额、字段映射及原有响应头规则。
- 模拟 HTTP 上游的服务链路验证：`/v1/responses`、`/v1/chat/completions`、`/v1/messages` 各自覆盖流式和非流式，共 6 个场景，从转发、协议转换到实际 `RecordUsage` 费用计算。响应体 default、响应头免费 Ultrafast 时正确记录并按普通价计算。
- token 速度倍率不扩大独立搜索附加费；供应商 paid、本地赠送时，供应商倍率与客户倍率分别保留。
- 真实临时 PostgreSQL／Redis 环境验证四种写入路径：普通插入、无返回值插入、批量 CTE、best-effort 批量插入；每条记录均通过仓储读取与 Ent 实体读取核对完整元数据。
- 新迁移重复执行及原有免费 Ultrafast 持久化回归。
- 后端 `go build -tags=embed ./...` 完整构建，包含本次生产构建的前端资源。
- `git diff --check`。

首轮扩展回归发现旧模型价卡路径不填 `BillingMode`，导致速度因子被忽略。已在 token 入口补齐这一标记，显式 per-request／image 等模式不改，并通过对应回归。

本地验收与前后端构建均已通过；尚未部署服务或修改运行中账号配置，也未与词易真实账单完成对账。
