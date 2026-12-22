-- +goose Up
-- 本地补丁（2026-11-28 线上已以 00070 形式应用，2026-12-16 合入上游最新版时改号为 00084（2026-12-22 合并上游 00079–00082 后再改号））：
-- ai_conversations 增加可空 message_key，卖家手动/跨端出站文本按平台消息键去重写入 AI 历史，
-- 使 AI 能看到卖家已发内容；唯一索引保证同一消息重复回显只记一次，NULL（买家与 AI 自身行）可共存。
-- 线上 Postgres 库已存在该列与索引（本地版 00070 已应用），故用 IF NOT EXISTS 幂等添加，避免重复添加失败。
ALTER TABLE ai_conversations ADD COLUMN IF NOT EXISTS message_key VARCHAR(128);
CREATE UNIQUE INDEX IF NOT EXISTS ux_ai_conversations_message_key
    ON ai_conversations(cookie_id, chat_id, message_key);
-- 线上库 goose 版本曾停在本地版 00070，上游 00070 的已删除规则清理从未执行；此处幂等补做同一清理。
DELETE FROM automation_rules
WHERE deleted_at IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM automation_runs ar
    WHERE ar.rule_id=automation_rules.id
      AND (ar.status IN ('running','needs_review') OR ar.action_started<>0
        OR (ar.status='failed' AND ar.attempt_count<3
          AND ((ar.sent_count=0 AND ar.error_message NOT LIKE '[no_retry]%')
            OR ar.error_message LIKE '[safe_retry]%')))
  );

-- +goose Down
DROP INDEX IF EXISTS ux_ai_conversations_message_key;
ALTER TABLE ai_conversations DROP COLUMN IF EXISTS message_key;
