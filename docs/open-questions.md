# 开放问题与 MVP 默认决策

完整功能状态矩阵和推荐迭代顺序见 `docs/implementation-status.md`；本文档只维护尚未决策或需要后续确认的问题。

- IAM 暂采用调用方传入的 `permissions`，生产环境接入 JWT/内部 IAM，并由 middleware 生成可信权限集合。
- 当前 Run、Session、Tool Registry、Approval 使用进程内存，下一阶段替换为 PostgreSQL Repository 和 Redis 锁/取消信号。
- 审批 API 已创建和决策，但“批准后沿用原始 tool_call_id 恢复 Loop”尚未实现。
- Input/Output Schema 当前只做 JSON 合法性和大小限制，下一阶段引入正式 JSON Schema 校验器。
- SSE 当前返回已产生事件快照，不是长期订阅流；异步 Run/MQ 后补齐。
- 取消、幂等、租户隔离和审计需要在持久化层、IAM 和中间件中强化。
- Prompt Snapshot 默认不保存，仅保存版本和 Hash；敏感上下文不应进入普通日志。

- `demo/qa-business` 仅用于接入验证：FAQ 当前为进程内静态数据，生产业务应替换为业务数据库、搜索服务或向量检索服务。
- Demo 默认使用 Runtime 的 Mock Provider，固定文本不能验证模型问答质量；模型质量验证应配置 OpenAI 兼容 Provider。
