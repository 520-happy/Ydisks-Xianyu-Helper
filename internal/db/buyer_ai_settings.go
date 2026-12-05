package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	// BuyerAIOverrideInherit 表示买家沿用商品级与账号级 AI 启停状态。
	BuyerAIOverrideInherit = "inherit"
	// BuyerAIOverrideEnabled 表示买家强制启用 AI 回复。
	BuyerAIOverrideEnabled = "enabled"
	// BuyerAIOverrideDisabled 表示买家强制停用 AI 回复。
	BuyerAIOverrideDisabled = "disabled"
)

// BuyerAISettingsRow 保存单个账号买家的 AI 启停覆盖。
type BuyerAISettingsRow struct {
	// CookieID 是买家所属账号标识。
	CookieID string
	// BuyerID 是账号范围内的买家平台标识，与会话 buyer_id 一致。
	BuyerID string
	// Override 是 inherit、enabled 或 disabled 三态覆盖值。
	Override string
}

// BuyerAIListRow 保存买家列表中一行的展示信息与 AI 启停覆盖。
type BuyerAIListRow struct {
	// CookieID 是买家所属账号标识。
	CookieID string
	// BuyerID 是账号范围内的买家平台标识。
	BuyerID string
	// BuyerName 是买家最近一次会话里的展示昵称。
	BuyerName string
	// BuyerAvatar 是买家最近一次会话里的头像地址。
	BuyerAvatar string
	// LastMessageAt 是买家最近一次会话的最后消息毫秒时间戳。
	LastMessageAt int64
	// Override 是 inherit、enabled 或 disabled 三态覆盖值。
	Override string
}

// BuyerAISettings 提供买家级 AI 配置的独立持久化能力。
type BuyerAISettings struct {
	// DB 是仓储使用的数据库连接池。
	DB *sql.DB
	// Dialect 决定三方言 UPSERT 语法。
	Dialect Dialect
}

// Get 读取账号买家的 AI 配置；没有独立记录时返回 inherit。
func (settings *BuyerAISettings) Get(ctx context.Context, cookieID, buyerID string) (BuyerAISettingsRow, error) {
	// row 保存数据库返回值，并预置无记录时的继承语义。
	row := BuyerAISettingsRow{CookieID: cookieID, BuyerID: buyerID, Override: BuyerAIOverrideInherit}
	// queryErr 保存配置查询或扫描错误。
	queryErr := settings.DB.QueryRowContext(ctx,
		`SELECT cookie_id, buyer_id, ai_override
		 FROM buyer_ai_settings WHERE cookie_id=? AND buyer_id=?`, cookieID, buyerID).Scan(
		&row.CookieID, &row.BuyerID, &row.Override)
	if errors.Is(queryErr, sql.ErrNoRows) {
		return row, nil
	}
	if queryErr != nil {
		return BuyerAISettingsRow{}, queryErr
	}
	return row, nil
}

// List 按最近消息倒序列出账号下全部可见会话的买家，并带上各自的 AI 覆盖值。
// 同一买家有多个会话时只取最近一条；没有独立记录的买家返回 inherit。
func (settings *BuyerAISettings) List(ctx context.Context, cookieID string) ([]BuyerAIListRow, error) {
	// rows、err 保存买家列表查询结果。
	rows, err := settings.DB.QueryContext(ctx,
		`SELECT cs.buyer_id, cs.buyer_name, cs.buyer_avatar_url, cs.last_message_at,
			COALESCE(bas.ai_override, 'inherit') AS ai_override
		 FROM chat_sessions cs
		 LEFT JOIN buyer_ai_settings bas ON bas.cookie_id = cs.cookie_id AND bas.buyer_id = cs.buyer_id
		 WHERE cs.cookie_id=? AND cs.is_visible=? AND cs.user_hidden_at=0 AND cs.buyer_id<>''
		 AND cs.last_message_at = (
			SELECT MAX(cs2.last_message_at) FROM chat_sessions cs2
			WHERE cs2.cookie_id=cs.cookie_id AND cs2.buyer_id=cs.buyer_id
			AND cs2.is_visible=? AND cs2.user_hidden_at=0
		 )
		 ORDER BY cs.last_message_at DESC, cs.chat_id DESC`, cookieID, true, true)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// result 保存去重后的买家列表；同一买家时间戳相同时只保留第一行。
	var result []BuyerAIListRow
	// seen 记录已加入列表的买家标识，用于跳过时间戳相同的重复会话行。
	seen := make(map[string]struct{})
	for rows.Next() {
		// row 保存当前行扫描出的买家展示信息与覆盖值。
		var row BuyerAIListRow
		row.CookieID = cookieID
		if // scanErr 保存当前行扫描错误。
		scanErr := rows.Scan(&row.BuyerID, &row.BuyerName, &row.BuyerAvatar, &row.LastMessageAt, &row.Override); scanErr != nil {
			return nil, scanErr
		}
		// duplicated 表示该买家已有一条更新的会话行，重复行直接跳过。
		if _, duplicated := seen[row.BuyerID]; duplicated {
			continue
		}
		seen[row.BuyerID] = struct{}{}
		result = append(result, row)
	}
	return result, rows.Err()
}

// BuyerExists 判断账号下指定买家是否至少存在一条可见会话。
func (settings *BuyerAISettings) BuyerExists(ctx context.Context, cookieID, buyerID string) (bool, error) {
	// count 保存可见会话条数；大于零表示买家存在。
	var count int
	// queryErr 保存存在性查询错误。
	queryErr := settings.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM chat_sessions
		 WHERE cookie_id=? AND buyer_id=? AND is_visible=? AND user_hidden_at=0`,
		cookieID, buyerID, true).Scan(&count)
	if queryErr != nil {
		return false, queryErr
	}
	return count > 0, nil
}

// Upsert 创建或更新账号买家的 AI 配置，并在进入数据库前复核三态值。
func (settings *BuyerAISettings) Upsert(ctx context.Context, row BuyerAISettingsRow) error {
	if !validBuyerAIOverride(row.Override) {
		return fmt.Errorf("无效的买家 AI 覆盖值 %q", row.Override)
	}
	// statement 使用统一占位符，并按数据库方言生成冲突更新子句。
	statement := `INSERT INTO buyer_ai_settings (cookie_id, buyer_id, ai_override, updated_at)
		VALUES (?,?,?,CURRENT_TIMESTAMP)` + dialectUpsert(settings.Dialect, []string{"cookie_id", "buyer_id"}, map[string]string{
		"ai_override": "EXCLUDED.ai_override",
		"updated_at":  "CURRENT_TIMESTAMP",
	})
	// execErr 保存插入或更新配置时的数据库错误。
	_, execErr := settings.DB.ExecContext(ctx, statement, row.CookieID, row.BuyerID, row.Override)
	return execErr
}

// Delete 删除账号买家的独立 AI 配置，使后续读取恢复默认继承语义。
func (settings *BuyerAISettings) Delete(ctx context.Context, cookieID, buyerID string) error {
	// execErr 保存删除配置时的数据库错误；不存在记录按幂等成功处理。
	_, execErr := settings.DB.ExecContext(ctx, `DELETE FROM buyer_ai_settings WHERE cookie_id=? AND buyer_id=?`, cookieID, buyerID)
	return execErr
}

// validBuyerAIOverride 判断覆盖值是否属于持久化契约允许的三态集合。
func validBuyerAIOverride(override string) bool {
	return override == BuyerAIOverrideInherit || override == BuyerAIOverrideEnabled || override == BuyerAIOverrideDisabled
}
