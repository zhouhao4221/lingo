-- 工单原始提出人快照（待办 #1040）：转出的 Gitea Issue 首段公开展示提出人姓名、业务账号与岗位，取自提交时接入方
-- Authenticate 返回的 lingo.User（Account / Position / Role），与已有的 user_name 快照一样只在提交时写入。
-- 只加带默认值的列，不回填、不改写已有行：升级前的工单业务账号为空，不能再转出（只能答复或驳回）；旧版本照常读写。
ALTER TABLE lingo_tickets
    ADD COLUMN user_account  text NOT NULL DEFAULT '', -- 业务系统账号，Issue 首段公开
    ADD COLUMN user_position text NOT NULL DEFAULT '', -- 岗位，Issue 首段公开，缺失写“未登记”
    ADD COLUMN user_role     text NOT NULL DEFAULT ''; -- 提交时的固定角色；agent（机器人服务账号）提交的工单不能转出
