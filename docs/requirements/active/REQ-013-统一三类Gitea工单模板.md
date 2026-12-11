# REQ-013: 统一三类 Gitea 工单模板与公开原始提出人

## 元信息

| 属性 | 值 |
|-----|-----|
| 编号 | REQ-013 |
| 类型 | 后端 |
| 状态 | 测试中 |
| 模块 | 工单 |
| 优先级 | P1 |
| 创建日期 | 2026-12-11 |
| 负责人 | - |
| branch | loomix/todo-1040 |
| issue | 待办 #1040（统一三类 Gitea 工单模板，HCS / GPCM 据此适配） |
| 基线 | v0.12.0 = fd6b2e4 |
| 目标版本 | v0.13.0（合并 PR #58 后打标签发布；不部署） |
| 完成日期 | - |

## 生命周期

- [x] 草稿（编写中）
- [x] 待评审
- [x] 评审通过（需求方经待办 #1040 交代下达；未走 AI 预审）
- [x] 开发中
- [x] 测试中（评审第 1 轮修改后：单测、`tests/` 集成测试全量与构建本地通过；PR #58 Codex 评审 P2（未整理工单公开的原始描述未隐去联系方式）已修复，
  待独立复审；HCS / GPCM 联调未进行）
- [ ] 已完成

---

## 一、需求描述

### 1.1 背景

此前三类工单（咨询 / Bug / 需求）的弹窗表单与 Issue 正文取自各仓库自己的 Issue 模板（`Repo.Templates` 或模板标签匹配），没有模板时用
“描述”结构。各仓库模板不一致，研发拿到的 Issue 结构各异；Issue 中也不写提出人（PRD 3.2.0.6 原规则），研发不知道该找谁确认业务。

本需求由灵工维护**一处权威模板**，同时用于弹窗表单（`TicketTypes`）、模型整理与最终 Issue；Issue 首段公开原始提出人，便于研发直接与业务对接。

### 1.2 范围与边界

- **本期包含**：内置统一模板；Issue 首段公开提出人（姓名、业务账号、岗位）与可转出条件；按类型的业务段落、待确认、空洞视角隐藏、折叠段；
  `User.Account` / `User.Position`；迁移 0010；模型整理提示词；`Repo.Templates` 废弃；单测、集成测试、golden 样例与文档
- **本期不做**：
  - 修改 HCS / GPCM（由其按第四节契约适配）
  - 改动已建 Issue 的正文（只影响新建 Issue）

---

## 二、功能清单

- [x] **权威模板** `internal/ticket/form.go`（`ticket.FormFor`）：

  | 类型 | 段落（字段 ID） |
  |-----|-----|
  | 需求 `feature` | 业务场景 `scene`、期望结果 `expected`、验收标准 `acceptance` |
  | 问题 `bug` | 业务场景 `scene`、实际表现 `actual`、正常结果 `normal` |
  | 咨询 `consult` | 业务场景 `scene`、具体疑问 `question`、已知情况 `known`（选填） |

- [x] **表单**：`TicketTypes` / `GET /ticket-types` / MCP `list_ticket_types` 直接返回上表（`kind` 均为 `textarea`，`template` 为“需求 / 问题 / 咨询”），
  不再读取仓库 Issue 模板；`required` 表示 Issue 中必有该段，提交时不强制
- [x] **提出人**：`User.Account`（业务账号）、`User.Position`（岗位）由 `Authenticate` 提供，提交工单时与 `Name`、`Role` 一起快照（迁移 0010）
- [x] **联系方式**（评审第 1 轮 B2）：手机号识别容忍空格、`-`、`.`、括号分组与全角数字，打码（`138****8000`）也算，号码前后须不是数字
  （工号 `EMP2019138001380001` 不算；`u_17712345678_x` 含完整手机号，算）；只用于判定与隐去，不改用户原文。含联系方式的业务账号**不落库**
  （存为空，工单不能转出，审计 `ticket.created` 记 `submitter_account_contact`），岗位含联系方式时整项丢弃；公开段落与待确认事项中的手机号、
  邮箱替换为“[联系方式已隐去]”；段落都没有内容时公开显示的“原始描述”同样隐去，隐去了内容时原文另折叠在“提出人原话”中
  （PR #58 Codex 评审），原话折叠段保持原样。external 查看非本人（`TicketAudience` 同事）的工单时不返回 `user_account`、`user_position`
- [x] **旧单补录**（评审第 1 轮 B3）：升级前提交（或提交时接入方尚未提供 `Account`）且还没有 Issue 的工单，原提交人本人（`UserID` 相同）
  之后查看（`GetTicket`）或补充评论时，用本次 `Authenticate` 的结果补上业务账号、岗位与为空的角色（同样做联系方式校验，只补空值，
  审计 `submitter.backfilled`）；补上后后台即可转出（`abnormal` 的可再次转出）
- [x] **可转出条件**：姓名与业务账号缺一、任一含手机号或邮箱、或由 `agent`（机器人）角色提交的工单不能转出：
  - 自动转出开启时改为待确认（审计 `ticket.created` 记 `submitter_incomplete`）
  - `ForwardTicket` 返回 `ErrInvalidInput`（REST 400），错误说明缺什么；工单仍可答复、合并、驳回
  - 已入队的建单任务（如升级前入队）在 worker 兜底：不建 Issue，工单转 `abnormal` 并记原因
- [x] **Issue 结构**（`worker.IssueBody`）：
  1. `### 提出人`：姓名、业务账号、岗位（缺失写“未登记”）；不写手机号、邮箱、用户 ID；不以机器人或确认人代替
  2. 按类型的业务段落：必填段落没有内容写“待确认”，选填段落为空不显示；模型列出的待确认事项单列 `### 待确认`；
     各段都没有内容（未配置模型或整理失败）时公开显示 `### 原始描述`；模板外的字段 ID（旧弹窗）原样附上
  3. 建单前的补充评论；需求视角区块只含实际补充（首段“原始提交见正文”不再显示，没有补充也不缺视角时不写区块）
  4. 折叠（`<details>`）：技术上下文（项目、版本、提交环境，去掉手机号与邮箱）、确认人（确认转出的后台人员与转出说明，自动转出无此段）、提出人原话
  5. 附件段落与工单隐藏标记
- [x] **模型整理**：提示词按统一模板把自然描述整理到段落，禁止编造，没有依据的段落不输出（Issue 中写“待确认”），业务不明列入 `pending`（最多 5 条）；
  只补提交人没填的段落；提出人原话不改；标题不再加仓库模板前缀
- [x] **废弃**：`Repo.Templates` 被忽略（`SelfCheck` 配置了时报 warn），下个主版本删除
- [x] **Gitea 表单 YAML**（增补）：`lingo.GiteaIssueForms()` 由同一处定义（`internal/ticket/form.go` + `giteaform.go`）导出三份表单，
  仓库中的 `assets/gitea/ISSUE_TEMPLATE/lingo_{consult,bug,feature}.yaml` 即其输出（`TestGiteaIssueFormsMatchAssets` 逐字节核对，
  `-update-forms` 重新生成）。首段“提出人”为预填多行文本（`- 姓名：` / `- 业务账号：` / `- 岗位：未登记`，与 Issue 首段同一格式），
  其后段落、说明、占位与必填同 `TicketTypes`。与灵工转出的差异：Gitea 不能校验姓名与业务账号都已填写；选填段落未填时写 `_No response_`；
  没有折叠段与工单标记（灵工不关联这类 Issue）；不带标签（类型标签前缀可配置，由仓库自行添加）

---

## 三、转出路径与身份来源核对

| 路径 | 入口 | 身份来源 | 处理 |
|-----|-----|-----|-----|
| 提交时自动转出 | `CreateTicket` ← REST `POST /tickets`、MCP `create_ticket`、Go | `Authenticate` 返回的 `lingo.User`（`principal` 转换），提交时快照 | 不完整则改为待确认，不入队 |
| 后台确认转出 | `ForwardTicket` ← REST `POST /tickets/{id}/forward`、Go | 同上（工单快照）；确认人只进折叠段 | 不完整返回 `ErrInvalidInput` |
| 建单失败后再次转出 | `ForwardTicket`（`abnormal` 且无 Issue） | 同上 | 同上 |
| 建单任务执行 | worker `create_issue`（outbox，含重试、查重） | 读库中工单快照 | 不完整：不建单，`abnormal` |

- 身份**只**取自接入方 `Authenticate` 的结果：请求正文（`TicketInput`、`fields`、`context`）、模型输出都不能提供或改写提出人
- 问答 Agent 不直接建单（经 `create_ticket` 等同一入口）；合并、答复、驳回不建 Issue；补充评论、视角补充只改已有 Issue

---

## 四、对接契约（HCS / GPCM 适配依据）

**版本**：`github.com/zhouhao4221/lingo` v0.13.0（`go get github.com/zhouhao4221/lingo@v0.13.0`）；**需先执行迁移 0010**（`lingo.Migrate`）。

1. **Authenticate**：返回的 `lingo.User` 补充 `Account`（业务系统账号，如登录名 / 工号）与 `Position`（岗位），取自服务端用户档案；`Name` 必须是真实姓名。
   不要填手机号、邮箱。**业务系统用手机号登录时，`Account` 应填工号或登录别名，不能填手机号，打码的手机号也不行**——含手机号或邮箱的账号不保存，工单不能转出。机器人 / 服务账号映射为 `RoleAgent`，其提交的工单不会转出。
2. **弹窗**：按 `GET /ticket-types` 渲染多行文本段落；允许用户只写 `content`（自然描述），不因 `required` 拦截提交。字段 ID：
   `scene`、`expected`、`acceptance`、`actual`、`normal`、`question`、`known`。
3. **工单返回**：`Ticket` 新增 `user_account`、`user_position`（提交时快照）。后台转出返回 400 且错误含 `submitter identity incomplete` 时，
   提示“提出人姓名或业务账号缺失，不能转出”，改为答复或驳回。
4. **仓库模板**：可删除 `Repo.Templates` 配置（已忽略）。需要在 Gitea 网页手工提单时，把 `assets/gitea/ISSUE_TEMPLATE/` 下三份 YAML
   （或 `lingo.GiteaIssueForms()` 的输出）放进业务仓库默认分支的 `.gitea/ISSUE_TEMPLATE/`；升级灵工后同样覆盖更新，不要手改。

示例：Issue 正文样例见 `internal/worker/testdata/issue_{feature,bug,consult}.golden.md`；接入示例见 `examples/server/main.go` 的 `authenticate`。

**升级前统计受影响旧单**（只读）：

```sql
SELECT status, count(*) FROM lingo_tickets
WHERE user_account = '' AND gitea_issue_number IS NULL AND status IN ('pending_triage','submitted','abnormal')
GROUP BY status;
```

迁移 0010 之前 `user_account` 列不存在，升级前用 `WHERE gitea_issue_number IS NULL AND status IN (...)` 统计（升级前全部视为没有业务账号）。
这些工单在原提交人下次查看或补充时自动补录；`submitted` 的建单任务若在补录前执行，工单转为 `abnormal`，补录后由后台再次转出。

**MCP**：`list_ticket_types`、`create_ticket` 的描述与 `create_ticket` 的 `content` / `fields` 参数说明有意修改（参数结构不变），
回归基线见 `tests/testdata/mcp_tools_v0.13.0_changed.json`。

**验证方式**：
- 单测：`go test ./...`（含 `TestIssueBodyUndraftedRedactsContact`、`TestHasContact`、`TestCreateDropsContactAccount`、`TestRefreshSubmitter`、`TestGiteaIssueFormsMatchAssets`、`TestGiteaIssueFormsAlignWithTicketTypes`、`TestIssueBodyGolden`、`TestIssueBodyLayout`、`TestCreateAndForwardRequireSubmitter`、`TestIssueSubmitter`）
- 集成：`cd tests && LINGO_TEST_DATABASE_URL=postgres://... go test -count=1 ./...`（含 `TestAudienceHidesSubmitterAccount`、MCP 回归 `TestDataToolMCPRegression`）
- 联调：以带 `Account` / `Position` 的用户提交一条需求并转出，核对 Issue 首段与 golden 样例结构一致；以缺 `Account` 的用户提交，确认进入待确认且转出返回 400

---

## 五、数据变更

迁移 `0010_ticket_submitter.sql`：`lingo_tickets` 新增 `user_account`、`user_position`、`user_role`（`text NOT NULL DEFAULT ''`），不回填。

## 六、兼容性

- 公开 API 只增不删：新增 `User.Account` / `Position`、`Ticket.UserAccount` / `UserPosition`；`Repo.Templates` 标为 Deprecated（保留字段，忽略）
- **行为变化**：MCP `list_ticket_types` / `create_ticket` 描述文案；Issue 正文结构、标题不再带仓库模板前缀、`TicketTypes` 字段来源；未提供 `Account` 的接入方升级后工单不再自动转出、也不能手动转出
- PRD 3.2.0.6“对 Gitea 脱敏”规则改为：Issue 首段公开提出人姓名、业务账号、岗位，仍不写手机号、邮箱与用户 ID
