package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// BatchMessageStatus 是批量消息批次的状态取值，与迁移 00079 的 CHECK 约束一致。
const (
	// BatchMessageStatusPending 是批次已创建、尚未开始发送。
	BatchMessageStatusPending = "pending"
	// BatchMessageStatusRunning 是批次正在后台发送中。
	BatchMessageStatusRunning = "running"
	// BatchMessageStatusCompleted 是批次全部收件人发送成功。
	BatchMessageStatusCompleted = "completed"
	// BatchMessageStatusCompletedWithFailures 是批次已结束但存在失败或跳过的收件人。
	BatchMessageStatusCompletedWithFailures = "completed_with_failures"
	// BatchMessageStatusFailed 是批次因发送端不可用或风控等原因中途失败。
	BatchMessageStatusFailed = "failed"
	// BatchMessageStatusCancelled 是批次被用户取消。
	BatchMessageStatusCancelled = "cancelled"
	// BatchMessageStatusInterrupted 是批次在运行中失去进程（重启后由读取时修复）。
	BatchMessageStatusInterrupted = "interrupted"
)

// BatchRecipientStatus 是批量消息单个收件人的状态取值，与迁移 00079 的 CHECK 约束一致。
const (
	// BatchRecipientStatusPending 是收件人尚未发送。
	BatchRecipientStatusPending = "pending"
	// BatchRecipientStatusSent 是收件人已发送成功。
	BatchRecipientStatusSent = "sent"
	// BatchRecipientStatusFailed 是收件人发送失败。
	BatchRecipientStatusFailed = "failed"
	// BatchRecipientStatusSkipped 是收件人被跳过（如无可发送的会话）。
	BatchRecipientStatusSkipped = "skipped"
	// BatchRecipientStatusCancelled 是批次取消时尚未发送的收件人。
	BatchRecipientStatusCancelled = "cancelled"
	// BatchRecipientStatusUncertain 是收件人发送结果不确定（平台未明确回执）。
	BatchRecipientStatusUncertain = "uncertain"
)

// ErrBatchMessageNotFound 是指定账号下找不到批量消息批次时的错误。
var ErrBatchMessageNotFound = errors.New("批量消息批次不存在")

// BatchMessage 是 batch_messages 表的一行。
type BatchMessage struct {
	// ID 是批次主键，形如 bm_ + 16 位十六进制随机串。
	ID string
	// CookieID 是批次所属账号。
	CookieID string
	// Mode 是收件人选择模式：item / manual / receipt。
	Mode string
	// ItemID 是按商品模式的商品 ID（可选收货筛选也用它），其余模式为空。
	ItemID string
	// ReceiptFilter 是按收货模式的筛选：received / not_received，其余模式为空。
	ReceiptFilter string
	// Message 是要群发的文本内容。
	Message string
	// DelaySeconds 是相邻两次发送之间的间隔秒数。
	DelaySeconds int
	// Status 是批次状态。
	Status string
	// TotalCount 是收件人总数。
	TotalCount int
	// SentCount 是已发送成功的收件人数。
	SentCount int
	// FailedCount 是发送失败的收件人数。
	FailedCount int
	// SkippedCount 是被跳过的收件人数。
	SkippedCount int
	// ErrorMessage 是批次级失败原因（成功或取消时为空）。
	ErrorMessage string
	// CreatedAt / UpdatedAt / StartedAt / FinishedAt 是毫秒时间戳，0 表示未发生。
	CreatedAt  int64
	UpdatedAt  int64
	StartedAt  int64
	FinishedAt int64
}

// BatchMessageRecipient 是 batch_message_recipients 表的一行。
type BatchMessageRecipient struct {
	// BatchID 是所属批次。
	BatchID string
	// BuyerID 是收件买家 ID（chat_sessions.buyer_id）。
	BuyerID string
	// ChatID 是发送目标会话 ID；为空表示该买家无可发送的会话。
	ChatID string
	// BuyerName 是收件买家昵称（快照）。
	BuyerName string
	// Status 是收件人状态。
	Status string
	// ErrorMessage 是该收件人的失败或跳过原因。
	ErrorMessage string
	// SentAt 是发送成功时的毫秒时间戳，0 表示未发送。
	SentAt    int64
	CreatedAt int64
	UpdatedAt int64
}

// BatchRecipientCandidate 是收件人解析结果：一个买家及其可发送会话。
type BatchRecipientCandidate struct {
	// BuyerID 是买家 ID。
	BuyerID string
	// BuyerName 是买家昵称（无会话时可能为空）。
	BuyerName string
	// ChatID 是可发送的会话 ID；为空表示该买家当前无可见会话，发送时跳过。
	ChatID string
	// OrderCount 是该买家符合筛选条件的订单数（手动模式为 0）。
	OrderCount int
}

// BatchMessages 是批量消息批次与收件人的仓储。
type BatchMessages struct {
	// DB 是底层数据库连接池。
	DB *sql.DB
	// Dialect 决定方言分支（本文件 SQL 在三方言通用，保留以备扩展）。
	Dialect Dialect
}

// batchMessageNow 返回当前毫秒时间戳。
func batchMessageNow() int64 { return time.Now().UnixMilli() }

// scanBatchMessage 把一行 batch_messages 扫描进 BatchMessage。
func scanBatchMessage(row interface {
	Scan(dest ...any) error
}) (*BatchMessage, error) {
	// batch 是当前扫描出的批次。
	batch := &BatchMessage{}
	// err 是扫描失败原因。
	err := row.Scan(
		&batch.ID, &batch.CookieID, &batch.Mode, &batch.ItemID, &batch.ReceiptFilter,
		&batch.Message, &batch.DelaySeconds, &batch.Status,
		&batch.TotalCount, &batch.SentCount, &batch.FailedCount, &batch.SkippedCount,
		&batch.ErrorMessage, &batch.CreatedAt, &batch.UpdatedAt, &batch.StartedAt, &batch.FinishedAt,
	)
	if err != nil {
		return nil, err
	}
	return batch, nil
}

// batchMessageColumns 是 batch_messages 的完整列清单，查询与扫描共用。
const batchMessageColumns = `id, cookie_id, mode, item_id, receipt_filter, message, delay_seconds, status,
	total_count, sent_count, failed_count, skipped_count, error_message,
	created_at, updated_at, started_at, finished_at`

// Create 在一个事务内写入批次及其收件人；批次初始状态为 pending。
func (b *BatchMessages) Create(ctx context.Context, batch *BatchMessage, recipients []BatchMessageRecipient) error {
	if b == nil || b.DB == nil {
		return errors.New("批量消息存储未初始化")
	}
	if batch == nil || batch.ID == "" || batch.CookieID == "" {
		return errors.New("批量消息批次 ID 与账号不能为空")
	}
	// now 是本次写入统一的时间戳。
	now := batchMessageNow()
	batch.CreatedAt = now
	batch.UpdatedAt = now
	batch.TotalCount = len(recipients)
	// tx 是批次与收件人原子写入的事务。
	tx, err := b.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// execErr 是批次行写入失败原因。
	_, execErr := tx.ExecContext(ctx,
		`INSERT INTO batch_messages (`+batchMessageColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		batch.ID, batch.CookieID, batch.Mode, batch.ItemID, batch.ReceiptFilter,
		batch.Message, batch.DelaySeconds, BatchMessageStatusPending,
		batch.TotalCount, 0, 0, 0, "", now, now, 0, 0)
	if execErr != nil {
		return execErr
	}
	// recipient 是当前待写入的收件人。
	for _, recipient := range recipients {
		// insertErr 是单个收件人写入失败原因。
		_, insertErr := tx.ExecContext(ctx,
			`INSERT INTO batch_message_recipients (batch_id, buyer_id, chat_id, buyer_name, status, error_message, sent_at, created_at, updated_at)
			 VALUES (?,?,?,?,'pending','',0,?,?)`,
			batch.ID, recipient.BuyerID, recipient.ChatID, recipient.BuyerName, now, now)
		if insertErr != nil {
			return insertErr
		}
	}
	// err 是批次创建事务提交失败原因。
	if err := tx.Commit(); err != nil {
		return err
	}
	batch.Status = BatchMessageStatusPending
	return nil
}

// Get 读取指定账号下的批次及其全部收件人；找不到返回 ErrBatchMessageNotFound。
func (b *BatchMessages) Get(ctx context.Context, cookieID, batchID string) (*BatchMessage, []BatchMessageRecipient, error) {
	if b == nil || b.DB == nil {
		return nil, nil, errors.New("批量消息存储未初始化")
	}
	// batch 是当前查询出的批次。
	batch, err := scanBatchMessage(b.DB.QueryRowContext(ctx,
		`SELECT `+batchMessageColumns+` FROM batch_messages WHERE id=? AND cookie_id=?`, batchID, cookieID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrBatchMessageNotFound
		}
		return nil, nil, err
	}
	// rows 是批次收件人查询结果。
	rows, err := b.DB.QueryContext(ctx,
		`SELECT batch_id, buyer_id, chat_id, buyer_name, status, error_message, sent_at, created_at, updated_at
		 FROM batch_message_recipients WHERE batch_id=? ORDER BY created_at ASC, buyer_id ASC`, batchID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	// recipients 是当前批次的全部收件人。
	recipients := make([]BatchMessageRecipient, 0)
	for rows.Next() {
		// recipient 是当前行扫描出的收件人。
		recipient := BatchMessageRecipient{}
		// scanErr 是收件人行扫描失败原因。
		if scanErr := rows.Scan(&recipient.BatchID, &recipient.BuyerID, &recipient.ChatID, &recipient.BuyerName,
			&recipient.Status, &recipient.ErrorMessage, &recipient.SentAt, &recipient.CreatedAt, &recipient.UpdatedAt); scanErr != nil {
			return nil, nil, scanErr
		}
		recipients = append(recipients, recipient)
	}
	// err 是收件人查询迭代失败原因。
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return batch, recipients, nil
}

// List 返回指定账号最近的批次（按创建时间倒序），limit<=0 时默认 20。
func (b *BatchMessages) List(ctx context.Context, cookieID string, limit int) ([]*BatchMessage, error) {
	if b == nil || b.DB == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	if limit <= 0 {
		limit = 20
	}
	// rows 是最近批次查询结果。
	rows, err := b.DB.QueryContext(ctx,
		`SELECT `+batchMessageColumns+` FROM batch_messages WHERE cookie_id=? ORDER BY created_at DESC LIMIT ?`, cookieID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// batches 是当前账号最近的批次列表。
	batches := make([]*BatchMessage, 0)
	for rows.Next() {
		// batch 是当前行扫描出的批次。
		batch, scanErr := scanBatchMessage(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		batches = append(batches, batch)
	}
	// err 是批次列表查询迭代失败原因。
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return batches, nil
}

// MarkRunning 把批次置为 running 并记录开始时间；仅当状态仍为 pending 时生效。
func (b *BatchMessages) MarkRunning(ctx context.Context, batchID string) error {
	if b == nil || b.DB == nil {
		return errors.New("批量消息存储未初始化")
	}
	// res 是状态推进结果。
	res, err := b.DB.ExecContext(ctx,
		`UPDATE batch_messages SET status=?, started_at=?, updated_at=? WHERE id=? AND status=?`,
		BatchMessageStatusRunning, batchMessageNow(), batchMessageNow(), batchID, BatchMessageStatusPending)
	if err != nil {
		return err
	}
	// affected 是本次更新影响的行数。
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrBatchMessageNotFound
	}
	return nil
}

// UpdateCounts 更新批次的发送计数（sent/failed/skipped）。
func (b *BatchMessages) UpdateCounts(ctx context.Context, batchID string, sent, failed, skipped int) error {
	if b == nil || b.DB == nil {
		return errors.New("批量消息存储未初始化")
	}
	// err 是批次状态更新执行失败原因。
	_, err := b.DB.ExecContext(ctx,
		`UPDATE batch_messages SET sent_count=?, failed_count=?, skipped_count=?, updated_at=? WHERE id=?`,
		sent, failed, skipped, batchMessageNow(), batchID)
	return err
}

// MarkFinished 把批次置为终态并记录结束时间与批次级错误信息。
func (b *BatchMessages) MarkFinished(ctx context.Context, batchID, status, errorMessage string) error {
	if b == nil || b.DB == nil {
		return errors.New("批量消息存储未初始化")
	}
	// err 是批次计数更新执行失败原因。
	_, err := b.DB.ExecContext(ctx,
		`UPDATE batch_messages SET status=?, error_message=?, finished_at=?, updated_at=? WHERE id=?`,
		status, errorMessage, batchMessageNow(), batchMessageNow(), batchID)
	return err
}

// UpdateRecipient 更新单个收件人的状态、错误信息与发送时间。
func (b *BatchMessages) UpdateRecipient(ctx context.Context, batchID, buyerID, status, errorMessage string, sentAt int64) error {
	if b == nil || b.DB == nil {
		return errors.New("批量消息存储未初始化")
	}
	// err 是收件人状态更新执行失败原因。
	_, err := b.DB.ExecContext(ctx,
		`UPDATE batch_message_recipients SET status=?, error_message=?, sent_at=?, updated_at=? WHERE batch_id=? AND buyer_id=?`,
		status, errorMessage, sentAt, batchMessageNow(), batchID, buyerID)
	return err
}

// CancelPending 把批次内尚未发送的收件人全部置为 cancelled；返回受影响行数。
func (b *BatchMessages) CancelPending(ctx context.Context, batchID string) (int64, error) {
	if b == nil || b.DB == nil {
		return 0, errors.New("批量消息存储未初始化")
	}
	// res 是取消待发送收件人的结果。
	res, err := b.DB.ExecContext(ctx,
		`UPDATE batch_message_recipients SET status=?, updated_at=? WHERE batch_id=? AND status=?`,
		BatchRecipientStatusCancelled, batchMessageNow(), batchID, BatchRecipientStatusPending)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FindSession 查找某买家最适合发送的会话：优先匹配指定商品的最新可见会话，
// 其次取该买家最新可见会话；都没有返回 ok=false。买家昵称取自会话快照。
func (b *BatchMessages) FindSession(ctx context.Context, cookieID, buyerID, itemID string) (chatID, buyerName string, ok bool, err error) {
	if b == nil || b.DB == nil {
		return "", "", false, errors.New("批量消息存储未初始化")
	}
	if itemID != "" {
		// chatID、buyerName 是商品匹配会话的查询结果。
		chatID, buyerName, ok, err = b.findSessionByItem(ctx, cookieID, buyerID, itemID)
		if err != nil {
			return "", "", false, err
		}
		if ok {
			return chatID, buyerName, true, nil
		}
	}
	// row 是买家最新可见会话的查询行。
	row := b.DB.QueryRowContext(ctx,
		`SELECT chat_id, COALESCE(buyer_name,'') FROM chat_sessions
		 WHERE cookie_id=? AND buyer_id=? AND is_visible=?
		 ORDER BY last_message_at DESC, chat_id DESC LIMIT 1`, cookieID, buyerID, true)
	// scanErr 是会话查询失败原因；无行表示该买家无可见会话。
	scanErr := row.Scan(&chatID, &buyerName)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return "", "", false, nil
		}
		return "", "", false, scanErr
	}
	return chatID, buyerName, true, nil
}

// findSessionByItem 查找某买家在指定商品上的最新可见会话。
func (b *BatchMessages) findSessionByItem(ctx context.Context, cookieID, buyerID, itemID string) (chatID, buyerName string, ok bool, err error) {
	// row 是商品匹配会话的查询行。
	row := b.DB.QueryRowContext(ctx,
		`SELECT chat_id, COALESCE(buyer_name,'') FROM chat_sessions
		 WHERE cookie_id=? AND buyer_id=? AND item_id=? AND is_visible=?
		 ORDER BY last_message_at DESC, chat_id DESC LIMIT 1`, cookieID, buyerID, itemID, true)
	// scanErr 是会话查询失败原因；无行表示该商品上无会话。
	scanErr := row.Scan(&chatID, &buyerName)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return "", "", false, nil
		}
		return "", "", false, scanErr
	}
	return chatID, buyerName, true, nil
}

// ListBuyers 返回某账号下全部有可见会话的买家（按最近消息倒序），供手动选择使用。
func (b *BatchMessages) ListBuyers(ctx context.Context, cookieID string) ([]BatchRecipientCandidate, error) {
	if b == nil || b.DB == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// rows 是买家会话查询结果（每买家取最新会话，Go 侧按买家去重）。
	rows, err := b.DB.QueryContext(ctx,
		`SELECT buyer_id, COALESCE(buyer_name,''), chat_id, last_message_at FROM chat_sessions
		 WHERE cookie_id=? AND is_visible=? AND buyer_id<>'' ORDER BY last_message_at DESC, chat_id DESC`, cookieID, true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// buyers 是去重后的买家列表。
	buyers := make([]BatchRecipientCandidate, 0)
	// seen 是已出现的买家 ID 集合（查询已按时间倒序，首条即最新会话）。
	seen := make(map[string]struct{})
	for rows.Next() {
		// buyerID、buyerName、chatID、lastMessageAt 是当前行扫描出的会话字段。
		var (
			buyerID, buyerName, chatID string
			lastMessageAt              int64
		)
		// scanErr 是买家会话行扫描失败原因。
		if scanErr := rows.Scan(&buyerID, &buyerName, &chatID, &lastMessageAt); scanErr != nil {
			return nil, scanErr
		}
		// dup 表示该买家已在列表中出现过（同买家多会话去重）。
		if _, dup := seen[buyerID]; dup {
			continue
		}
		seen[buyerID] = struct{}{}
		buyers = append(buyers, BatchRecipientCandidate{BuyerID: buyerID, BuyerName: buyerName, ChatID: chatID})
	}
	// err 是买家列表查询迭代失败原因。
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buyers, nil
}

// ResolveByItem 返回购买过指定商品的去重买家：排除已取消与退款中的订单，
// 每个买家附带最适合发送的会话（优先该商品会话，否则最新会话，无会话则 ChatID 为空）。
func (b *BatchMessages) ResolveByItem(ctx context.Context, cookieID, itemID string) ([]BatchRecipientCandidate, error) {
	// excluded 是已取消与退款中订单的全部原始状态取值（规范状态展开，见 normalizedStatusCandidates）。
	excluded := append(normalizedStatusCandidates("cancelled"), normalizedStatusCandidates("refunding")...)
	// buyers 是去重后的买家 ID 与订单数。
	buyers, err := b.resolveBuyersFromOrders(ctx, cookieID,
		`o.item_id=? AND o.order_status NOT IN (`+placeholders(len(excluded))+`)`, append([]any{itemID}, toAnySlice(excluded)...))
	if err != nil {
		return nil, err
	}
	return b.attachSessions(ctx, cookieID, buyers, itemID)
}

// ResolveByReceipt 按收货状态返回买家：
//   - received（已收货）：有至少一笔已完成订单、且无任何进行中订单的买家；
//   - not_received（未收货）：有至少一笔进行中订单（已付款/待发货/已发货）的买家。
//
// 进行中订单使用规范状态 paid / pending_ship / shipped 的全部原始取值
// （paid、pending_ship、pending_delivery、2、shipped、3）；已完成订单使用
// completed 的全部原始取值（completed、4、11）。itemID 不为空时仅统计该商品。
func (b *BatchMessages) ResolveByReceipt(ctx context.Context, cookieID, receiptFilter, itemID string) ([]BatchRecipientCandidate, error) {
	// active 是进行中订单的全部原始状态取值。
	active := append(normalizedStatusCandidates("pending_ship"), normalizedStatusCandidates("shipped")...)
	// completed 是已完成订单的全部原始状态取值。
	completed := normalizedStatusCandidates("completed")
	// outerItemFilter 是外层查询的可选商品过滤；内层 NOT EXISTS 用 itemFilterSQL（别名 o2）。
	outerItemFilter, outerItemArgs := "", []any(nil)
	if itemID != "" {
		outerItemFilter = " AND o.item_id=?"
		outerItemArgs = []any{itemID}
	}
	switch receiptFilter {
	case "received":
		// buyers 是已完成且无进行中订单的买家。
		buyers, err := b.resolveBuyersFromOrders(ctx, cookieID,
			`o.order_status IN (`+placeholders(len(completed))+`)`+outerItemFilter+`
			 AND NOT EXISTS (SELECT 1 FROM orders o2 WHERE o2.cookie_id=o.cookie_id AND o2.buyer_id=o.buyer_id AND o2.deleted_at IS NULL`+itemFilterSQL(itemID)+` AND o2.order_status IN (`+placeholders(len(active))+`))`,
			append(append(append([]any{}, toAnySlice(completed)...), outerItemArgs...), append(itemFilterArgs(itemID), toAnySlice(active)...)...))
		if err != nil {
			return nil, err
		}
		return b.attachSessions(ctx, cookieID, buyers, itemID)
	case "not_received":
		// buyers 是至少有一笔进行中订单的买家。
		buyers, err := b.resolveBuyersFromOrders(ctx, cookieID,
			`o.order_status IN (`+placeholders(len(active))+`)`+outerItemFilter,
			append(toAnySlice(active), outerItemArgs...))
		if err != nil {
			return nil, err
		}
		return b.attachSessions(ctx, cookieID, buyers, itemID)
	default:
		return nil, fmt.Errorf("未知的收货筛选：%s", receiptFilter)
	}
}

// resolveBuyersFromOrders 按给定订单条件返回去重买家 ID 与订单数。
// where 是 orders 别名 o 上的附加条件（不含 cookie 与删除标记）；args 是其参数。
func (b *BatchMessages) resolveBuyersFromOrders(ctx context.Context, cookieID, where string, args []any) ([]BatchRecipientCandidate, error) {
	if b == nil || b.DB == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// fullArgs 是完整参数：账号在前，附加条件参数在后。
	fullArgs := append([]any{cookieID}, args...)
	// rows 是去重买家查询结果。
	rows, err := b.DB.QueryContext(ctx,
		`SELECT o.buyer_id, COUNT(*) FROM orders o WHERE o.cookie_id=? AND o.deleted_at IS NULL AND o.buyer_id<>'' AND `+where+` GROUP BY o.buyer_id ORDER BY o.buyer_id ASC`,
		fullArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// buyers 是去重后的买家列表。
	buyers := make([]BatchRecipientCandidate, 0)
	for rows.Next() {
		// candidate 是当前行扫描出的买家。
		candidate := BatchRecipientCandidate{}
		// scanErr 是买家订单计数行扫描失败原因。
		if scanErr := rows.Scan(&candidate.BuyerID, &candidate.OrderCount); scanErr != nil {
			return nil, scanErr
		}
		buyers = append(buyers, candidate)
	}
	// err 是订单解析查询迭代失败原因。
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buyers, nil
}

// attachSessions 为每个买家查找最适合发送的会话并补全昵称。
func (b *BatchMessages) attachSessions(ctx context.Context, cookieID string, buyers []BatchRecipientCandidate, itemID string) ([]BatchRecipientCandidate, error) {
	// i 是当前待补全会话的买家下标。
	for i := range buyers {
		// chatID、buyerName 是当前买家的会话查找结果。
		chatID, buyerName, ok, err := b.FindSession(ctx, cookieID, buyers[i].BuyerID, itemID)
		if err != nil {
			return nil, err
		}
		if ok {
			buyers[i].ChatID = chatID
			buyers[i].BuyerName = buyerName
		}
	}
	return buyers, nil
}

// itemFilterSQL 返回可选的商品过滤 SQL 片段（为空时返回空串）。
func itemFilterSQL(itemID string) string {
	if itemID == "" {
		return ""
	}
	return " AND o2.item_id=?"
}

// itemFilterArgs 返回可选商品过滤的参数。
func itemFilterArgs(itemID string) []any {
	if itemID == "" {
		return nil
	}
	return []any{itemID}
}

// placeholders 返回 n 个 SQL 占位符（?, ?, ...）。
func placeholders(n int) string {
	// parts 是占位符列表。
	parts := make([]string, 0, n)
	// i 是当前待生成的占位符下标。
	for i := 0; i < n; i++ {
		parts = append(parts, "?")
	}
	return strings.Join(parts, ",")
}

// toAnySlice 把字符串列表转为 any 参数列表。
func toAnySlice(values []string) []any {
	// args 是转换后的参数列表。
	args := make([]any, 0, len(values))
	// value 是当前待转换为查询参数的原始值。
	for _, value := range values {
		args = append(args, value)
	}
	return args
}

// deleteBatchMessagesTx 在删除账号的事务内清理其批量消息收件人与批次。
// 必须先显式删除收件人：MySQL 由 SQL 层处理外键时（上游缺陷 #121367），从账号级联到批次的删除
// 只会清理第一个批次的收件人，其余成为孤儿并继续引用已删批次。先删收件人，再删批次。
func deleteBatchMessagesTx(ctx context.Context, tx *sql.Tx, cookieID string) error {
	// err 保存删除批量消息收件人的错误。
	if _, err := tx.ExecContext(ctx, `DELETE FROM batch_message_recipients WHERE batch_id IN (SELECT id FROM batch_messages WHERE cookie_id=?)`, cookieID); err != nil {
		return err
	}
	// err 保存删除批量消息批次的错误。
	if _, err := tx.ExecContext(ctx, `DELETE FROM batch_messages WHERE cookie_id=?`, cookieID); err != nil {
		return err
	}
	return nil
}
