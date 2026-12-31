# 产品需求文档 (PRD)

| 字段 | 内容 |
|-----|------|
| 产品名称 | 灵工 Lingo（连接 Agent AI 智能开发团队与用户的知识问答 Agent） |
| 文档版本 | v1.41 |
| 创建日期 | 2026-11-13 |
| 最后更新 | 2027-01-01 |
| 文档负责人 | haiqing |
| 状态 | 草稿 |

---

## 修订历史

| 版本 | 日期 | 修改人 | 修改内容 |
|-----|------|-------|---------|
| v1.0 | 2026-11-13 | haiqing | 初始版本（模板） |
| v1.1 | 2026-11-13 | haiqing | 按现有架构设计回填概述、用户、功能、数据、技术方案等章节 |
| v1.2 | 2026-11-13 | haiqing | 调整产品定位为 Agent 研发与用户的问答平台，重写背景与用户画像；并入数据库迁移约定 |
| v1.3 | 2026-11-13 | haiqing | 研发方明确为 Agent AI 智能开发团队；灵工定位为知识问答 Agent；新增 MCP、开放接口、固定角色多用户 |
| v1.4 | 2026-11-13 | haiqing | 新增项目与对接仓库：前后端多仓库归属一个项目，按项目授权与提问，Issue 落到项目内合适仓库；新增对接版本记录：同步 Gitea Release、工单关联修复版本 |
| v1.5 | 2026-11-13 | haiqing | 新增浏览器 JS 接入：嵌入问答组件、JS API、公开 Key 与域名白名单、身份令牌 |
| v1.6 | 2026-11-13 | haiqing | 新增基于人员权限的业务数据请求：数据接口登记、代用户调用、双重权限校验、审计 |
| v1.7 | 2026-11-13 | haiqing | 新增系统在线升级（可插拔执行器）；明确可扩展部署约定 |
| v1.8 | 2026-11-17 | haiqing | 改为 Go 库形态，去掉租户、前端与在线升级 |
| v1.10 | 2026-11-18 | haiqing | 新增反馈提交接口（供接入方弹窗组件：类型、文字、截图与附件上传）、后台确认转出（按项目与类型的自动 / 手动开关，运行时可覆盖；待确认默认 24 小时提醒）；事件补充 `triage.resolved` 与事件 ID 等字段，新增查询方法与变更流、提交人身份与数据隔离；弹窗界面仍由接入方实现 |
| v1.33 | 2026-11-25 | haiqing | REQ-008 业务数据 Tool（只读）：3.2.0.5 注册校验、三种入口、超时并发熔断、审计先行与可见范围；数据模型新增 lingo_data_requests（0007） |
| v1.34 | 2026-11-26 | haiqing | REQ-009 知识问答图片提问（待评审）：提问可附带最多 4 张 PNG / JPEG / WebP（沿用 Attachment、不带 URL、允许只发图），经 FetchAttachment（Purpose=question）以提问人身份读取并校验后按 OpenAI 兼容多模态格式发给回答模型；模型连接声明图片能力，不支持时明确报错；迁移 0008 为问答消息加 attachments 列 |
| v1.38 | 2026-11-27 | haiqing | 模型内容策略（REQ-012，待办 #793）：新增显式启用的 `Config.ModelContent = ModelContentMarked`，模型准入与用户可见（ReplyMode）分开：external 问答与自动抽取只用 ReplyMarked 范围内的评论（按同步时原始标记判定，未判定的不准入），问答检索、知识向量、历史与回答候选只用来源可信的内容；新增 `ReextractTicketKnowledge`（REST `POST /tickets/{id}/knowledge/reextract`，reviewer / admin，手动按新规则重新抽取来源未知的旧知识为新候选）与 `KnowledgeEntry.ModelInput`；迁移 0009 只加可空来源列并拆分抽取候选唯一索引，不回填；默认不启用，既有行为不变；回退到 v0.11.0 须先保证不扩大模型输入（见 v0.12.0 版本说明）；合并后随 v0.12.0 发布 |
| v1.41 | 2027-01-01 | haiqing | 反馈管理列表按页码跳页（REQ-010 增补，待办 #1826）：`TicketListFilter.Offset`（REST `offset`）配合 `Limit`，默认与 `triage_since` 两种排序都可用、次序固定；显式给出（含 0）不能与 `before` / `cursor` 同用，负数返回 400，越界为空页、总数不变；可见范围、总数口径与游标用法不变，无迁移 |
| v1.40 | 2026-12-25 | haiqing | 工单完结流程（REQ-014，待办 #1314）：工单上线后由提交人确认（`ConfirmTicket` / `ReturnTicket`，默认 7 天自动确认、到期前提醒一次，`Config.AutoConfirmDays`），确认状态独立于工单主状态，不新增主状态；后台补记修复 / 标记已上线（`RecordTicketFix`）；新增事件 `ticket.confirm_required`、`ticket.confirmed`；`DeploySignal.Manual`；迁移 0011；历史工单不发起确认；合并后随 v0.14.0 发布 |
| v1.39 | 2026-12-11 | haiqing | 统一三类 Gitea 工单模板（REQ-013，待办 #1040）：弹窗表单（`TicketTypes`）、模型整理与 Issue 正文共用灵工内置的一处模板（需求：业务场景 / 期望结果 / 验收标准；问题：业务场景 / 实际表现 / 正常结果；咨询：业务场景 / 具体疑问 / 已知情况选填），不再读取仓库 Issue 模板（`Repo.Templates` 废弃）；Issue 首段公开原始提出人姓名、业务账号（新增 `User.Account`）、岗位（新增 `User.Position`，缺失写“未登记”），取自 `Authenticate`，不写手机号邮箱、不以机器人或确认人代替，姓名与业务账号缺一不可转出；必填段落缺失写“待确认”、空洞视角不显示，技术上下文、确认人与原话折叠；3.2.0.6 脱敏规则相应修改；迁移 0010（提出人快照列）；含联系方式的账号不落库、同事不可见账号、旧单由原提交人补录；三份 Gitea Issue 表单 YAML 由同一定义导出；合并后随 v0.13.0 发布 |
| v1.37 | 2026-11-27 | haiqing | 反馈管理列表增补（REQ-010，待办 #789）：`ListTickets` / `GET /tickets` 新增 `Sort=triage_since`（只含当前待确认，按实际进入待确认的时间 `triage_since` 从早到晚、同一时间按 ID，`(triage_since, id)` 不透明游标 `next_cursor`）与 `SubmitterName` / `submitter`（提交人姓名快照子串匹配）；默认排序与可见范围不变，无迁移 |
| v1.36 | 2026-11-27 | haiqing | 历史评论重新同步（REQ-011）：新增 `ResyncTicketComments`（REST `POST /tickets/{id}/comments/resync`，reviewer / admin，限 `User.Projects`），按当前 ReplyMode 重读工单主 Issue 的全部评论，与 Webhook / 对账同一套处理（机器人过滤、去重、编辑、已删除不恢复），默认不通知、幂等；用于切换 ReplyAll 后回补此前存为内部的评论；无迁移 |
| v1.35 | 2026-11-27 | haiqing | 反馈管理列表（REQ-010）：新增 `ListTickets`（REST `GET /tickets`），按项目、仓库、类型、状态、关键词、时间筛选，游标分页并返回总数；可见范围复用知识问答检索（3.2.0.6），external 默认只含本人（`IncludeShared` 另含 `TicketAudience` 同事工单），agent 只含已转出，reviewer / admin 为 `User.Projects` 内全部；不新增权限规则，无迁移 |
| v1.32 | 2026-11-25 | haiqing | 知识库二期（REQ-007）：迁移 0006 放宽条目状态（新增待审核 / 已驳回）与来源（工单抽取、回答反馈、工单评论），新增回答反馈、抽取记录、未答上记录三张表；Bug / 需求工单首次进入已发布 / 已上线 / 已关闭后由轻量模型抽取问答（待审核，每张一次，升级前已结案的不抽取）；`RateMessage` 回答反馈（有帮助 / 没帮助次数，知识类回答首次有帮助时入候选）；`AddTicketCommentWith` 后台评论勾选入库；`ApproveKnowledge` / `RejectKnowledge` 审核，入库时标出可能重复；`ListUnansweredQuestions` 未答上统计（90 天）；检索重合词数不少于提问与条目中较短一方的 20%；未答上按项目分别记录 |
| v1.31 | 2026-11-24 | haiqing | 知识库一期（REQ-006）：新增 `lingo_knowledge`（迁移 0005）；后台直接答复工单时可勾选加入知识库（`AnswerTicketWith`，默认不入库，可改写，入库即生效），reviewer / admin 手动新建与维护（编辑、停用 / 恢复、删除、按来源工单停用、按引用次数列出）；检索（`SearchKnowledge`、REST `/knowledge/search`、MCP `search_knowledge`）用中文二元切词 + GIN 数组索引，`Model.Embed` 可用时后台生成向量并重排前 50 条（可选接口 `EmbeddingModelNamer` 区分向量模型）；知识问答新增知识类意图，检索知识条目与同类工单作答并附 `citations.knowledge`，来源工单按查看权限返回；版本说明不入知识库（沿用版本问答）；模型抽取、回答反馈与审核见 REQ-007 |
| v1.30 | 2026-11-24 | haiqing | 同事可见（REQ-004）：新增 `Config.TicketAudience`，按提交人放宽 external 的只读可见范围（不超出 `User.Projects`）；新增 `ListVisibleTickets`（REST `GET /tickets/visible`、MCP `list_visible_tickets`）与 `Ticket.Mine`；知识问答的查找、汇总与版本关联工单跟随放宽，同事工单带提交人姓名；写操作、附件、事件流、Notifier 与需求视角不跟随；历史会话的引用按当前范围重新判断；无迁移 |
| v1.29 | 2026-11-24 | haiqing | 连接配置存入数据库（REQ-005）：模型与 Gitea 的连接配置（地址、令牌 / API Key、Webhook 密钥、自动注册、拒绝重定向）可明文存入 `lingo_settings`（迁移 0004），经 `ConnectionSettings` / `UpdateConnectionSettings` / `TestConnectionSettings`（REST `/settings/connections`）查看、按字段修改与连通测试，权限由新增的 `Config.AuthorizeSettings` 决定（默认仅 admin）；代码配置优先；保存后当前实例立即生效、其他实例 30 秒内生效；`New` 不再要求 Gitea 地址与令牌，缺失时以未配置状态运行（Webhook 503、Gitea 任务暂缓不计失败）；改地址须同时重填密钥；LabelPrefix、ReplyMode 仍只在代码中配置 |
| v1.28 | 2026-11-24 | haiqing | 知识问答首期（REQ-003）：会话式工单与版本问答。会话只有本人可见（软删除）；模型只把提问解析为查询意图，查询由灵工按调用者权限执行，回答附引用的工单与版本；对话中给工单留言须确认（待确认操作，30 分钟有效，可回复确认或调用确认接口）；Go 方法 `CreateConversation` / `ListConversations` / `ListConversationMessages` / `DeleteConversation` / `SendMessage(Stream)` / `RetryMessage(Stream)` / `ConfirmPendingAction` / `CancelPendingAction`，REST `/conversations`（消息可 SSE 流式），MCP `ask` 等 5 个工具；可选接口 `StreamModel`（内置模型已实现）；未配置 `Model` 时返回 `ErrNoModel`（REST 501）；迁移 0003 新增会话、消息、待确认操作三张表 |
| v1.27 | 2026-11-22 | haiqing | 新增 `GiteaConfig.RejectRedirects`（默认关闭，行为与 v0.2.0 相同）：开启后灵工发往 Gitea 的全部认证请求（启动自检与全部业务路径）收到任何 3xx 一律不跟随、不向跳转目标发出任何请求，按不可重试的配置错误处理（待办 #701，GPCM REQ-049 依赖） |
| v1.26 | 2026-11-21 | haiqing | 产品中文名由「灵问」改为「灵工」（英文名 Lingo 不变）；新增可由接入方配色的 Logo（`assets/logo/`） |
| v1.25 | 2026-11-21 | haiqing | 新增转研发后驳回（REQ-002）：`RejectForwardedTicket` / `POST /tickets/{id}/reject-forwarded` / MCP `reject_forwarded_ticket`（reviewer / admin，原因必填），工单保留并改为 `rejected`，经 outbox 只关闭关联主 Issue（可重试、防重复），进度与重试 `TicketIssueClose` / `RetryTicketIssueClose`；驳回后 Gitea 回流不覆盖本地结论；新增只读迁移检查 `lingo.CheckMigrations` |
| v1.24 | 2026-11-21 | haiqing | 新增需求多视角补充（REQ-001；视角标签 `<前缀>/视角/<视角名>`）：固定视角使用者 / 业务方 / 专家 / 决策者（`User.Perspective`，由 `Authenticate` 提供，与权限角色无关）；需求类工单可由各视角追加补充（转出前后均可、只追加），Issue 正文按视角分层渲染（标记区块，单向同步）并打固定视角标签；必填视角（`Config` 默认、`Project` 覆盖）与缺失标注；新增事件 `ticket.perspective_added`、`ticket.perspective_missing`；数据隔离新增两条例外：补充人与首段提交人姓名写入 Issue、视角补充的追加与查询由 `Config.AuthorizePerspective` 判定（未配置时同工单可见范围） |
| v1.23 | 2026-11-21 | haiqing | 数据模型精简：表名统一加 `lingo_` 前缀（避免与接入方业务表重名）；表从 23 张减到 12 张——尚未实现的问答、知识库、需求评审、业务数据审计、多仓库拆单的表待实现时再经新迁移加入，自动转出覆盖值、上线记录并为项目 / 版本上的 jsonb 列，后台确认记录并入工单审计（`triage.*`），Webhook 连通时间与对账游标合并为 `lingo_repo_state`；附件不再存数据库：由接入方自己的附件系统保存与鉴权，提交时传引用（ID、文件名、地址），转出时经可选的 `Config.FetchAttachment` 读取内容上传为 Gitea 附件，未配置时只把地址写进 Issue；去掉 `UploadAttachment` / `GetAttachment`、`POST /attachments`、`GET /attachments/{id}` 与 `MaxAttachmentBytes`；`conversation_id` 随问答一并延后 |
| v1.22 | 2026-11-21 | haiqing | 模型用量与缓存：解析接口返回的 token 用量（含命中服务端前缀缓存的部分：OpenAI `cached_tokens`、DeepSeek `prompt_cache_hit_tokens`），每次调用写入 `llm_usage` 并记日志；`l.LLMUsage` / `GET /usage` / MCP `get_llm_usage`（admin）按天、用途、模型汇总并给出缓存命中率；自定义模型可实现 `UsageModel` 报告用量；建单整理的提示词按“不变在前、变化在后”排布；进程内缓存（Issue 模板、标签、整理结果）统一为带过期时间与容量上限的 `internal/cache` |
| v1.21 | 2026-11-21 | haiqing | 内置模型适配：`NewOpenAIModel`（OpenAI 及兼容接口，Chat Completions + Embeddings）、`NewDeepSeekModel`（DeepSeek，无向量接口）；标准库 HTTP 实现，429 / 5xx / 网络错误重试两次 |
| v1.20 | 2026-11-21 | haiqing | 建 Issue 前用轻量模型整理工单：新增 `Config.LightModel`（为空时用 `Model`，都为空按原内容建单），`Config.Model` 改为可选；生成标题（只改写灵工从正文生成的标题；提交人自己写的、后台确认转出的保留）、从描述中抽取模板字段（只采纳模板中的字段与选项，提交人已填的不改）、整理描述；Issue 末尾附提交人原始描述；模型失败或超时按原内容建单；不向模型发送提交人身份。后台预览留待下一步 |
| v1.19 | 2026-11-20 | haiqing | 提交人在 need_info 时补充后由机器人移除 Issue 上的需补充标签；被合并工单的提交人随目标工单收到对外进展（事件挂在各自工单上）；README 与接入示例更新 |
| v1.18 | 2026-11-20 | haiqing | 定时对账落地：`Run` 按 `Config.ReconcileInterval`（默认 10 分钟，负数关闭）对每个仓库按 PR → Issue → 评论 → 版本增量拉取（游标回看 2 分钟，首次回看 24 小时），补齐 Webhook 漏掉的合并、关闭 / 重开、领取、标签、对外评论与版本；Issue 按快照对齐，只在快照新于已采纳状态时生效；多实例时只有一个执行；某类失败不前移游标 |
| v1.17 | 2026-11-20 | haiqing | 启动自检落地：`Run` 启动时后台执行、结果写日志，也可调用 `l.SelfCheck(ctx)` 获取；`AutoRegisterWebhook` 时查找或创建 / 修正 Webhook，并发测试投递确认能到达 `WebhookHandler`（未到达时提示 `ALLOWED_HOST_LIST`）；补齐 `type/*`、`review/*` 标签；新增 `Config.SkipSelfCheck` |
| v1.16 | 2026-11-20 | haiqing | MCP Server 落地（14 个工具，与 REST 对齐）；研发 Agent 可经 `reply_ticket` 回复提交人；新增 Go 方法 `ListProjects`、`ListReleases`、`GetRelease` 与 REST `GET /projects`、`GET /releases`、`GET /releases/{id}` |
| v1.15 | 2026-11-20 | haiqing | 版本与上线落地：处理 `release`（published / updated，草稿忽略，deleted 保留记录）、`create`（只打 tag，按 semver 后缀识别预发布）、`status`、`workflow_run` 事件与 `MarkDeployed`；正式版本逐个检查已修复工单的修复提交是否包含在该 tag 中（不依赖版本先后，维护分支并行发版也适用），修复提交未知的按说明中对本仓库 Issue 的引用补漏，工单 fixed → released 并发 `ticket.released`；预发布只记录关联；只认版本号形式的 tag，且 tag 已有 Release 时以 Release 为准；上线时修复提交包含在上线版本中的 released 工单 → deployed 并发 `ticket.deployed`，版本已上线后才关联的工单发布即上线；上线信号先于版本到达时等待 2 分钟，带 tag 的信号之后按 tag 补建版本 |
| v1.14 | 2026-11-20 | haiqing | 附件与补充评论落地：`UploadAttachment` / `GetAttachment` / `AddTicketComment`，REST `POST /attachments`（multipart）、`GET /attachments/{id}`、`POST /tickets/{id}/comments`；附件随 Issue 上传并在正文引用，转出时可勾选；建单前的补充写进 Issue 正文，建单后的补充由机器人发为 Issue 评论并上传评论附件；Gitea 拒收的附件只留在灵工并在 Issue 中注明；未关联工单的附件 24 小时后清理 |
| v1.13 | 2026-11-20 | haiqing | REST `Handler` 落地（工单、后台确认、待确认列表与统计、变更流、自动转出开关、`GET /ticket-types`）；新增 Go 方法 `ListMyTickets`、`ListTicketComments`、`TicketTypes`、`AutoForwardSettings`；实现 `ListTriage`、`TriageSummary`、`ListEvents` 与待确认超时提醒；变更流只返回早于所有进行中事务的事件，游标不会跳过；PostgreSQL 最低 13 |
| v1.12 | 2026-11-18 | haiqing | 工单提交与后台确认落地：Go 方法 `CreateTicket`、`ForwardTicket`、`AnswerTicket`、`MergeTicket`、`RejectTicket` 与公开错误 `ErrInvalidInput` / `ErrForbidden` / `ErrConflict`；项目在 `Run` 启动或首次调用时同步入库（不停用配置中删掉的项目与仓库，以当前 Config 为准校验，避免滚动发布时旧实例停掉新项目）；建 Issue 经 outbox 执行，重试时按隐藏标记查重，用户文本中的灵工标记被去掉，Issue 正文不含提交人身份；建单被放弃时工单变为 `abnormal`，可再次转出 |
| v1.11 | 2026-11-18 | haiqing | Webhook 回流规则补充：新增事件 `ticket.scheduled`（排期）；Issue 关闭但尚无修复 PR 时等待 30 秒再判定；重开清除修复记录；标签全名带 `LabelPrefix`（如 `lingo/review/need-info`） |
| v1.9 | 2026-11-18 | haiqing | 细化 Gitea 对接（含启动自检；调研见 [gitea-integration.md](../architecture/gitea-integration.md)）：按仓库 Issue 表单模板提单、评论往来与对外回复规则、工单状态机、PR 合并识别修复、按 tag 区间提交关联版本、上线信号、Webhook 自动注册与对账；Gitea 最低 1.22 |

---

## 1. 概述

### 1.1 背景与问题

**现状**：研发由 Agent AI 智能开发团队承担：AI Agent 在 Gitea 中领取 Issue、编写代码、提交 PR，人类工程师负责评审与把关。研发速度大幅提升，但用户侧的提问、反馈与需求仍靠群聊、私信、邮件人工传递。

**问题**：
- **用户与 AI 研发团队之间没有通道**：用户没有也不需要 Gitea 账号；AI Agent 只能处理结构化的 Issue，读不懂零散的聊天记录。
- **反馈质量决定 AI 研发效率**：描述不清、缺少复现信息的反馈，AI Agent 无法直接动手，只能反复追问或交由人工整理。
- **大量提问其实不需要研发介入**：用法、限制、已知问题等咨询占比高，却同样流向研发，挤占研发容量。
- **反馈闭环断裂**：Issue 处理完毕，用户不知道结果，需要有人手工转达。
- **知识没有沉淀**：问答散落在各处，同样的问题被反复提出、反复解答。

**机会**：做一个可嵌入业务项目的知识问答 Agent Go 库，站在用户与 AI 研发团队之间：
- 先由灵工基于知识库直接回答，能答的当场解决；
- 答不了的，整理成结构化、带上下文的 Issue 交给 AI 研发团队，处理进展自动回传用户；
- 业务项目 `import "github.com/zhouhao4221/lingo"` 即可嵌入，通过 Go 接口、HTTP Handler 与 MCP，让业务系统、用户侧的 AI 客户端和研发侧的 Agent 都能直接接入；
- 每一次问答与 Issue 处理都回流知识库，让灵工越用越聪明。

### 1.2 产品愿景

灵工是可嵌入业务项目的知识问答 Agent Go 库，连接 Agent AI 智能开发团队与用户：用户随时提问，灵工能答即答，答不了的转成 AI 研发团队能直接处理的任务，结果自动回到用户手中，每一次问答都让知识库更完整。

### 1.3 目标与成功指标

| 目标类型 | 指标 | 当前值 | 目标值 | 衡量方式 |
|---------|-----|-------|-------|---------|
| 业务目标 | 集成 lingo 的业务项目数 | 0 | 待定 | 待定 |
| 业务目标 | 问答直接解决率（无需转 Issue） | - | 待定 | 未转 Issue 且用户认可的会话 / 全部会话 |
| 业务目标 | 转出 Issue 被 AI Agent 直接领取处理的比例 | - | 待定 | 无需人工补充信息即开始处理的 Issue / 转出 Issue |
| 用户目标 | 问答首次响应时间 | - | P95 < 5s | 会话日志 |
| 用户目标 | 工单状态变更到提交人收到通知的延迟 | - | P95 < 1 分钟 | Webhook 接收时间 vs Notifier 投递时间 |
| 技术目标 | 通知投递成功率（含重试） | - | ≥ 99.9% | outbox 表状态统计 |
| 技术目标 | 工单与 Gitea 状态一致性 | - | 补偿后 100% | 同步补偿任务对账 |

### 1.4 范围定义

**包含（In Scope）**：
- 知识问答 Agent：基于知识库与 LLM 回答用户提问，答不了时引导转为工单
- 业务数据请求：以提问人员身份、基于其权限调用接入方注册的 Tool 函数查询数据或提交操作，用于回答与工单
- 公开 API：单一公开包（根包 `lingo`），提供 Go 方法、REST JSON Handler、MCP Handler 与 Gitea Webhook Handler
- 接入与配置：`lingo.Config` 声明数据库、模型、Gitea、项目、身份解析、通知与业务数据工具；迁移由接入方显式调用 `lingo.Migrate`
- 身份与固定角色：身份由接入方经 `Authenticate` 提供，固定角色 external / agent / reviewer / admin
- 项目与对接仓库：项目及其前端、后端等多个 Gitea 仓库在代码中声明；提问 / 提交时指定项目（可选仓库）
- 对接版本记录：同步 Gitea Release，版本说明入知识库，工单关联修复版本并通知提交人
- 工单提交：类型为咨询 / Bug / 需求，转出时自动整理为结构化 Issue（问题描述、复现信息、期望结果）
- Gitea 同步：机器人账号建 Issue、打类型标签；Webhook 接收 Issue 评论/状态/标签变更
- 信息反馈：工单 / 版本事件经 outbox 回调接入方 `Notifier`，失败重试
- 需求评审：内部人员评审（通过 / 驳回 / 需补充信息）与回复，结论回写 Gitea
- 知识库：结案工单与问答会话自动抽取问答对，供问答 Agent 检索

**不包含（Out of Scope）**：
- AI 研发 Agent 本身（领取 Issue、写代码、提 PR 由研发侧 Agent 完成，灵工只负责交付任务与回传结果）
- 替代 Gitea 的研发协作功能（看板、代码评审、CI 等）
- 支持 Gitea 以外的代码托管平台（GitHub、GitLab 等）
- 前端界面（原 Web 门户、管理后台、浏览器 JS 嵌入 SDK 均不提供），界面由接入方自行实现
- 用户登录与用户管理（lingo 不存用户表、不做登录、不发令牌）
- 多租户（不区分接入方，无租户隔离）
- 在线升级（升级即 `go get -u`）；部署方式由接入方自行决定
- 工单 SLA 计时与工时统计（后续版本再评估）
- 移动端原生 App

---

## 2. 用户研究

### 2.1 目标用户

| 用户角色 | 用户特征 | 使用场景 | 核心痛点 | 期望收益 |
|---------|---------|---------|---------|---------|
| 接入开发者 | 集成 lingo 的业务项目的开发者 | `import` lingo，配置 `lingo.Config`，挂载 Handler、运行 worker，实现 Model / Notifier / Tool | 自建反馈与问答通道成本高 | 以 Go 库方式嵌入，复用业务项目已有的登录、用户体系与界面 |
| 用户（external） | 使用研发团队交付的产品的人，无 Gitea 账号，不关心研发流程；经接入方界面或 MCP 使用 | 不会用、遇到 Bug、希望增加功能 | 不知道找谁问；问题说不清；提了之后石沉大海 | 随时提问、即时得到答复；答不了的有人跟进，进展主动告知 |
| AI 研发 Agent | Agent AI 智能开发团队中的 AI Agent，在 Gitea 领取并处理 Issue；经 MCP 使用 | 读取灵工转出的 Issue，开发修复后在 Issue 中回复；通过 MCP 查询知识库与问题上下文 | 需求描述模糊、缺少复现信息时无法直接动手 | 拿到结构化、可执行的任务；处理结果自动回传用户 |
| 研发负责人（reviewer） | 监督 AI 研发团队的人类工程师 / 产品；经接入方界面或 MCP 使用 | 评审需求、把关 AI 产出、处理 AI 无法解决的问题、审核知识库 | 需求来源杂，评审结论难留痕 | 统一评审入口，结论自动同步 Gitea 与用户 |

### 2.2 用户旅程

```mermaid
%%{init: {'theme':'neutral'}}%%
journey
  title 用户提问并获得答复
  section 提问
    在接入方界面/AI 助手(MCP)提问: 4: 用户
    灵工基于知识库直接回答: 5: 灵工
  section 转出
    答不了，确认转为工单: 3: 用户
    整理为结构化 Issue: 5: 灵工
  section 处理
    AI Agent 领取并处理: 4: AI 研发 Agent
    需求评审与把关: 3: 研发负责人
  section 反馈
    收到处理结果通知: 5: 用户
    问答回流知识库: 5: 灵工
```

### 2.3 竞品分析

| 竞品 | 优势 | 劣势 | 我们的差异化 |
|-----|-----|-----|-------------|
| 直接使用 Gitea Issue | 零开发，研发习惯 | 用户需账号，无问答、无反馈通知与知识库 | 用户免账号，先问答后转 Issue，自动反馈 |
| 通用工单系统（如 Zammad、Jira Service Management） | 功能完备 | 与 Gitea 割裂，工单不面向 AI Agent 消费 | 以 Gitea 为事实来源，Issue 为 AI 研发可执行格式 |
| 通用 AI 客服 / 知识库问答 | 即时回答 | 答不了就断了，不连接研发 | 问答与研发闭环，处理结果回流知识库 |
| 各业务系统自建反馈模块 | 贴合业务 | 重复建设，数据分散 | Go 库嵌入 + MCP 统一接入 |

---

## 3. 功能需求

### 3.1 功能概览

| 优先级 | 功能模块 | 功能描述 | 用户价值 | MVP |
|-------|---------|---------|---------|-----|
| P0 | 知识问答 Agent | 基于知识库与 LLM 回答提问，答不了时引导转工单 | 能答即答，减少研发打扰 | 是 |
| P1 | 业务数据请求 | 以人员身份、按其权限调用接入方注册的 Tool 函数，结果用于回答 | 直接回答“我的数据”类问题 | 否 |
| P0 | 公开 API（Go 接口 / HTTP Handler） | 根包 `lingo` 提供 Go 方法与 REST JSON Handler：提问、工单、评审、知识库、版本 | 业务项目以库方式嵌入 | 是 |
| P0 | MCP Server | `MCPHandler` 以 MCP 工具暴露提问、检索知识库、提交/查询工单，与 REST 对齐 | AI 客户端与研发 Agent 直接接入 | 是 |
| P0 | 接入与配置 | `lingo.Config` 声明依赖与扩展点；`lingo.Migrate` 显式迁移；挂载 Handler、运行 worker | 接入方按需组装，自行决定单体或拆分进程 | 是 |
| P0 | 项目与对接仓库 | 在代码中声明项目及其多个仓库（前后端等）；按项目提问，Issue 落到项目内合适的仓库 | 用户按产品提问，问题直达对应仓库 | 是 |
| P0 | 工单提交 | 咨询、Bug、需求；文字 + 截图 / 附件，接口供接入方弹窗组件调用；转出时整理为结构化 Issue | AI 研发可直接处理 | 是 |
| P0 | 后台确认转出 | 后台人员确认后转出到 Gitea，或直接答复、合并、驳回；按项目与类型设自动 / 手动开关 | 过滤无效反馈，Issue 质量可控 | 是 |
| P0 | 数据隔离 | 工单、会话、附件按提交人 ID 归属，按角色与项目控制可见范围；个人信息不外传 Gitea（需求视角区块中的补充人与首段提交人姓名除外，见 3.2.2.1） | 用户之间、项目之间互不可见 | 是 |
| P0 | Gitea 同步 | 按灵工统一工单模板建 Issue + 作用域标签（REQ-013）；评论双向往来；Webhook 回流评论、指派、标签、里程碑、PR 合并、关闭 / 重开；定时对账 | 研发留在 Gitea 工作 | 是 |
| P0 | 信息反馈（Notifier） | 工单 / 版本事件经 outbox 回调接入方 `Notifier`，失败重试 | 提交人及时获知进度，渠道由接入方决定 | 是 |
| P1 | 需求评审 | 内部人员评审需求类工单并回复，结论回写 Gitea | 评审有入口、有记录 | 是 |
| P2 | 需求多视角补充 | 使用者 / 业务方 / 专家 / 决策者分视角追加补充需求，Issue 按视角分层呈现并标注缺失视角 | 开发者看清各方意见、发现信息缺口 | 否 |
| P0 | 身份与固定角色 | 预置固定角色，身份由接入方经 `Authenticate` 提供并映射角色；按角色控制权限 | 复用接入方用户体系，权限清晰 | 是 |
| P0 | 知识库 | 结案工单与问答会话抽取问答对，供问答 Agent 检索 | 问答 Agent 的知识来源 | 是 |
| P1 | 对接版本记录 | 同步 Gitea Release，版本说明入知识库，工单关联修复版本并通知；识别上线 | 用户知道问题在哪个版本解决、何时上线 | 否 |

### 3.2 功能详情

#### 3.2.0 知识问答 Agent

**功能描述**：灵工本身是一个知识问答 Agent。用户从任一入口提问，灵工检索知识库并结合 LLM 生成回答；无法回答或用户不满意时，引导用户补充信息并转为工单。

**用户故事**：
> 作为用户，我希望提问后立刻得到答复；答不了时，系统帮我把问题整理清楚交给研发，而不是让我重新描述一遍。

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  A[用户提问] --> B[检索知识库]
  B --> C{能回答?}
  C -- 是 --> D[生成回答并附来源]
  D --> E{用户满意?}
  E -- 是 --> F[会话结束 / 回流知识库]
  E -- 否 --> G[追问补充信息]
  C -- 否 --> G
  G --> H[整理为结构化工单]
  H --> I[创建 Gitea Issue]
```

**业务规则**：
- 回答需附知识来源（知识条目 / 历史工单），无可靠依据时不编造，直接说明并引导转工单
- 转工单前由灵工按统一模板整理关键信息（需求：业务场景 / 期望结果 / 验收标准；问题：业务场景 / 实际表现 / 正常结果；咨询：业务场景 / 具体疑问 / 已知情况），整理成 AI 研发 Agent 可执行的 Issue（REQ-013）
- 转工单需用户确认，会话记录随工单附带
- 模型服务由接入方经 `Config.Model`（`lingo.Model` 接口：Chat + Embed）提供；提示词是否可配置：待定

**验收标准**：
- [ ] 知识库已有答案的问题，灵工直接回答并给出来源
- [ ] 知识库无答案时不编造，引导转为工单
- [ ] 转出的 Issue 包含结构化的问题描述、复现信息与原始会话链接

#### 3.2.0.1 公开 API：Go 接口、HTTP Handler 与 MCP

**功能描述**：灵工只提供公开 Go API：单一公开包（根包 `lingo`），其余实现位于 `internal/`。`lingo.New` 返回的实例 `l` 提供以下接入形式，能力一致：
- **Go 方法**：`Ask`、`CreateTicket`、`GetTicket`、`ReplyTicket`、`Review`、`SearchKnowledge`、`ListReleases` 等，接入方可不走 HTTP 直接调用
- **REST JSON 接口**：`l.Handler()`，提供提问、工单、评审、知识库、版本能力
- **MCP Server**：`l.MCPHandler()`，Streamable HTTP，以 MCP 工具形式暴露能力，与 REST 对齐，供用户侧 AI 客户端（IDE、桌面助手等）和研发侧 AI Agent 直接调用
- **Gitea Webhook**：`l.WebhookHandler()`，验签 + 去重
- **后台 worker**：`l.Run(ctx)`，负责 outbox 投递、Gitea 同步补偿、知识库生成

**MCP 工具**（与 REST 对齐）：

| 工具 | 说明 | 主要使用方 |
|-----|-----|----------|
| `list_projects` | 列出当前身份可对接的项目及其仓库 | 两侧 |
| `list_ticket_types` | 可提交的工单类型与表单段落（灵工统一模板，REQ-013） | 用户侧 AI 客户端 |
| `create_ticket` | 提交咨询 / Bug / 需求工单（指定 `project`，可选 `repo`） | 用户侧 AI 客户端 |
| `get_ticket` | 查询工单状态、对调用者可见的评论与附件列表、Issue 与修复版本 | 两侧 |
| `list_my_tickets` | 本人提交的工单 | 用户侧 AI 客户端 |
| `reply_ticket` | 在工单中留言：提交人补充、后台答复，或研发 Agent 回复提交人（同步为带对外标记的 Issue 评论并通知提交人） | 两侧 |
| `add_perspective` / `list_perspectives` | 以调用者视角追加需求补充 / 查询按视角分组的补充与缺失视角（见 3.2.2.1，名称暂定） | 两侧 |
| `list_events` | 按 ID 增量拉取进展事件 | 两侧 |
| `list_triage` / `forward_ticket` / `answer_ticket` / `merge_ticket` / `reject_ticket` | 后台确认（reviewer / admin） | 研发负责人 |
| `confirm_ticket` / `return_ticket` | 上线后确认完成 / 反馈还有问题（仅提交人本人，见 REQ-014） | 提交人 |
| `record_ticket_fix` | 补记修复或标记已上线，依据必填（reviewer / admin，见 REQ-014） | 研发负责人 |
| `reject_forwarded_ticket` / `get_issue_close` / `retry_issue_close` | 驳回已转研发工单、关闭关联 Issue 的进度与重试（reviewer / admin，见 3.2.2.2） | 研发负责人 |
| `list_releases` / `get_release` | 版本记录、关联工单与上线记录 | 两侧 |
| `ask` / `list_conversations` / `list_conversation_messages` | 以自然语言询问工单进展与发版（首期，见 REQ-003）；会话列表与历史 | 两侧 |
| `confirm_action` / `cancel_action` | 确认 / 取消 `ask` 提出的待确认操作（如给工单留言） | 两侧 |
| `search_knowledge` | 检索知识库（REQ-006） | 两侧 |

**业务规则**：
- Handler 内的路径为相对路径，挂载前缀由接入方决定（见 3.2.1）
- REST 与 MCP 的请求身份均由接入方提供的 `Authenticate` 解析（见 3.2.0.2）；Go 方法如何传入身份：待确认
- MCP 传输方式：Streamable HTTP，无状态（只接受 POST、直接返回 JSON 响应，不开 SSE 流、不维护会话），多实例部署安全；带 Origin 头的请求须与 Host 同源；不支持 stdio
- 工具的权限与数据隔离与 Go 方法相同，在领域层执行；工具执行错误以 `isError` 结果返回
- Go 方法签名、REST 路径与请求格式：待设计

**验收标准**：
- [ ] 通过 Go 方法可完成提问、检索、提交与查询工单
- [ ] 通过 REST 接口与 MCP 客户端可完成同样操作
- [ ] 未授权身份无法调用研发侧工具

#### 3.2.0.2 身份与固定角色（由接入方提供）

**功能描述**：lingo 不存用户表、不做登录、不发令牌。接入方通过 `Config.Authenticate`（`func(r *http.Request) (lingo.User, error)`）解析请求身份，返回 `lingo.User{ID, Name, Email, Role, Perspective, Scopes}`：`ID` 为接入方自己的用户 ID，`Role` 由接入方把自身用户映射为下列固定角色之一，可选 `Projects` 限制可访问的项目（见 3.2.0.3）。系统预置一组固定角色，不支持自定义角色或细粒度权限配置。

`Perspective` 是与权限无关的**视角**（使用者 `user` / 业务方 `business` / 专家 `expert` / 决策者 `leader`），由接入方按自身用户身份映射，为空视为 `user`；只决定需求补充归入哪一层，不授予任何权限（见 3.2.2.1）。

**固定角色**：

| 角色 | 标识 | 权限 |
|-----|-----|-----|
| 用户 | `external` | 提问、提交工单、查看本人会话与工单（可见范围见 3.2.0.6） |
| AI 研发 Agent | `agent` | 通过 MCP / REST 接口读取工单、回复用户、检索知识库 |
| 研发负责人 | `reviewer` | 在用户权限之外：查看所负责项目的全部工单、确认转出、评审需求、回复用户、审核知识库 |
| 管理员 | `admin` | 全部权限 |

**用户故事**：
> 作为接入开发者，我希望沿用业务项目已有的登录与用户体系，只把当前用户映射为灵工的固定角色，不必维护第二套账号。

**业务规则**：
- 角色集合固定，权限随角色内置，不提供角色编辑
- 登录、用户管理、令牌签发由接入方负责；每个 AI Agent 的身份如何区分由接入方在 `Authenticate` 中处理
- 同一角色的多个用户权限相同，操作记录按 `User.ID` 留痕
- 视角集合同样固定，与角色相互独立；每个用户同一时刻只有一个视角

**验收标准**：
- [ ] `Authenticate` 返回不同角色时，只能执行该角色权限内的操作
- [ ] 工单回复、评审等操作记录到具体 `User.ID`

#### 3.2.0.3 项目与对接仓库（代码声明）

**功能描述**：灵工以**项目**为对接单位。一个项目可包含多个 Gitea 仓库（如前端、后端、移动端）。项目与仓库由接入方在 `Config.Projects`（`[]lingo.Project`）中声明，`New` 时同步入库；提问或提交工单时指定项目（可进一步指定仓库），问答在整个项目范围内进行，转出的 Issue 落到项目下合适的仓库。

**用户故事**：
> 作为用户，我只关心“哪个产品出了问题”，不想分辨是前端还是后端；我希望选择项目后提问，由灵工判断问题该交给哪个仓库。
>
> 作为接入开发者，我希望在代码中把一个产品的前后端仓库声明到同一个项目下，并设置项目内的默认仓库。

**层级关系**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  C[Config.Projects] -->|New 时同步入库| P[项目]
  P --> R1[前端仓库]
  P --> R2[后端仓库]
  P --> R3[其他仓库]
```

**指定方式**：

| 入口 | 方式 |
|-----|-----|
| Go 方法 / REST 接口 | 参数 `project`（项目标识），可选 `repo`（`owner/name`，须属于该项目） |
| MCP | 工具参数 `project`、可选 `repo`；可先调用 `list_projects` 获取可选项目及其仓库 |

**业务规则**：
- 项目在代码中声明（标识、名称、说明及其仓库）；仓库归属一个项目，并标注类型（前端 / 后端 / 移动端 / 文档 / 其他）；一个仓库只属于一个项目；`lingo.Project` 具体字段：待确认
- 每个项目设一个默认仓库；机器人账号需对项目下所有仓库有 Issue 读写权限
- 项目授权（谁能访问哪个项目）由接入方在 `Authenticate` / 业务中处理；`User.Projects` 为可选限制，设置后只能指定其中的项目
- 未指定 `project` 时取 `Config.Projects` 中第一个项目（须在 `User.Projects` 范围内，否则报错要求指定）
- 问答范围：知识库检索覆盖项目下所有仓库的知识与版本说明，回答时注明来源仓库
- Issue 落库仓库的确定顺序：用户指定的 `repo` → 问答 Agent 按问题内容判断（如界面 / 交互类 → 前端仓库，接口 / 数据类 → 后端仓库），转出前请用户确认 → 项目默认仓库
- 跨仓库问题（前后端都要改）：在主要仓库创建 Issue，并在其他相关仓库创建关联 Issue 互相引用（是否自动创建：待定）
- 工单创建后仓库调整由研发负责人操作（是否支持跨仓库迁移 Issue：待定）

**验收标准**：
- [ ] 在 `Config.Projects` 中声明项目、多个仓库与默认仓库后，`New` 时同步入库
- [ ] 设置 `User.Projects` 时，指定其外的项目被拒绝
- [ ] 指定项目提问时，回答可引用该项目下任一仓库的知识，并注明来源仓库
- [ ] 未指定仓库时，问答 Agent 给出建议仓库，用户确认后 Issue 创建在该仓库
- [ ] `list_projects` 仅返回当前身份可对接的项目及其仓库

#### 3.2.0.4 对接版本记录

**功能描述**：灵工同步各对接仓库在 Gitea 中的版本记录（Release / Tag 及版本说明），用于三件事：
- **问答**：版本说明入知识库，回答“最新版本有什么变化”“这个问题在哪个版本修复了”“某功能从哪个版本开始支持”
- **关联**：以两个版本 tag 之间的提交为准定位已发布的修复，版本说明中的 Issue 引用（如 `closes #12`、`#12`）补漏，把工单与修复版本关联
- **通知**：包含某工单的版本发布后，通知提交人“已在 vX.Y.Z 发布”；识别到上线后再通知“已上线”

**用户故事**：
> 作为用户，我希望知道我反馈的问题在哪个版本修复、我现在用的版本有哪些已知问题，以便决定是否升级。
>
> 作为 AI 研发 Agent，我希望发版后关联的工单自动更新并通知用户，不需要逐个回复。

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  A[Gitea 发布 Release] --> B[Webhook / 定时同步]
  B --> C[保存版本记录]
  C --> D[版本说明入知识库]
  C --> E[比较上一 tag...本 tag 的提交]
  E --> F[匹配工单修复提交 / PR]
  C --> E2[解析说明中的 Issue 引用补漏]
  E2 --> F
  F --> G[工单 released，经 Notifier 通知]
  H[部署流水线 / 提交状态 / MarkDeployed] --> I[工单 deployed，经 Notifier 通知]
```

**业务规则**：
- 来源：Gitea Release（标签、标题、说明、发布时间、是否预发布）；通过 `release` Webhook（published / updated / deleted）实时接收，并定时全量同步兜底；只打 tag 不建 Release 的仓库经 `create` 事件（`ref_type=tag`）与定时列 tag 同步
- 同步项目下各仓库的版本；草稿（draft）不同步，预发布（prerelease）同步但单独标记，是否通知：待定
- 关联规则：
  1. 取同仓库上一个正式版本 tag，调用 `compare/{prevTag}...{tag}` 得到区间提交；
  2. 提交命中工单的 `fixed_commit`，或经 `commits/{sha}/pull` 反查到的 PR 命中工单的 `fixed_pr`，即关联；
  3. 再解析版本说明中的 `#N` / `owner/repo#N` 补漏（`release_tickets.ref` 记录来源：`commit` 或引用原文）；
  4. 同一工单出现在多个版本时取最早的正式版本
- 跨仓库工单（一个工单对应前端、后端多个 Issue）：所有关联 Issue 的修复都已发布才算 `released`，都已上线才算 `deployed`
- 上线识别（Gitea 无 Deployment API），按仓库配置 `Repo.Deploy`，任一信号命中即视为该版本上线：
  - Gitea Actions（需 Gitea ≥ 1.25）：`workflow_run` 事件 `completed` 且 `conclusion=success`，工作流文件名匹配 `Deploy.Workflow`，以 run 的 `head_sha` / tag 对应版本；补偿用 `GET /actions/runs`
  - 提交状态：外部 CI/CD 调用 `POST /statuses/{sha}`，`context` 等于 `Deploy.StatusContext`（如 `deploy/production`）且 `state=success`，灵工经 `status` 事件识别
  - 接入方调用 `l.MarkDeployed(ctx, repo, tag, env)`（始终可用的兜底）；只用这种方式的仓库声明 `Deploy.Manual`，灵工据此知道项目有上线信号
- 研发约定：PR 正文写 `Fixes owner/repo#N`（Gitea 关闭关键词，PR 合并后自动关闭 Issue），写全仓库名，跨仓库修复同样适用；每个项目配置上线信号；不要只评论“已上线”后手动关闭 Issue。漏写或手动关单时由后台 `RecordTicketFix` 补记（REQ-014）
- 提交 Bug 时可填写当前使用版本（Go 方法 / HTTP 接口 / MCP 参数 `version`），问答 Agent 据此判断问题是否已在更新版本修复，并提示升级
- 版本记录按仓库保存、按项目汇总：按项目查询时按时间合并前后端各仓库的发布；问答时引用所选项目下的版本记录并注明仓库
- 项目是否需要统一的产品版本号（映射到各仓库的版本组合）：待定
- 版本格式遵循 semver（`vX.Y.Z`）；非 semver 标签按发布时间排序

**MCP 工具（新增）**：

| 工具 | 说明 |
|-----|-----|
| `list_releases` | 列出指定项目（或其下某仓库）的版本记录（可分页、可过滤预发布） |
| `get_release` | 查看某版本的说明与关联工单 |

**验收标准**：
- [ ] Gitea 发布 Release 后，灵工在 1 分钟内同步该版本记录
- [ ] 修复 PR 已合并的工单，在包含该合并提交的版本发布后显示修复版本，提交人收到发布通知；版本说明未写 `#N` 时同样能关联
- [ ] 配置的部署工作流成功、提交状态成功或调用 `MarkDeployed` 后，相关工单变为已上线，提交人收到通知
- [ ] 用户问“某问题在哪个版本修复”时，问答 Agent 能给出版本号并附版本说明来源
- [ ] 提交 Bug 并填写旧版本号，若该问题已在新版本修复，问答 Agent 提示升级

#### 3.2.0.5 基于人员权限的业务数据请求（Tool 函数）

**功能描述**：问答过程中，灵工可以**以提问人员的身份**调用接入方注册的业务数据工具（`lingo.Tool`，Go 函数），查询数据或提交业务操作，把结果用于回答或附到工单中。是否能取到数据、能取到哪些数据，由该人员的权限决定，灵工不持有超越用户本人的权限。

**用户故事**：
> 作为用户，我问“我昨天提交的订单 1024 为什么审批失败”，希望灵工直接查到这张订单的状态和失败原因来回答，而不是让我截图。
>
> 作为接入方，我希望灵工只能看到当前用户本人有权看到的数据，并且每一次数据请求都有记录可查。

**人员信息**：

| 来源 | 内容 |
|-----|-----|
| `Authenticate` 返回的 `lingo.User` | `ID`（接入方用户 ID）、`Name`、`Email`、`Role` |
| `User.Scopes` | 用户可用的数据权限，如 `order:read`、`order:read:dept`、`leave:apply` |

> 人员信息与权限由接入方提供，灵工只校验和使用，不自行修改。

**工具注册**：接入方在 `Config.Tools`（`[]lingo.Tool`）中注册可供灵工调用的业务数据工具：

| 字段 | 说明 |
|-----|-----|
| `Name` / `Description` | 供问答 Agent 理解何时调用，如“查询订单详情” |
| `InputSchema` | 入参定义（JSON Schema），如 `order_id` |
| `Scope` | 调用前用户必须具备的 scope，如 `order:read` |
| `Mode` | `read`（查询） / `write`（操作，如提交申请、重试任务） |
| `Sensitive` | 返回结果中需脱敏的字段路径（`[]string`，如 `customer.phone`、`items.*.price`） |
| `Timeout` | 调用时限，0 为 10 秒，上限 60 秒（REQ-008） |
| `Call` | `func(ctx, lingo.User, json.RawMessage) (any, error)`，业务侧实现；可返回 `ToolOutput{Project, Data}` 声明数据的实际归属项目 |

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  A[用户提问] --> B[问答 Agent 判断需要业务数据]
  B --> C{User.Scopes 含<br/>Tool.Scope?}
  C -- 否 --> D[告知无权限 / 建议转工单]
  C -- 是 --> E{Mode 为 write?}
  E -- 是 --> F[展示操作内容，用户确认]
  E -- 否 --> G[调用 Tool.Call，传入当前 User]
  F --> G
  G --> H[业务侧在 Call 内二次校验并返回]
  H --> I[脱敏后用于回答 / 附到工单]
  G --> J[写入 data_requests 审计（摘要）]
```

**业务规则**（REQ-008 已实现只读部分，`write` 与转工单附带数据待后续需求）：
- **代用户请求，双重校验**：灵工先校验 `User.Scopes` 含 `Tool.Scope`（问答中模型也看不到无权限的工具）；`Call` 收到当前 `lingo.User`，业务侧必须在 `Call` 内按该用户的权限二次校验并做数据范围过滤。灵工不使用任何超级账号。无权限、工具不存在、结果声明的归属项目不可访问三者返回相同结果（not_found），不暴露工具或项目是否存在
- **注册校验**：`Name` 只含字母数字下划线（≤ 64）、`Mode` 为 `read`、`Scope` 非空、`InputSchema` 为 JSON 对象、`Call` 非空、`Timeout` 在 0–60 秒；不满足的忽略并记 Warn，不影响启动；与内置 MCP 工具或先注册的工具同名（不区分大小写）时忽略后者，不覆盖
- **入口**：知识问答（意图 `data_query`，每次提问最多一个工具，工具清单最多 30 个、描述截断 300 字）、MCP（`tools/list` 按调用人列出）、Go `CallTool`
- **只用于本次回答**：原始结果按 `Sensitive` 脱敏、超过 8KB 截断，不写入会话（引用只记工具名）、知识库、审计与日志；回答正文照常保存；业务数据类回答不进入知识库候选与未答上统计
- **超时、并发与熔断**：默认 10 秒（`Tool.Timeout`，上限 60 秒）；每个工具最多 8 个、合计 64 个调用在途，超时后仍未退出的 `Call` 继续占用名额；同一工具 5 分钟内连续失败 5 次暂停 1 分钟（只在当前实例内），之后放行一次试探；暂停前已在途的调用晚到的结果不计入
- **业务结果与技术故障**：`Call` 返回 `ErrNotFound`（查无数据）或 `ErrForbidden`（业务侧拒绝）是正常业务结果，记入审计、不计入熔断，对外与工具不存在相同；其他错误计入熔断
- **审计**：调用前先写待完成记录（写不进不调用），记录人员、工具、入口、参数摘要（只含 `InputSchema` 声明的参数，拒绝记录只有参数名）、状态与原因、耗时，不含结果与错误原文，保留 180 天（按数据库时钟清理）；租约过期的待完成记录由 `Run` 标为中断（与是否注册工具无关）。可见范围：本人；reviewer / admin 另见归属项目在其 `User.Projects` 中明确列出的记录（`User.Projects` 为空不授予跨用户审计）；归属项目只取 `Call` 返回的 `ToolOutput.Project` 声明，未声明的只有本人可见
- **日志与错误**：不含参数值、原始结果、`Call` 错误原文、panic 内容与数据库错误详情
- **操作需确认**（待后续需求）：`write` 类工具必须向用户展示将要提交的内容并经明确确认后才调用；防重复提交使用幂等键
- **转工单时的数据**（待后续需求）：业务数据随工单转给 AI 研发 Agent 前需用户同意，并按 `Sensitive` 脱敏
- **失败处理**：`Call` 返回错误时如实告知用户，不编造数据

**验收标准**：
- [x] 接入方可在 `Config.Tools` 注册工具并配置 `Scope`、`Mode`、`Sensitive` 与 `Timeout`
- [x] 具备权限的用户提问时，灵工以其身份调用 `Call` 并基于返回数据回答
- [x] 不具备权限的用户无法触发调用；`Call` 拒绝时灵工如实告知
- [ ] `write` 类工具未经用户确认不会被调用（本期不调用 `write` 类工具）
- [x] 每次请求均有审计记录；业务数据不进入知识库
- [ ] 转工单时按 `Sensitive` 脱敏（待后续需求）


#### 3.2.0.6 提交人身份与数据隔离

**功能描述**：lingo 无租户，但必须保证不同用户、不同项目之间的数据互不可见。所有工单、会话、附件都关联提交人的接入方用户 ID（`User.ID`），并按角色与项目做访问控制；提交人的个人信息不外传到 Gitea。

**业务规则**：
- **归属**：工单、会话、附件、补充评论都记录 `user_id`（接入方用户 ID）及提交时的姓名 / 邮箱快照；快照只用于后台展示与通知，不用于权限判断
- **访问控制**（所有接口与 MCP 工具在领域层统一执行，不依赖调用方自觉）：

| 角色 | 工单 / 会话 / 附件可见范围 | 可执行操作 |
|-----|-----|-----|
| `external` | 仅 `user_id` 等于本人的数据；配置 `Config.TicketAudience` 时另可只读查看其返回的提交人在 `User.Projects` 内的工单（REQ-004） | 提交、补充、查看本人工单与对外回复；同事的工单只能查看 |
| `agent` | `User.Projects` 内项目的已转出工单；看不到待确认、已驳回的工单 | 读取工单上下文、回复用户 |
| `reviewer` | `User.Projects` 内项目的全部工单 | 确认转出、答复、合并、驳回、评审 |
| `admin` | `User.Projects` 内项目的全部工单（为空表示全部项目） | 全部操作，含修改自动转出开关 |

- **同事可见（REQ-004）**：`TicketAudience` 只放宽读（查看、对外评论、可见工单列表、知识问答、版本关联工单），不放宽写（留言、补附件、补充视角）、附件、事件流 / Notifier 与需求视角；按提交人判断（合并工单的主工单不随之可见）；名单上限 1000；回调失败按未放宽处理
- **反馈管理列表（REQ-010）**：`ListTickets` / `GET /tickets` 的范围与上表及知识问答检索相同（同一套领域逻辑）：external 默认只含本人，显式 `IncludeShared` 才含 `TicketAudience` 同事工单；agent 只含已转出；reviewer / admin 为 `User.Projects` 内全部；范围外项目返回空列表；`Total` 与列表同一筛选、同一范围，不反映范围外的数量（游标与 `offset` 翻页相同）
- **越权返回 404**：访问不属于自己的工单、附件时返回“不存在”，不暴露其存在
- **存储层强制带范围**：store 层查询函数必须接收访问范围（用户 ID / 项目集合），不提供不带范围的列表查询；测试覆盖越权场景
- **对 Gitea 脱敏**（REQ-013 修订）：Issue 首段**公开**原始提出人的姓名（`User.Name`）、业务账号（`User.Account`）与岗位（`User.Position`，缺失写“未登记”），均为提交时取自接入方 `Authenticate` 的快照，不取请求正文、表单、提交环境或模型输出，不以机器人或确认转出的后台人员代替；姓名与业务账号缺一（或含手机号、邮箱）、或由 `agent` 角色提交的工单不能转出。Issue 与评论中仍不写手机号、邮箱与 `User.ID`，技术上下文中的手机号与邮箱被去掉；补充评论仍只署“提交人”；需求视角区块标注补充人 `User.Name`（见 3.2.2.1）。附件转出前由后台人员勾选（3.2.1.2）
- **研发回复的可见性**：只有按 `ReplyMode` 判定为对外的评论（3.2.2）才出现在提交人的工单详情中
- **知识库**：从工单抽取问答对时去除提交人身份信息与附件内容；业务数据工具的结果不入库（3.2.0.5）
- **合并工单**：被合并工单的提交人只能看到目标工单的对外进展，看不到其他提交人的内容与附件
- **需求视角补充（例外）**：项目内需求类工单的视角补充，追加与查询由 `Config.AuthorizePerspective(ctx, u, ticket, write)` 判断（Go 方法、REST、MCP 都经过它；lingo 先校验工单属于 `User.Projects` 且为需求类型）；未配置时按工单可见范围：external 只能是本人的需求，agent 只能是已转出的，reviewer / admin 为项目内全部。要让业务方、专家、决策者参与他人的需求，接入方在该回调中按自己的规则放行；查询只返回视角补充，不含其他评论、附件与提交人 Email / ID（见 3.2.2.1）

**验收标准**：
- [ ] `external` 用户用他人的工单 ID、附件 ID 访问时返回 404
- [ ] `agent` / `reviewer` 无法访问 `User.Projects` 之外项目的工单
- [ ] 转出的 Issue 首段含提出人姓名、业务账号与岗位；正文与评论中不包含手机号、邮箱与 `User.ID`；缺姓名或业务账号的工单不能转出（REQ-013）
- [ ] 知识库条目中不出现提交人身份信息

#### 3.2.1 接入与配置

**功能描述**：接入方在业务项目中 `import "github.com/zhouhao4221/lingo"`，通过 `lingo.New(lingo.Config{...})` 创建实例，显式执行迁移，并把 Handler 挂到自己的路由上。最小接入示例见 `examples/server/main.go`。

**接入示例（草案）**：

```go
l, err := lingo.New(lingo.Config{
    DB:           db,       // 接入方提供的 *sql.DB（PostgreSQL）
    Model:        myModel,  // lingo.Model：Chat + Embed
    Gitea:        lingo.GiteaConfig{BaseURL: ..., Token: ..., WebhookSecret: ...},
    Projects:     []lingo.Project{...},
    Authenticate: func(r *http.Request) (lingo.User, error) { ... },
    Notifier:     myNotifier,
    Tools:        []lingo.Tool{...},
})

lingo.Migrate(ctx, db) // 在发布流程中显式调用

mux.Handle("/lingo/", http.StripPrefix("/lingo", l.Handler()))
mux.Handle("/mcp", l.MCPHandler())
mux.Handle("/webhooks/gitea", l.WebhookHandler())
go l.Run(ctx)
```

**Config 字段**：

| 字段 | 说明 |
|-----|-----|
| `DB` | 接入方提供的 `*sql.DB`（PostgreSQL），驱动由接入方选择，lingo 不引入数据库驱动依赖 |
| `Model` | `lingo.Model` 接口：Chat + Embed，接入方实现或用适配器 |
| `Gitea` | `lingo.GiteaConfig{BaseURL, Token, WebhookSecret}`；可选 `RejectRedirects` 禁止 Gitea 请求跟随 HTTP 重定向（见 4.3） |
| `Projects` | 项目与仓库声明，`New` 时同步入库（见 3.2.0.3） |
| `Authenticate` | 接入方解析请求身份，返回 `lingo.User`（见 3.2.0.2） |
| `Notifier` | `lingo.Notifier` 接口：工单 / 版本事件回调接入方（见 3.2.3） |
| `Tools` | 业务数据工具，代用户取数（见 3.2.0.5） |
| `FetchAttachment` | 可选：读取附件内容，转出时上传为 Gitea 附件；未配置时只把附件地址写进 Issue（见 3.2.1.1） |
| `TriageRemindAfter` | 待确认工单的提醒间隔，默认 24 小时；负数关闭提醒（见 3.2.1.2） |
| `AutoConfirmDays` | 上线后提交人未确认时自动确认的天数，默认 7；负数关闭自动确认（见 REQ-014） |
| `Project.AutoForward` | 按工单类型的自动转出默认值，未配置为手动确认（见 3.2.1.2） |

**业务规则**：
- 迁移 SQL 经 `go:embed` 打包在库内，由接入方在发布流程中显式调用 `lingo.Migrate(ctx, db)`；`New` 时不自动执行迁移（见 5.4）
- 挂载路径由接入方决定；`l.Run(ctx)` 可与 Handler 分进程运行，接入方自行决定单体或拆分进程
- 登录、用户管理、界面、部署、升级由接入方处理；升级 lingo 即 `go get -u`

**验收标准**：
- [ ] 按 `examples/server/main.go` 完成 `New`、`Migrate`、挂载与 `Run` 后，可跑通提问、转工单与通知闭环
- [ ] `New` 不执行迁移；未调用 `Migrate` 时的行为：待确认

#### 3.2.1.1 反馈提交接口（供接入方弹窗组件对接）

**功能描述**：网页上的反馈入口是一个弹出窗口：用户选择类型（咨询 / Bug / 需求）、输入文字、截图或上传文件后提交。弹窗界面由接入方实现（lingo 不提供前端），lingo 提供它需要的全部接口与字段约定：提交工单、查看本人工单与进展、补充信息。附件由接入方自己的附件系统上传与保存，提交时只传附件引用。

**用户故事**：
> 作为用户，我希望在出问题的页面点开弹窗，选“Bug”，粘贴截图、写两句话就能提交，之后在同一个弹窗里看到处理进展。
>
> 作为接入开发者，我希望弹窗只调几个接口，身份沿用宿主页面的登录态，不需要额外签发令牌。

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
sequenceDiagram
  participant U as 用户（弹窗）
  participant H as 接入方页面
  participant L as lingo Handler
  U->>H: 选类型、输入文字、截图 / 选文件
  H->>H: 截图 / 文件上传到接入方自己的附件系统
  H->>L: POST /tickets（type、content、attachments 引用、context）
  L-->>H: ticket（status=pending_triage 或 submitted）
  H->>L: GET /tickets/mine、GET /tickets/{id}
  L-->>H: 状态、对外回复、版本 / 上线信息
```

**接口（Handler 相对路径，Go 方法同名能力）**：

| 接口 | 说明 |
|-----|-----|
| `GET /ticket-types` | 可选类型与每类的表单段落（灵工统一模板，与 Issue 段落一一对应，见 3.2.2 与 REQ-013），弹窗据此渲染表单；`required` 段落提交时不强制，可只写 `content` |
| `POST /tickets` | 提交工单：`project`、`repo`（可选）、`type`、`title`（可选，缺省由模型生成）、`content`（自然描述）、`fields`（模板段落：`scene`、`expected`、`acceptance`、`actual`、`normal`、`question`、`known`）、`attachments`（附件引用：`id`、`name`、`url`，可选 `content_type`、`size`）、`context`（页面 URL、页面标题、浏览器、`version`，由弹窗自动采集） |
| `GET /tickets/mine` | 本人工单列表，按状态过滤、分页 |
| `GET /tickets` | 反馈管理列表（REQ-010）：按项目、仓库、类型、状态、关键词、提交人姓名、时间筛选，游标分页，返回 `{tickets, total, next_before}`；`sort=triage_since` 时只含待确认、按进入待确认的时间从早到晚，用 `cursor` / `next_cursor` 翻页；范围见 3.2.0.6 |
| `GET /tickets/{id}` | 工单详情：状态时间线、对外回复、附件、修复版本、上线时间；不返回 Gitea 内部讨论 |
| `POST /tickets/{id}/comments` | 用户补充说明，可带 `attachments`；已转出时同步为 Issue 评论 |

**业务规则**：
- 身份由接入方 `Authenticate` 从请求中解析（同域 cookie 或接入方令牌），lingo 不另发凭据；未登录用户能否提交由接入方在 `Authenticate` 中决定
- 附件由接入方自己的附件系统保存，文件的类型、大小与下载权限由接入方控制；lingo 只记录引用（随工单 / 补充评论存为 jsonb），单工单含补充最多 10 个；`id` 必填且在整个工单内唯一（后台人员按 ID 勾选转出，勾选同样作用于转出前补充评论的附件），`url` 须为 http(s) 绝对地址
- 转出：配置了 `Config.FetchAttachment` 时经它读取内容上传为 Issue / 评论附件（图片在 Issue 中直接显示，单个最多 100 MB）。附件 ID 由前端传入、lingo 不校验归属，`FetchAttachment` 收到提交人 ID，接入方必须校验附件属于该用户，否则返回 `ErrNotFound` / `ErrForbidden`；读取被拒、连续 3 次临时失败、或被 Gitea 拒收（超出 `/settings/attachment` 限制或实例关闭附件）时在 Issue 中写链接并注明，失败原因只对后台人员可见；未配置时只把附件地址写进 Issue。lingo 不会自己请求附件地址（避免以服务端身份访问用户填写的地址）
- 截图由弹窗在浏览器侧完成（如截取当前页面或粘贴剪贴板图片），lingo 只接收图片文件
- 弹窗提交与问答转出走同一套工单逻辑；用户可只写自然描述，转出时由模型按统一模板整理，没有依据的必填段落写“待确认”，业务不明之处列入“待确认”段落（REQ-013）

**验收标准**：
- [ ] 弹窗按 `GET /ticket-types` 渲染类型与字段，提交带截图的 Bug 后返回工单号
- [ ] 地址不是 http(s) 绝对地址、ID 缺失或重复的附件引用被拒绝，并返回明确错误
- [ ] 用户在弹窗中只能看到本人的工单与对外回复

#### 3.2.1.2 后台确认转出（自动 / 手动开关）

**功能描述**：用户提交的工单不一定都要交给研发。后台人员（`reviewer` / `admin`）可以先确认再转出到上游 Gitea：确认无误后转出，已能答复的直接答复关闭，重复的合并到已有工单。是否需要确认由开关控制，可按项目、按工单类型分别设置。

**用户故事**：
> 作为研发负责人，我希望用户反馈先经我过目：明显是使用问题的我直接回复，真正的 Bug 再转给 AI 研发，避免无效 Issue。
>
> 作为研发负责人，我希望 Bug 自动转出、需求必须人工确认，而且随时能临时关掉自动转出。

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  A[用户提交工单] --> B{该项目 + 类型<br/>自动转出?}
  B -- 是 --> F[submitted → outbox 建 Issue]
  B -- 否 --> C[pending_triage 待确认]
  C --> D[通知后台人员]
  D --> E{后台人员处理}
  E -- 转出 --> F
  E -- 直接答复 --> G[answered，通知提交人]
  E -- 合并重复 --> H[merged，关联到已有工单]
  E -- 驳回 --> I[rejected，附原因通知提交人]
```

**业务规则**：
- **开关**：`Project.AutoForward`（按工单类型的映射，如 `{bug: true, feature: false}`）为代码中的默认值；未配置的类型默认**手动确认**
- **运行时覆盖**：`admin` 可经 `PUT /settings/auto-forward`（Go：`l.SetAutoForward(ctx, user, project, type, on)`）临时开关，存入数据库并优先于代码默认值；可恢复为代码默认值；每次修改记录操作人
- **转出时可修改**：后台人员确认时可改标题、类型、目标仓库、补充说明，并勾选哪些附件转到 Gitea（截图可能含敏感信息）；自动转出时附件全部转出
- **处理动作**：`forward`（转出）/ `answer`（直接答复并关闭，答复可入知识库）/ `merge`（合并到另一工单，提交人一并收到后者进展）/ `reject`（驳回，必须填原因）
- 待确认工单通过 `Notifier` 发出 `triage.required` 事件，由接入方通知后台人员；超过 `Config.TriageRemindAfter`（默认 24 小时，可修改）仍未处理时发出 `triage.overdue` 事件，之后每隔同样时长重复提醒，直到被处理；设为负数时关闭 lingo 的提醒，由接入方用 `GET /triage?pending_before=` 自行实现
- 处理完成（转出 / 答复 / 合并 / 驳回）时发出 `triage.resolved` 事件，带处理动作 `Action` 与操作人 `ActorID`，供接入方消除后台待办；待确认期间用户的补充走 `ticket.comment`
- 分工：何时提醒由 lingo 判断，提醒谁、经什么渠道由接入方在 `Notifier` 中决定
- 确认操作按 `User.ID` 留痕；转出的 Issue 评论中注明“由 <后台人员姓名> 确认转出”
- 需求类工单转出后仍进入需求评审（3.2.4），确认转出不等于评审通过

**接口**：

| 接口 | 说明 |
|-----|-----|
| `GET /triage` | 待确认列表（`reviewer` / `admin`），按项目、类型过滤；`pending_before=<时间>` 只返回在该时间之前进入待确认的工单；游标分页 |
| `GET /triage/summary` | 各项目待确认数与超时数，供后台红点 / 角标 |
| `POST /tickets/{id}/forward` | 转出，可带修改后的 `title`、`type`、`repo`、`note`、`attachment_ids` |
| `POST /tickets/{id}/answer` | 直接答复并关闭 |
| `POST /tickets/{id}/merge` | 合并到 `target_ticket_id` |
| `POST /tickets/{id}/reject` | 驳回，必须带 `reason` |
| `POST /tickets/{id}/reject-forwarded` | 驳回已转研发工单，必须带 `reason`（见 3.2.2.2） |
| `POST /tickets/{id}/confirm`、`POST /tickets/{id}/return` | 提交人确认完成 / 反馈还有问题（必须带 `reason`，见 REQ-014） |
| `POST /tickets/{id}/fix` | 补记修复 / 标记已上线（`reviewer` / `admin`），必须带 `status`、`basis`（见 REQ-014） |
| `GET /tickets/{id}/issue-close`、`POST /tickets/{id}/issue-close/retry` | 驳回后关闭关联 Issue 的进度、失败后重试 |
| `GET / PUT /settings/auto-forward` | 查看 / 修改自动转出开关（修改仅 `admin`） |

**验收标准**：
- [ ] `feature` 设为手动时，提交后状态为 `pending_triage`，Gitea 中不产生 Issue，后台人员收到通知
- [ ] 后台人员转出后才创建 Issue，Issue 中只包含其勾选的附件
- [ ] 直接答复、驳回后提交人收到通知，Gitea 中无 Issue
- [ ] 待确认工单超过 `TriageRemindAfter` 未处理时，`Notifier` 收到 `triage.overdue` 事件；修改该值后按新间隔提醒
- [ ] `admin` 关闭某类型的自动转出后，新提交的该类型工单立即进入待确认；恢复默认后按代码配置执行

#### 3.2.2 工单提交与 Gitea 同步

**功能描述**：用户经 Go 方法、REST 接口或 MCP 提交工单（或由问答 Agent 转出），灵工以机器人账号在项目内确定的仓库（规则见 3.2.0.3）按灵工统一工单模板（REQ-013）创建 Issue，打上作用域标签并保存 `repo + issue number` 关联；之后用户与研发经 Issue 评论往来，Gitea 侧变更经 Webhook 回流并定时对账。接口与事件明细见 [Gitea 对接调研](../architecture/gitea-integration.md)。

**用户故事**：
> 作为用户，我希望不用登录 Gitea 就能提交问题并看到处理进度。

**功能流程**：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  A[Go 方法 / REST / MCP 提交] --> B[创建工单]
  B --> C[outbox: 创建 Gitea Issue]
  C --> D[保存 Issue 关联]
  E[Gitea Webhook] --> F[验签 + 去重]
  F --> G[更新工单 / 写 ticket_events]
  G --> H[写通知 outbox]
  I[定时对账 since 游标] --> G
```

**初始化**（`Run` 启动时按仓库执行）：
- `GET /user` 缓存机器人 login；`GET /repos/{o}/{r}` 校验仓库可访问
- 补齐标签（前缀 `GiteaConfig.LabelPrefix`，默认 `lingo`）：来源标签 `lingo`；`type/consult|bug|feature`、`review/pending|approved|rejected|need-info`（exclusive 作用域标签，同组互斥）；缓存 `name → id`
- `GiteaConfig.AutoRegisterWebhook` 为真时，按 `WebhookURL` 查找或创建仓库级 Webhook（`type=gitea`、`content_type=json`、事件 `issues`、`issue_comment`、`issue_assign`、`issue_label`、`issue_milestone`、`pull_request`、`pull_request_comment`（PR 上的评论走该事件）、`release`、`create`、`status`、`workflow_run`）；否则只校验
- 启动自检（结果写日志，不阻断启动；清单见 [gitea-integration.md 12.3](../architecture/gitea-integration.md)）：
  1. `GET /version` ≥ 1.22，低于 1.25 时关闭 Actions 上线信号并告警；`GET /settings/api`、`/settings/attachment` 读取分页上限与附件限制
  2. 每个仓库可访问、`has_issues=true`、未启用外部 Issue 跟踪
  3. 机器人对每个仓库有 write 权限（`GET /collaborators/{bot}/permission`）
  4. 标签齐全（缺的补上，含固定视角标签，以默认前缀为例 `lingo/视角/使用者`、`lingo/视角/业务方`、`lingo/视角/专家`、`lingo/视角/决策者`）
  5. Webhook 存在、已启用、事件订阅完整，测试投递成功；失败时提示检查 Gitea `[security] ALLOWED_HOST_LIST`
  6. 配置了已废弃的 `Repo.Templates` 时报 warn（REQ-013 起被忽略）
  7. 配置了 `Repo.Deploy.Workflow` 时，`GET /actions/workflows` 中能找到该工作流
- 灵工对仓库设置只读；写操作仅限标签、Webhook 与 Issue 相关接口，不修改仓库属性、分支保护、协作者等，不需要管理员 token

**模板提单**：
- REQ-013 起三类工单统一使用灵工内置模板（`internal/ticket/form.go`，一处维护），弹窗表单、模型整理与 Issue 正文共用，不再读取仓库 `.gitea/ISSUE_TEMPLATE/`；`Repo.Templates` 废弃
- 段落：需求为业务场景 / 期望结果 / 验收标准；问题为业务场景 / 实际表现 / 正常结果；咨询为业务场景 / 具体疑问 / 已知情况（选填）
- 供接入仓库网页手工提单的 Gitea 表单 YAML 由同一定义导出（`lingo.GiteaIssueForms()`、`assets/gitea/ISSUE_TEMPLATE/`，测试核对一致），不另维护规则
- 需求类工单正文另含视角分层区块 `<!-- lingo:perspectives -->…<!-- /lingo:perspectives -->`，由 lingo 单向维护（见 3.2.2.1）
- 正文顺序：`### 提出人`（姓名、业务账号、岗位）→ 按类型的段落（`### <label>\n\n<value>`，必填缺失写“待确认”，选填为空不显示）→ `### 待确认`（模型列出的业务不明之处）→ 补充评论 → 视角区块 → 折叠的技术上下文（项目、`reported_version`、环境）、确认人、提出人原话 → 隐藏标记 `<!-- lingo:ticket=<id> -->`；不写手机号、邮箱（样例：`internal/worker/testdata/issue_*.golden.md`）
- `POST /issues`：标题 = 摘要（模型整理或提交人填写），`labels` 传标签 id，`assignees` 取 `Repo.Assignees`；附件建单后经 `POST /issues/{index}/assets` 上传并在正文引用
- 幂等：outbox 重试建单前按隐藏标记查重，避免重复 Issue

**评论往来**：
- 用户补充 → 机器人 `POST /issues/{index}/comments`，正文标明“来自提交人的补充”；工单处于 `need_info` 时补充后回到 `in_progress`
- 研发回复 → `issue_comment` 事件（created / edited / deleted）；`sender` 为机器人自己的事件只作确认，不再通知，防止回环
- 哪些评论转给提交人由 `GiteaConfig.ReplyMode` 决定：`marked`（默认）只转发以 `/reply` 开头、含 `<!-- lingo:public -->` 标记或经 MCP 回复工具发出的评论；`all` 转发全部非机器人评论
- 模型准入与是否对外分开（REQ-012）：同步时另按原始正文的 `/reply` / `<!-- lingo:public -->` 标记判定并保存（与 ReplyMode 无关，乱序旧版本与已删除的不覆盖）；启用 `Config.ModelContent = ModelContentMarked` 时，external 问答与自动抽取只把这些评论（及灵工本地的补充与回复）交给模型，升级前同步、未重新判定的不准入
- 是否对外在同步时判定并保存；定时对账的游标只前进，切换 ReplyMode 后旧评论不会自动重判。reviewer / admin 可用 `ResyncTicketComments`（REST `POST /tickets/{id}/comments/resync`，REQ-011）按当前 ReplyMode 重新同步单个工单主 Issue 的全部评论：处理同 Webhook，默认不通知，幂等，不因列表中缺少而推断删除
- 工单结束（`closed` / `deployed`）后锁定 Issue（`PUT /issues/{index}/lock`），重开时解锁

**工单状态**：

| 状态 | 含义 | 触发 |
|-----|-----|-----|
| `pending_triage` | 待后台确认 | 该项目 + 类型未开启自动转出（3.2.1.2） |
| `answered` | 后台直接答复，未转出 | 后台 `answer` |
| `merged` | 已合并到其他工单 | 后台 `merge` |
| `rejected` | 已驳回：未转出，或转研发后驳回（保留 Issue 关联并关闭该 Issue） | 后台 `reject`；已转研发后 `reject-forwarded`（3.2.2.2） |
| `submitted` | 已确认，Issue 待创建 | 自动转出或后台 `forward` |
| `open` | 已转研发 | Issue 创建成功 |
| `in_progress` | 已领取 / 开发中 | `issue_assign` assigned；引用本 Issue 的 PR opened |
| `need_info` | 需提交人补充 | 评审 `need_info` 或加 `review/need-info` 标签 |
| `fixed` | 已修复，待发版 | 引用本 Issue 的 PR 合并（`pull_request` closed 且 `merged=true`），记录 `fixed_pr`、`fixed_commit` |
| `released` | 修复已随版本发布 | 见 3.2.0.4 关联规则 |
| `deployed` | 已上线 | 见 3.2.0.4 上线识别 |
| `closed` | 关闭未修复（已答复 / 不修复 / 重复） | `issues` closed 且无已合并的修复 PR |
| `abnormal` | Issue 被删除或仓库不可访问 | `issues` deleted；API 返回 404（已关闭工单保持 `closed`，不转 `abnormal`） |

上线后的提交人确认（待确认 / 已确认 / 自动确认 / 退回）是独立于上表的确认状态，不新增主状态，见 REQ-014。

`issues` reopened 时回到 `in_progress`、清除已记录的修复 PR 与提交并通知提交人；`issue_milestone` milestoned 时记录计划版本与截止日期，经 `ticket.scheduled` 通知提交人。

回流处理细则（`internal/ticket`、`internal/worker`）：
- 指派、标签、里程碑、关闭 / 重开等状态类事件只是触发器：worker 先 `GET /issues/{index}` 读取当前状态再判定，返回 404 时按 Issue 已删除处理（`abnormal`）；与灵工工单无关的 Issue 直接跳过，不调用 Gitea
- PR 合并经关闭关键词自动关闭 Issue 时，`issues` closed 常先于 `pull_request` merged 到达：Issue 关闭而工单尚无修复 PR 时，等待 30 秒、且队列中没有同项目仓库更早收到的未处理 PR 合并投递（失败过的不计）后再判定；Gitea 读取 Issue 返回 404 记为 `abnormal`，之后又能读到时按当前状态恢复（之前已 `fixed` / `released` / `deployed` 的恢复原状态与确认记录，不论 Issue 是否打开；由研发重开 Issue 触发的回到 `in_progress`），避免先把工单误判为 `closed` 并通知提交人
- 只有带关闭关键词（`Fixes #N` 等）的 PR 合并才记为 `fixed`；仅提及的 PR 打开时工单进入 `in_progress`
- `need_info` 由带前缀的标签全名判定，如 `lingo/review/need-info`；标签移除后回到 `in_progress`
- 评论保存到 `ticket_comments`（内部评论 `public=false`），对外评论首次出现时发 `ticket.comment`，编辑不重复通知；机器人自己的评论跳过
- 投递与通知处理失败按 10 秒起翻倍（最长 1 小时）重试，失败 10 次后放弃（推迟处理与退出释放不计），由对账补齐；Notifier 中的 panic 按失败处理

**业务规则**：
- 工单类型：`consult`（咨询）/ `bug` / `feature`（需求），对应 Gitea 标签
- REST / MCP 请求身份由 `Authenticate` 解析
- 对 Gitea 的写操作经 outbox + worker 异步执行，可重试；Issue 创建失败不影响工单入库
- Webhook 必须校验共享密钥签名：`X-Gitea-Signature` = `hex(HMAC-SHA256(WebhookSecret, 原始请求体))`，常量时间比较；按 `X-Gitea-Event-Type` 分发
- 去重两层：`X-Gitea-Delivery` 唯一约束；Gitea 手动重投会生成新的 delivery ID、对账数据也没有 delivery ID，因此再按业务键幂等：一次性事件（Issue 创建 / 删除、评论创建 / 删除、PR 打开 / 合并、Release 发布 / 删除）用 `对象 id + 动作`，对象之后被编辑也能由对账重建同一个键；可重复事件用 `对象 id + 动作 + updated_at`，标签 / 指派 / 里程碑另加当前标签 id / 指派人 / 里程碑 id，编辑另加内容摘要；缺少 updated_at 时与 Release 更新一样只按 delivery 去重。状态类事件只是触发器，worker 以 Gitea 当前状态为准；Issue 正文中的 `lingo:ticket` 标记只在机器人创建的 Issue 上采信，且须与库中的 Issue 关联核对；push / 测试投递不进投递表，只记录仓库最近一次连通时间（实现见 `internal/webhook`）
- Webhook 只验签、去重、落库后立即返回 2xx（Gitea 默认投递超时 5 秒），业务处理交给 worker
- Gitea 投递失败不自动重试，因此定时增量对账为必需：按仓库保存 `since` 游标，拉取 `GET /issues?state=all&labels=lingo&since=` 与仓库级 `GET /issues/comments?since=`，必要时用 `GET /issues/{index}/timeline` 回放
- 机器人 token 最小 scope：`write:issue`、`read:repository`、`read:user`；自动注册 Webhook 另需 `write:repository`

**验收标准**：
- [ ] 提交工单后在指定仓库生成带类型标签的 Issue
- [ ] `Run` 启动后日志列出每个仓库的 7 项自检结果；版本过低、无权限、Webhook 不通等问题给出明确提示，且不阻断启动
- [ ] 三类工单的弹窗表单段落与 Issue 段落一致（REQ-013）；只写自然描述的工单转出后各必填段落有内容或标“待确认”
- [ ] Gitea 中评论、指派、关闭/重开、改标签、PR 合并后，工单状态与事件记录同步更新
- [ ] `marked` 模式下，研发的内部讨论不通知提交人，`/reply` 评论通知提交人；机器人自己的评论不触发通知
- [ ] 签名错误的 Webhook 被拒绝；重复投递（含手动重投）的事件只处理一次
- [ ] 关闭 Webhook 期间发生的评论与状态变化，在下次对账后补齐

**边界情况**：
| 场景 | 处理方式 |
|-----|---------|
| Gitea 不可用 | 工单正常创建，Issue 创建任务进入 outbox 重试 |
| Issue 在 Gitea 被删除 | 工单标记 `abnormal`，待定是否通知提交人 |
| Webhook 乱序到达 | 按 Issue `updated_at` 比较，旧于本地记录的事件只记 ticket_events 不改状态；有疑问时以 `GET /issues/{index}` 当前状态为准 |
| Issue 正文中的视角区块被删除或手改 | 下次补充重写时按 lingo 数据渲染：标记缺失则插在工单标记 `lingo:ticket` 之前（工单标记须是正文最后一个），标记内手改内容被覆盖 |
| outbox 重试时 Issue 其实已创建 | 按隐藏标记 `lingo:ticket=<id>` 查到后补记关联，不再新建 |
| 提出人姓名或业务账号缺失 | 不能转出：自动转出改为待确认，后台转出返回 400；已入队的建单任务不建 Issue、工单转 abnormal（REQ-013） |

#### 3.2.2.1 需求多视角补充（REQ-001）

**功能描述**：一条需求通常要靠不同身份的人一起补全：使用者说明现象和诉求，业务方说明影响范围，专家给出方案建议，决策者决定做不做、先后顺序和期限。为此在权限角色之外引入固定的**视角**（`lingo.Perspective`），由接入方在 `Authenticate` 返回的 `User.Perspective` 中提供。需求类工单（`feature`）可以由不同视角的人分别追加补充，转出前后都可以补充；Issue 正文按视角分段展示，并打上对应的视角标签；缺少必填视角时在 Issue 中标明并通知接入方。详见 [REQ-001](completed/REQ-001-需求多视角分层补充.md)。

**固定视角**：

| 视角 | 标识 | Issue 段落 | 主要补充 | 标签 |
|-----|-----|-----|-----|-----|
| 使用者 | `user` | 使用者反馈 | 现象、诉求、复现步骤 | `lingo/视角/使用者` |
| 业务方 | `business` | 业务补充 | 业务场景、影响范围、业务价值 | `lingo/视角/业务方` |
| 专家 | `expert` | 专家意见 | 专业判断、方案建议、风险与约束 | `lingo/视角/专家` |
| 决策者 | `leader` | 决策意见 | 做不做、优先级、范围取舍、期限 | `lingo/视角/决策者` |

**用户故事**：
> 作为开发者（AI 研发 Agent / reviewer），我希望打开 Issue 就能看清使用者要什么、业务方说影响多大、专家怎么建议、决策者怎么定，并知道还缺哪个视角。

**业务规则**：
- **视角与权限无关**：视角只用来给补充内容分类，不授予任何权限。`User.Perspective` 为空时按 `user` 处理，其他非法值返回参数错误。`admin` 不是视角，管理员补充时同样以自己的 `Perspective` 发言。视角集合与视角标签固定，不可配置或修改
- **只对需求类工单开放**：只有 `feature` 工单能补充；工单关闭后不能再补充。补充只能追加，不能修改或撤回；同一视角补充多次时按时间依次列出。单段内容不能为空，不超过 10000 字，本期不带附件
- **提交即首段**：提交需求时，提交内容记为提交人视角的第一段补充
- **谁能补充、谁能查看**：由 `Config.AuthorizePerspective(ctx, u, ticket, write)` 判断（Go 方法、REST、MCP 都经过它；lingo 先校验工单属于 `User.Projects` 且为需求类型）；未配置时按工单可见范围：external 只能是本人的需求，agent 只能是已转出的，reviewer / admin 为项目内全部。要让业务方、专家、决策者参与他人的需求，接入方在该回调中按自己的规则放行（3.2.0.6 的例外）。查询只返回视角补充（视角、姓名、时间、内容），不含工单其他评论、附件和提交人的 Email / ID
- **Issue 分层区块**：lingo 只维护 Issue 正文中 `<!-- lingo:perspectives -->…<!-- /lingo:perspectives -->` 之间的区块，区块外的内容不改动。每段标注视角、补充人 `User.Name`（首段为提交人姓名；为空时不写）和时间；补充内容渲染为引用块并转义行首 `#`，补充人无法伪造其他视角的标题、署名或"缺少"标注。首段的原始提交已经是 Issue 正文与首段提出人，区块中不再重复，也不显示空洞的首段（REQ-013）；没有补充且不缺视角时不写区块。区块被删掉后，下次重写时插在工单标记之前。reviewer 经 `forward_ticket` 修改标题、类型或备注转出时区块照常生成（Issue 正文始终由 lingo 生成）；用户内容中伪造的区块标记被清除
- **同步时机**：转出时把所有补充渲染进区块；转出后每次补充，经 outbox 重写区块、打视角标签，并在 Issue 下发一条评论提示（如"业务方 · 张三 补充了内容"）。多次补充同时发生时，以库中最新状态渲染
- **单向同步**：视角补充以 lingo 数据库为准，只从 lingo 写到 Issue，lingo 不从 Issue 正文读回区块内容。收到 `issues` edited 事件时不做视角相关处理，避免 lingo 自己的改动形成回环。在 Gitea 里手改区块内容，下次重写时会被覆盖
- **必填视角**：`Config` 配置默认必填视角，`Project` 可以覆盖；不配置就不检查。有缺失时，区块末尾写"缺少：xxx"，该标注随每次重写更新；转出时如果缺必填视角，发出 `ticket.perspective_missing`。本期不发"已补齐"事件
- **标签**：Issue 中出现过哪个视角，就打哪个视角标签；标签名为 `<GiteaConfig.LabelPrefix>/视角/<视角名>`（下表按默认前缀 `lingo` 书写），视角名固定不可修改，前缀与其他 lingo 标签一致；仓库中没有这些标签时，`Run` 初始化时补齐

**接口**（名称暂定，开发阶段确定）：
- Go：`l.AddPerspective(ctx, user, ticketID, content)`、`l.ListPerspectives(ctx, user, ticketID)`（按视角分组，并返回缺失的必填视角）
- REST：`POST /tickets/{id}/perspectives`、`GET /tickets/{id}/perspectives`
- MCP：`add_perspective`、`list_perspectives`

**验收标准**：
- [ ] 使用者提交需求，业务方和决策者补充后转出：Gitea Issue 中按视角分段，每段有姓名和时间，并带对应视角标签
- [ ] 转出后专家补充：Issue 区块自动更新，出现 `lingo/视角/专家` 标签，Issue 下有补充提示评论；区块外的正文不变
- [ ] 配置必填视角后，缺少决策意见的需求在 Issue 中标注"缺少：决策意见"，接入方收到 `ticket.perspective_missing`；补齐后标注消失
- [ ] 咨询 / Bug 工单、已关闭工单补充失败；`User.Projects` 之外的项目返回 404
- [ ] lingo 自己改正文触发的 Webhook 不会引起视角数据变化，也不会再次重写

#### 3.2.2.2 转研发后驳回（REQ-002）

**功能描述**：已转研发、尚未修复的工单（`submitted` / `open` / `in_progress` / `need_info` / 无修复记录的 `abnormal`）可由 reviewer / admin 驳回：工单、评论、历史保留，状态改为 `rejected`，只关闭工单关联的主 Issue。详见 [REQ-002](completed/REQ-002-转研发后驳回与迁移就绪检查.md)。

**业务规则**：
- 原因必填，作为 `ticket.status` 事件正文通知提交人；审计 `ticket.rejected`；不发 `triage.resolved`
- 关闭经 outbox（`close_issue`，幂等键按工单）异步执行；Issue 已关闭视为完成；Issue 返回 404（已删除、权限被收回、Issues 被禁用或单独拒权，无法区分）时任务 `failed`、原因可查、可人工重试；关闭前留一条驳回原因评论（只署后台人员姓名，去重，重试沿用原原因），只 `PATCH state=closed`，不改标签、不动 PR 与其他 Issue；失败原因脱敏；补充评论外发与驳回由工单锁下的发送租约仲裁（评论在途时驳回最多等 5 秒，之后 409），驳回后被拦下的评论记 `comment.withheld`（待办 #698）
- 可重试错误按 outbox 退避重试，超过上限或不可重试时任务 `failed` 并保留原因，工单仍为 `rejected`；`TicketIssueClose` 查询进度，`RetryTicketIssueClose` 仅在 `failed` 时入队新一轮
- 重复 / 并发驳回只生效一次；建单途中被驳回时，事后发现的 Issue 补记关联并关闭
- 驳回后 Gitea 侧的关闭、重开、删除、标签、指派、里程碑、对账与 PR 合并只记审计，不改变工单；驳回前已排队的补充评论、标签移除与视角同步不再写 Gitea，建单途中被驳回的不再补传附件
- 已修复（`fixed` / `released` / `deployed`，以及有修复记录的 `abnormal`）、已关闭（含 Issue 删除后仍保持 `closed` 的，以及早期版本由 `closed` 转入 `abnormal`、按状态历史识别的）与待确认工单不适用（`conflict`；待确认用 `reject`）

#### 3.2.3 信息反馈（Notifier）

**功能描述**：工单状态变化、待确认与处理、评审结论、Issue 评论、修复版本发布与上线时，灵工调用接入方实现的 `Notifier.Notify(ctx, lingo.Event)`；发邮件、站内信等渠道由接入方决定。接入方还可以主动查询（Go 方法 / REST）或按事件 ID 增量拉取变更流。

**事件类型**：

| Kind | 触发 | 典型用途 |
|-----|-----|-----|
| `ticket.created` | 工单提交 | 回执 |
| `ticket.status` | 状态变化（含 `PrevStatus`） | 通知提交人进展 |
| `ticket.comment` | 对外回复、用户补充 | 通知提交人 / 后台人员 |
| `ticket.scheduled` | Issue 排进里程碑（`Body` 为计划版本与预计日期） | 告知提交人预计版本 |
| `triage.required` | 进入待确认 | 后台待办 |
| `triage.overdue` | 待确认超时（按 `TriageRemindAfter` 重复） | 催办 |
| `triage.resolved` | 后台处理完成（`Action`：forward / answer / merge / reject） | 消除后台待办 |
| `review.decision` | 需求评审结论 | 通知提交人 |
| `ticket.released` | 修复版本已发布 | 通知提交人 |
| `ticket.deployed` | 修复版本已上线 | 通知提交人 |
| `ticket.confirm_required` | 上线后待提交人确认；自动确认到期前再发一次（`Action`：remind） | 提醒提交人“确认完成”或“还有问题” |
| `ticket.confirmed` | 确认完成（`Action`：confirm / auto） | 消除待确认提醒 |
| `ticket.perspective_added` | 需求新增一段视角补充（`Body` 为视角） | 提醒关注该需求的人 |
| `ticket.perspective_missing` | 需求转出时缺少必填视角（`Body` 为缺失视角） | 提醒相应视角的人补充 |

**Event 字段**：`ID`（全局递增，去重与排序用）、`Kind`、`At`、`ProjectKey`、`TicketID`、`TicketType`、`Title`、`Status`、`PrevStatus`、`Action`、`UserID`（提交人）、`ActorID`（触发人，系统触发为空）、`Body`、`URL`。字段足够直接使用，多数场景不必回查。

**接入方获取数据的方式**：

| 方式 | 接口 | 适用 |
|-----|-----|-----|
| 推送 | `Notifier.Notify` | 实时提醒、更新角标 |
| Go 方法 | `l.GetTicket`、`l.ListTriage`、`l.TriageSummary`、`l.ListEvents` | 接入方为 Go 进程，直接调用，不经 HTTP |
| REST | `GET /tickets/{id}`、`GET /triage`、`GET /triage/summary`、`GET /events?after=` | 接入方后台前端 |
| 变更流 | `l.ListEvents(ctx, user, afterID, limit)` / `GET /events?after=<ID>` | 把工单同步进接入方自己的库；补回漏处理的推送（P1，可在 MVP 之后提供） |

推送与变更流使用同一个 `Event.ID`：接入方平时收推送，定期按最后处理的 ID 拉变更流对账。变更流同样按 3.2.0.6 做数据隔离：`external` 只能拉到本人工单的对外事件，`triage.*` 事件只对 `reviewer` / `admin` 可见；`ticket.perspective_*` 的可见范围同其他 `ticket.*` 事件，其他视角的人是否需要收到由接入方经推送自行分发。

**业务规则**：
- 事件先写入 `events` 表（分配 `ID`）并写 `outbox`，再由 worker 投递给 `Notifier`，失败按策略重试并记录尝试次数
- 投递为至少一次（at-least-once），接入方按 `Event.ID` 去重；同一工单的事件按 `ID` 顺序投递
- 内部评论是否外发由 `GiteaConfig.ReplyMode` 决定（见 3.2.2）；状态变化（`need_info`、`fixed`、`released`、`deployed`、`closed`、重开、排期）均触发通知

**验收标准**：
- [ ] 工单状态变更后 `Notifier` 收到对应事件
- [ ] `Notify` 返回错误时按策略重试，超过上限标记失败
- [ ] 重试导致的重复投递携带相同 `Event.ID`
- [ ] 后台处理待确认工单后，`Notifier` 收到 `triage.resolved`，`Action`、`ActorID` 正确
- [ ] 按 `ListEvents` 从某个 ID 继续拉取，结果与推送的事件一致且不重不漏

#### 3.2.4 需求评审

**功能描述**：需求类工单进入评审，内部人员经 `Review` 方法或 REST 接口给出结论（`approve` 通过 / `reject` 驳回 / `need_info` 需补充）并回复，结论同步为 Gitea 评论与标签。

**用户故事**：
> 作为评审人，我希望集中查看待评审需求并给出结论，结论自动同步到 Gitea 和提交人。

**验收标准**：
- [ ] 仅 reviewer / admin 角色可评审
- [ ] 评审结论在 Gitea Issue 中生成评论并更新标签
- [ ] `need_info` 时提交人收到补充信息通知

#### 3.2.5 知识库

**功能描述**：知识库是问答 Agent 的知识来源。一期（REQ-006）：后台直接答复工单时可勾选入库、reviewer / admin 手动新建与维护，问答检索作答。二期（REQ-007）：后台评论可勾选入库；结案工单由模型抽取、用户认可的回答进入候选，经审核后生效；统计未答上的问题。版本相关问题沿用版本问答，版本说明不入知识库。

**业务规则**：
- 知识库条目按项目（`project_id`）归属，可关联到仓库；检索与维护限 `User.Projects`
- 入库须主动勾选（答复时默认不入库），入库即生效；后台人员负责把内容改写为通用问答，邮箱与手机号自动替换为占位
- 模型抽取与用户认可的条目须审核后才参与回答；入库时与已生效条目重合比例不低于 60% 的标为可能重复（只提示）
- 结案工单（Bug / 需求首次进入已发布、已上线或已关闭）每张最多抽取一次，升级到二期时已结案的不抽取
- 回答反馈：只能对本人会话的助手消息；只有知识类回答被标为有帮助才进入候选；未答上只统计知识类无命中，按项目分别记录，保留 90 天
- 检索：中文二元切词 + GIN 数组索引按重合度排序（不需要数据库扩展），关键词包含匹配兜底；`Model.Embed` 可用时后台生成向量，对前 50 条重排，按向量模型标识区分新旧向量
- 回答附知识引用；来源工单只对能查看它的调用者返回；历史引用按条目当前状态重新判断

**验收标准**：
- [ ] 结案工单自动生成问答条目并关联来源工单
- [ ] 新条目入库后，问答 Agent 能检索并引用

---

## 4. 非功能需求

### 4.1 性能需求

| 场景 | 指标 | 目标值 | 测量方法 |
|-----|-----|-------|---------|
| API 响应 | P95 延迟 | < 200ms（不含异步 Gitea 调用） | 服务端日志 |
| Webhook 处理 | 接收到工单更新 | < 1s | ticket_events 时间戳 |
| 并发能力 | QPS | 待定 | 压测 |

### 4.2 可用性需求

- 系统可用性：99.9%
- Gitea 故障时 lingo 可继续受理工单，恢复后由 outbox 补齐
- 故障恢复时间（RTO）：待定
- 数据恢复点（RPO）：待定

### 4.3 安全需求

| 类别 | 需求 | 优先级 |
|-----|-----|-------|
| 认证 | lingo 不做登录、不发令牌；请求身份由接入方 `Authenticate` 解析 | P0 |
| 授权 | 固定角色 external / agent / reviewer / admin；用户仅能访问本人会话与工单；可选 `User.Projects` 限制项目 | P0 |
| 模型安全 | 回答仅基于知识库；防提示词注入；不在回答中泄露其他用户数据 | P0 |
| 业务数据权限 | 代用户调用 Tool，灵工预校验 `User.Scopes` + 业务侧在 `Call` 内二次校验；业务数据不入知识库；`write` 需确认；审计只存摘要 | P0 |
| 数据安全 | Gitea token 与 Webhook 密钥经 `Config.Gitea` 传入 | P0 |
| 出站重定向 | 默认沿用 Go 标准库：最多跟随 10 次，跨主机时去掉 `Authorization`，但同主机、子域与 https→http 降级跳转仍携带令牌。`GiteaConfig.RejectRedirects` 为真时，所有发往 Gitea 的请求（自检、建单、评论、标签、附件、关闭 Issue、Webhook 注册与测试投递、对账、版本同步、机器人账号）收到任何 3xx（301/302/303/307/308 等）均不跟随：不向跳转目标发出请求（目标收不到令牌与请求体），返回不可重试的配置错误，outbox 任务直接失败、不退避重试；错误信息只含方法、路径、状态码与跳转类别（same-origin / subdomain / scheme-downgrade / cross-origin），不含跳转地址；不修改 `http.DefaultClient` 等全局状态 | P0 |
| 集成安全 | Webhook 验签 + 按事件去重 | P0 |
| 数据隔离 | 按 `user_id` 与 `User.Projects` 在领域层统一做访问控制，越权返回 404；store 查询强制带范围；Issue 首段只公开提出人姓名、业务账号、岗位，不写手机号邮箱（3.2.0.6） | P0 |
| 附件安全 | 文件与下载权限由接入方的附件系统负责；lingo 只存引用、校验地址格式、不主动请求用户填写的地址；转出 Gitea 前由后台人员勾选 | P0 |
| 审计日志 | 工单事件全量记录于 lingo_ticket_events（含后台确认 `triage.*` 的备注与合并目标） | P1 |

### 4.4 兼容性需求

- Go 版本：Go 1.24
- 数据库：PostgreSQL ≥ 13（变更流用 `pg_current_xact_id` / `pg_snapshot_xmin`），驱动由接入方选择
- Gitea 版本：最低 1.22（Issue 表单模板、依赖、timeline、Release、Webhook）；使用 Actions 上线信号需 1.25 及以上；不依赖仅 main 分支提供的项目看板 API
- 部署环境：由接入方决定

---

## 5. 数据需求

### 5.1 数据模型

> 表结构见 `migrations/0001_init.sql`（未发布前可修改）；不含租户字段，用户 ID 均为接入方用户 ID（文本）；迁移记录表 `lingo_schema_migrations` 保存每个迁移的 sha256，已执行的迁移被修改时 `Migrate` 报错

| 实体 | 描述 | 关键字段 |
|-----|-----|---------|
| lingo_projects | 项目，`New` 时由 `Config.Projects` 同步 | key, name, description, default_repo_id, enabled, auto_forward(jsonb：自动转出开关的运行时覆盖值) |
| lingo_repos | Gitea 仓库，归属一个项目 | project_id, owner, name, kind(frontend/backend/mobile/docs/other), enabled |
| lingo_tickets | 工单 | user_id(接入方用户 ID，文本), 提交人姓名/邮箱快照, project_id, repo_id, type(consult/bug/feature), title, body, fields, context, attachments(jsonb：附件引用与转出结果), status(见 3.2.2), gitea_issue_number, gitea_updated_at, reported_version, fixed_pr, fixed_commit, fixed_release_id, deployed_at |
| lingo_ticket_comments | 工单评论：用户补充、后台答复、研发对外回复 | ticket_id, author_id, author_name, source(user/staff/agent/gitea), body, public, attachments(jsonb), gitea_comment_id(唯一), gitea_posted_id, forwarded_at |
| lingo_ticket_events | 工单审计（含后台确认 `triage.*`） | ticket_id, actor_id, source, kind, payload |
| lingo_events | 对外事件（Notifier 推送与变更流共用） | id(递增), kind, project_id, ticket_id, user_id, actor_id, status, prev_status, action, payload, txid |
| lingo_releases | 版本记录 | repo_id, tag, name, body, prerelease, published_at, gitea_release_id, commit_sha, deployments(jsonb：环境 → 首次上线) |
| lingo_release_tickets | 版本关联工单 | release_id, ticket_id, ref(`commit` 或引用原文) |
| lingo_outbox | 异步任务：Gitea 写操作、Notifier 投递 | kind, key(幂等键), event_id, ticket_id, payload, status, attempts(租约令牌), failures, next_attempt_at, locked_until |
| lingo_webhook_deliveries | Webhook 投递（去重 + 待 worker 处理） | delivery_id(唯一), event, event_type, kind, dedup_key(唯一，业务键), repo, issue_number, from_bot, payload(bytea), parse_error, received_at, processed_at, attempts, failures, next_attempt_at, locked_until, last_error |
| lingo_repo_state | 仓库同步状态 | repo(小写 owner/name), kind(ping/issues/pulls/comments/releases/deployments), at |
| lingo_llm_usage | 模型调用用量 | kind, model, ticket_id, input, output, cached, ok, latency_ms |
| lingo_assistant_conversations | 问答会话（0003），只有创建者可见，软删除 | user_id, title, activity_seq(最近活动序号，列表排序与游标), last_active_at, turn_until(生成租约), deleted_at |
| lingo_assistant_messages | 问答消息（0003） | conversation_id, role(user/assistant), content, status(done/failed), error, reply_to, intent, outcome(统计用), citations(jsonb：引用快照) |
| lingo_settings | 连接配置（0004），每类一行，明文 | category(model/gitea), content(jsonb), version, updated_by, updated_at |
| lingo_knowledge | 知识条目（0005，0006 扩展） | project_id, repo_id, question, answer, source(manual/ticket_answer/ticket_extract/assistant_feedback/ticket_comment), source_ticket_id, source_message_id, status(active/disabled/pending/rejected), duplicate_of, cite_count, helpful_count, unhelpful_count, search_tokens(text[]), embedding(real[]), embed_model |
| lingo_assistant_feedback | 回答反馈（0006） | message_id, user_id, helpful |
| lingo_knowledge_extractions | 结案工单抽取记录（0006） | ticket_id, status(pending/done/failed/skipped), attempts, locked_until |
| lingo_knowledge_misses | 未答上的提问（0006） | projects(text[]), question, tokens(text[]), hits, first_at, last_at |
| lingo_data_requests | 业务数据工具调用审计（0007），不含结果，保留 180 天 | user_id, user_role, project_key（ToolOutput 声明）, tool, channel(assistant/mcp/api), conversation_id, arg_names, args, status(pending/ok/denied/error/unavailable/interrupted), reason, duration_ms, truncated, lease_until |
| lingo_assistant_actions | 待确认操作（0003），通用结构，每个会话最多一个 pending | conversation_id, message_id, user_id, kind(ticket_comment), payload, summary, status(pending/executed/cancelled/expired/failed), result, expires_at |

需求评审与多仓库拆单的表在对应功能实现时经新迁移加入。

### 5.2 数据采集

| 数据点 | 采集时机 | 用途 | 保留期限 |
|-------|---------|-----|---------|
| 工单事件 | 接口调用 / Webhook 到达 | 审计、状态追溯 | 待定 |
| 通知投递记录 | 每次投递尝试 | 排障、成功率统计 | 待定 |
| 问答会话 | 每次提问与回答 | 评估直接解决率、回流知识库 | 待定 |
| 用户反馈（满意/不满意） | 回答后 | 评估回答质量 | 待定 |

### 5.3 数据报表

| 报表名称 | 维度 | 指标 | 更新频率 |
|---------|-----|-----|---------|
| 工单概览 | 项目、类型、状态 | 工单数、平均处理时长 | 待定 |
| 通知投递 | 事件类型 | 成功率、重试次数 | 待定 |

### 5.4 数据库迁移约定

- 迁移 SQL 目录：`migrations/`，数据库 PostgreSQL；迁移文件经 `go:embed` 打包在库内
- 执行：由接入方在发布流程中显式调用 `lingo.Migrate(ctx, db)`，`lingo.New` 时不自动执行
- 就绪检查：`lingo.CheckMigrations(ctx, db)` 只读对比内嵌迁移与当前 schema（未执行、内容被改、缺表），不建表不改数据、不取 advisory lock（普通读锁会等待进行中的 DDL，调用方应设 ctx 超时）；未就绪返回 `Ready=false`，查询失败返回错误，二者区分，供接入方降级（如只禁用反馈入口）
- 表名写法：缺表按迁移中的 `CREATE TABLE` / `DROP TABLE` 推算（忽略注释），表名须为不带引号、不带 schema 前缀的小写标识符，不用 `ALTER TABLE … RENAME TO` 改表名（需要改名时新建表并迁移数据）；`TestMigrationTablesParsed` 校验
- 文件命名：`NNNN_<snake_case_name>.sql`，编号四位递增（现有 `0001_init.sql`），新文件取当前最大编号 + 1
- 已发布的迁移文件不得修改，结构变更一律新增文件
- 迁移须向前兼容，保证滚动发布期间新旧版本可同时运行；每个迁移需可在已有数据上执行（加列给默认值或允许 NULL，避免锁大表的操作）
- 业务表不含租户字段，时间列用 `timestamptz`
- 回滚：`/rd:release` 会为本版本迁移生成回滚 SQL，编写时保证每条变更可逆

---

## 6. 技术方案

### 6.1 系统架构

> 详见 [docs/prompt/architecture.md](../prompt/architecture.md) 与 [docs/architecture/overview.md](../architecture/overview.md)

lingo 以 Go 库形式内嵌在宿主应用（接入方业务项目）中运行：

```mermaid
%%{init: {'theme':'neutral'}}%%
flowchart LR
  subgraph Host[宿主应用（接入方业务项目）]
    Mux[接入方路由 mux] -->|/lingo/| H[l.Handler REST]
    Mux -->|/mcp| M[l.MCPHandler]
    Mux -->|/webhooks/gitea| W[l.WebhookHandler]
    Biz[业务代码] -->|Go 方法| L[lingo 实例]
    H --> L
    M --> L
    W --> L
    R[l.Run worker] --> L
    L --> X[Authenticate / Model / Notifier / Tools<br/>接入方实现]
  end
  L --> DB[(PostgreSQL<br/>接入方 *sql.DB)]
  R -->|outbox 投递 / 同步补偿| G[Gitea]
  G -->|Webhook| W
```

**库**：
- 语言/框架：Go 1.24，标准库 `net/http`；单一公开包（根包 `lingo`），其余实现在 `internal/`
- 数据库：PostgreSQL，经接入方提供的 `*sql.DB` 访问，lingo 不引入数据库驱动依赖
- 缓存：暂无
- 消息队列：不引入，使用数据库 outbox + 后台 worker（`l.Run`）
- 问答 Agent：LLM + 知识库检索（RAG），模型经 `lingo.Model` 接口由接入方提供
- MCP Server：`l.MCPHandler()`，复用 `Authenticate` 与领域服务，工具与 REST 对齐

**部署**：
- 由接入方决定：单体（Handler 与 `l.Run` 同进程）或拆分进程（`l.Run` 单独运行）
- 可扩展约定：无状态；Worker 多实例安全（`SKIP LOCKED` + advisory lock）；迁移向前兼容且不在 `New` 时自动执行（详见 [architecture.md](../prompt/architecture.md#可扩展部署约定)）
- 监控告警：待定
- 日志系统：待定

### 6.2 第三方依赖

| 服务类型 | 服务商 | 用途 | 备选方案 |
|---------|-------|-----|---------|
| 代码托管 / Issue | Gitea（自建） | 工单的事实来源，机器人账号读写 | - |
| 通知渠道 | 接入方 | 经 `Notifier` 实现邮件、站内信等 | - |
| 大模型服务 | 接入方选择 | 问答生成、追问、Issue 整理、知识抽取；经 `lingo.Model`（Chat + Embed）接入 | 接入方实现或用适配器 |
| 向量检索 | 待定（如 PostgreSQL pgvector） | 知识库语义检索 | 关键词检索 |
| MCP | MCP 协议（Streamable HTTP） | 对 AI 客户端与研发 Agent 暴露工具 | - |

### 6.3 接口设计

> Handler 内路径均为相对路径，挂载前缀由接入方决定；下表 HTTP 路径为示例挂载点

| 接口 | 方法 | 描述 |
|-----|-----|-----|
| `lingo.New(cfg)` | Go | 创建实例，同步 `Config.Projects` 入库 |
| `lingo.Migrate(ctx, db)` | Go | 执行库内 `go:embed` 的迁移 |
| `l.Ask` / `l.CreateTicket` / `l.GetTicket` / `l.ReplyTicket` / `l.Review` / `l.SearchKnowledge` / `l.ListReleases` 等 | Go | 不走 HTTP 直接调用，签名待设计 |
| `l.Run(ctx)` | Go | 后台 worker：outbox 投递、Gitea 初始化（标签、Webhook）与对账补偿、知识库生成 |
| `l.SetAutoForward(ctx, user, project, type, on)` / `l.ResetAutoForward(ctx, user, project, type)` | Go | 运行时覆盖 / 恢复自动转出开关（admin） |
| `l.CreateTicket(ctx, user, TicketInput)` | Go | 提交工单，按开关自动转出或进入待确认 |
| `l.ForwardTicket` / `l.AnswerTicket` / `l.MergeTicket` / `l.RejectTicket` | Go | 后台处理待确认工单（reviewer / admin），发出 `triage.resolved` |
| `l.AddPerspective` / `l.ListPerspectives` | Go | 需求视角补充的追加与查询（见 3.2.2.1，名称暂定） |
| `l.GetTicket` / `l.ListTriage` / `l.TriageSummary` / `l.ListEvents` | Go | 查询工单、待确认列表、待确认统计、变更流（均接收 `lingo.User` 做数据隔离） |
| 反馈与确认接口 | REST | 见 3.2.1.1、3.2.1.2、3.2.2.1（`/tickets/{id}/perspectives`、`/ticket-types`、`/tickets`、`/triage`、`/triage/summary`、`/events`、`/settings/auto-forward` 等） |
| `l.ConfirmTicket` / `l.ReturnTicket` / `l.RecordTicketFix` | Go | 提交人确认完成 / 反馈还有问题；后台补记修复或标记已上线（见 REQ-014） |
| `l.MarkDeployed(ctx, repo, tag, env)` | Go | 接入方部署完成后告知灵工某仓库版本已上线（`repo` 为 `owner/name`） |
| `l.Handler()`（示例挂载 `/lingo/`） | - | REST JSON：提问、工单、评审、知识库、版本，路径待设计 |
| `l.MCPHandler()`（示例挂载 `/mcp`） | POST/GET | MCP Server（Streamable HTTP），工具见 3.2.0.1、3.2.0.4；提问 / 工单接口支持 `project`、`repo`、`version` 参数 |
| `l.WebhookHandler()`（示例挂载 `/webhooks/gitea`） | POST | Gitea Webhook 接收，验签 + 去重 |
| 健康检查 | - | 不由 lingo 提供，由接入方在宿主应用中实现（可用 `DB.PingContext` 判断数据库就绪） |

---

## 7. 发布计划

### 7.1 版本规划

> lingo 以 Go module semver tag（`vX.Y.Z`）发布，接入方通过 `go get -u` 升级

| 版本 | 目标 | 核心功能 | 预计时间 |
|-----|-----|---------|---------|
| MVP | 跑通“问答 → 转 Issue → 回传”闭环 | 知识问答 Agent、知识库、公开 API（Go 接口 / HTTP Handler）、MCP Server、身份与固定角色、项目与对接仓库、工单与 Gitea 双向同步、Notifier 通知、`examples/server` 最小接入示例 | 待定 |
| v1.0 | 正式上线 | 需求评审、同步补偿、知识库审核、对接版本记录、业务数据请求 | 待定 |
| v1.x | 持续迭代 | 报表、回答质量评估、更多 MCP 工具 | 待定 |

### 7.2 里程碑

| 里程碑 | 计划时间 | 实际时间 | 状态 | 备注 |
|-------|---------|---------|-----|-----|
| 项目骨架搭建 | 2026-11-13 | 2026-11-13 | 已完成 | 目录、包职责、迁移草案 |
| 需求评审通过 | | | 待开始 | |
| 技术方案确定 | | | 待开始 | |
| 开发完成 | | | 待开始 | |
| 测试通过 | | | 待开始 | |
| 上线发布 | | | 待开始 | |

### 7.3 灰度策略

先在 1 个内部业务项目中集成试运行，验证同步与通知闭环后再逐步推广到其他业务项目。

---

## 8. 风险管理

### 8.1 风险识别

| 风险 | 类型 | 可能性 | 影响 | 应对措施 | 负责人 |
|-----|-----|-------|-----|---------|-------|
| Webhook 丢失或乱序导致状态不一致 | 技术 | 中 | 高 | 事件去重 + 定期同步补偿 | |
| Gitea API 限流或不可用 | 技术 | 低 | 中 | outbox 异步重试 | |
| 机器人 token 泄露 | 技术 | 低 | 高 | 由接入方经 `Config.Gitea` 传入，不入代码仓库，最小权限，定期轮换 | |
| 内部评论误外发给用户 | 业务 | 中 | 中 | 明确外发规则（待定） | |
| 知识库抽取质量差 | 技术 | 中 | 低 | 人工审核或可编辑条目 | |

### 8.2 依赖项

| 依赖项 | 类型 | 状态 | 风险 |
|-------|-----|-----|-----|
| Gitea 实例与机器人账号 | 内部 | 待确认 | 权限范围需覆盖所有项目下的仓库 |
| PostgreSQL（接入方提供 `*sql.DB`） | 内部 | 待确认 | - |
| 模型/向量服务（接入方实现 `lingo.Model`） | 内部/外部 | 待确认 | 仅影响知识库 |

### 8.3 假设与约束

**假设**：
- 研发团队以 Gitea 为日常工作平台，愿意在 Issue 中回复
- 接入方能提供稳定的用户标识（`User.ID`）

**约束**：
- Gitea 为工单事实来源，lingo 不承载研发协作
- 不引入独立消息队列，异步依赖数据库 outbox
- lingo 不引入数据库驱动依赖；迁移不在 `New` 时自动执行

---

## 9. 需求追踪

> 本章节由 `/rd:new` 和 `/rd:done` 命令自动维护，记录所有从本 PRD 派生的需求。

| 编号 | 标题 | 模块 | 状态 | 创建日期 | 完成日期 |
|-----|------|------|------|---------|---------|
| REQ-001 | 需求多视角分层补充 | 工单 | 已完成 | 2026-11-21 | 2026-11-21 |
| REQ-002 | 转研发后驳回与迁移就绪检查 | 工单 | 已完成 | 2026-11-21 | 2026-11-21 |
| REQ-003 | 知识问答 Agent：工单与版本问答 | 知识问答 | 已完成 | 2026-11-24 | 2026-11-24 |
| REQ-004 | 工单可见性回调 | 工单 | 已完成 | 2026-11-24 | 2026-11-24 |
| REQ-005 | 模型与 Gitea 配置存入数据库 | 系统配置 | 已完成 | 2026-11-24 | 2026-11-24 |
| REQ-006 | 知识库一期：后台答复入库与检索作答 | 知识问答 | 已完成 | 2026-11-24 | 2026-11-25 |
| REQ-007 | 知识库二期：工单抽取、回答反馈与审核 | 知识问答 | 已完成 | 2026-11-24 | 2026-11-25 |
| REQ-008 | 业务数据 Tool：以用户权限代查业务数据 | 知识问答 | 已完成 | 2026-11-25 | 2026-11-25 |
| REQ-009 | 知识问答图片提问 | 知识问答 | 测试中（待评审） | 2026-11-26 | 2026-11-26 |

---

## 10. 附录

### 10.1 术语表

| 术语 | 定义 |
|-----|-----|
| 接入方 | 以 Go 库方式集成 lingo 的业务项目 |
| Agent AI 智能开发团队 | 由 AI Agent 承担开发、人类工程师评审把关的研发团队 |
| 知识问答 Agent | 灵工自身：基于知识库回答提问，答不了时转为工单 |
| MCP | Model Context Protocol，AI 客户端调用外部工具的开放协议 |
| 工单（ticket） | 灵工中的咨询 / Bug / 需求记录，与一个 Gitea Issue 关联 |
| 机器人账号 | 灵工用于调用 Gitea API 的专用账号 |
| outbox | 先写库再由 worker 异步投递的任务表，保证可重试 |
| 同步补偿 | 定期比对 Gitea 与灵工的工单状态，修复不一致 |
| Notifier | 接入方实现的 `lingo.Notifier` 接口，接收工单 / 版本事件回调 |
| Tool | 接入方注册的业务数据工具（Go 函数），代用户取数 |

### 10.2 参考资料

- Gitea API 文档：https://docs.gitea.com/api
- Gitea Webhook 文档：https://docs.gitea.com/usage/webhooks

### 10.3 相关文档

| 文档 | 链接 |
|-----|-----|
| 代码仓库 | `https://github.com/zhouhao4221/lingo.git` |
| 最小接入示例 | `examples/server/main.go` |
| 架构概览 | [docs/architecture/overview.md](../architecture/overview.md) |
| 项目架构（开发规范） | [docs/prompt/architecture.md](../prompt/architecture.md) |
| 数据库草案 | [migrations/0001_init.sql](../../migrations/0001_init.sql) |
| 原型设计 | 待补充 |
| 测试用例 | 待补充 |

---

## 审批记录

| 角色 | 姓名 | 意见 | 日期 |
|-----|-----|-----|-----|
| 产品负责人 | | | |
| 技术负责人 | | | |
| 业务负责人 | | | |

---

> 下一步：完善 PRD 后，可使用 `/rd:new <标题>` 创建具体需求
