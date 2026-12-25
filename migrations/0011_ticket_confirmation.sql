-- 提交人确认（待办 #1314）：工单上线后由提交人确认完成，确认状态独立于工单主状态 status（仍为 released / deployed）。
-- 只加列与一个部分索引；旧版本照常读写（不读写新列）。
ALTER TABLE lingo_tickets
    ADD COLUMN confirm_status      text NOT NULL DEFAULT '' -- 空：不需要确认（未上线，或历史已上线的工单）
        CHECK (confirm_status IN ('', 'pending', 'confirmed', 'auto_confirmed', 'returned')),
    ADD COLUMN confirm_since       timestamptz,             -- 进入待确认的时间（灵工处理上线信号的时间），自动确认由此起算
    ADD COLUMN confirm_reminded_at timestamptz,             -- 到期前提醒的时间，只提醒一次
    ADD COLUMN confirm_at          timestamptz,             -- 确认、自动确认或退回的时间
    ADD COLUMN confirm_via         text NOT NULL DEFAULT '', -- 方式：api | mcp | go（提交人操作的入口）| auto（到期自动确认）
    ADD COLUMN confirm_exempt      boolean NOT NULL DEFAULT false, -- 不发起确认：历史工单的纠正；Issue 重开后清除
    ADD COLUMN issue_reopening     boolean NOT NULL DEFAULT false; -- 提交人退回后等待 Issue 重开：期间 Issue 仍为关闭不代表工单关闭

-- 升级前已关闭、已上线的是历史工单：之后把它们补记为已修复 / 已上线时不补发确认通知（只写新列，不动 updated_at）
UPDATE lingo_tickets SET confirm_exempt = true WHERE status IN ('closed', 'deployed');

CREATE INDEX lingo_tickets_confirm_idx ON lingo_tickets (confirm_since) WHERE confirm_status = 'pending';
