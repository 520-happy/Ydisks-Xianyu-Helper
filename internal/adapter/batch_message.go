package adapter

import (
	"context"
	"errors"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// BatchMessageRepository 将批量消息应用端口适配到数据库仓储。
type BatchMessageRepository struct {
	// store 提供非敏感归属查询和批量消息持久化能力。
	store *db.Store
}

// NewBatchMessageRepository 从聊天专用依赖创建批量消息适配器，避免组合层接触通用 Store。
func NewBatchMessageRepository(dependencies *ChatDependencies) *BatchMessageRepository {
	if dependencies == nil {
		return &BatchMessageRepository{}
	}
	return &BatchMessageRepository{store: dependencies.store}
}

// AccountOwned 判断账号是否属于指定用户，查询过程不读取或解密 Cookie。
func (repository *BatchMessageRepository) AccountOwned(ctx context.Context, userID int64, cookieID string) (bool, error) {
	if repository == nil || repository.store == nil || repository.store.Cookies == nil {
		return false, errors.New("批量消息账号仓储未初始化")
	}
	return repository.store.Cookies.ExistsOwned(ctx, userID, cookieID)
}

// Create 将应用批次与收件人转换为数据库行并在一个事务内写入。
func (repository *BatchMessageRepository) Create(ctx context.Context, batch chatapp.BatchMessage, recipients []chatapp.BatchMessageRecipient) error {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return errors.New("批量消息存储未初始化")
	}
	// dbBatch 是转换后的数据库批次行。
	dbBatch := &db.BatchMessage{
		ID: batch.ID, CookieID: batch.CookieID, Mode: batch.Mode, ItemID: batch.ItemID,
		ReceiptFilter: batch.ReceiptFilter, Message: batch.Message, DelaySeconds: batch.DelaySeconds,
		Status: batch.Status, TotalCount: batch.TotalCount, SentCount: batch.SentCount,
		FailedCount: batch.FailedCount, SkippedCount: batch.SkippedCount, ErrorMessage: batch.ErrorMessage,
		CreatedAt: batch.CreatedAt, UpdatedAt: batch.UpdatedAt, StartedAt: batch.StartedAt, FinishedAt: batch.FinishedAt,
	}
	// dbRecipients 是转换后的数据库收件人行。
	dbRecipients := make([]db.BatchMessageRecipient, 0, len(recipients))
	// recipient 是当前待转换的应用层收件人。
	for _, recipient := range recipients {
		dbRecipients = append(dbRecipients, db.BatchMessageRecipient{
			BatchID: batch.ID, BuyerID: recipient.BuyerID, ChatID: recipient.ChatID,
			BuyerName: recipient.BuyerName, Status: recipient.Status,
			ErrorMessage: recipient.ErrorMessage, SentAt: recipient.SentAt,
		})
	}
	return repository.store.BatchMessages.Create(ctx, dbBatch, dbRecipients)
}

// Get 读取批次及其收件人并转换为应用模型。
func (repository *BatchMessageRepository) Get(ctx context.Context, cookieID, batchID string) (chatapp.BatchMessage, []chatapp.BatchMessageRecipient, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return chatapp.BatchMessage{}, nil, errors.New("批量消息存储未初始化")
	}
	// row、rows、readErr 分别是数据库批次行、收件人行与读取错误。
	row, rows, readErr := repository.store.BatchMessages.Get(ctx, cookieID, batchID)
	if readErr != nil {
		if errors.Is(readErr, db.ErrBatchMessageNotFound) {
			return chatapp.BatchMessage{}, nil, chatapp.ErrBatchMessageNotFound
		}
		return chatapp.BatchMessage{}, nil, readErr
	}
	return toBatchMessageApp(row), toBatchMessageRecipientsApp(rows), nil
}

// List 读取账号最近的批次并转换为应用模型（不含收件人明细）。
func (repository *BatchMessageRepository) List(ctx context.Context, cookieID string, limit int) ([]chatapp.BatchMessage, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// rows、readErr 分别是数据库批次行与读取错误。
	rows, readErr := repository.store.BatchMessages.List(ctx, cookieID, limit)
	if readErr != nil {
		return nil, readErr
	}
	// result 保存转换后的应用模型列表。
	result := make([]chatapp.BatchMessage, 0, len(rows))
	// row 是当前待转换的数据库批次行。
	for _, row := range rows {
		result = append(result, toBatchMessageApp(row))
	}
	return result, nil
}

// MarkRunning 把批次置为 running 并记录开始时间。
func (repository *BatchMessageRepository) MarkRunning(ctx context.Context, batchID string) error {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return errors.New("批量消息存储未初始化")
	}
	// markErr 是状态推进失败原因；无行受影响表示批次已不在 pending，映射为应用层未找到错误。
	markErr := repository.store.BatchMessages.MarkRunning(ctx, batchID)
	if errors.Is(markErr, db.ErrBatchMessageNotFound) {
		return chatapp.ErrBatchMessageNotFound
	}
	return markErr
}

// UpdateCounts 更新批次的发送计数（sent/failed/skipped）。
func (repository *BatchMessageRepository) UpdateCounts(ctx context.Context, batchID string, sent, failed, skipped int) error {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return errors.New("批量消息存储未初始化")
	}
	return repository.store.BatchMessages.UpdateCounts(ctx, batchID, sent, failed, skipped)
}

// MarkFinished 把批次置为终态并记录结束时间与批次级错误信息。
func (repository *BatchMessageRepository) MarkFinished(ctx context.Context, batchID, status, errorMessage string) error {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return errors.New("批量消息存储未初始化")
	}
	return repository.store.BatchMessages.MarkFinished(ctx, batchID, status, errorMessage)
}

// UpdateRecipient 更新单个收件人的状态、错误信息与发送时间。
func (repository *BatchMessageRepository) UpdateRecipient(ctx context.Context, batchID, buyerID, status, errorMessage string, sentAt int64) error {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return errors.New("批量消息存储未初始化")
	}
	return repository.store.BatchMessages.UpdateRecipient(ctx, batchID, buyerID, status, errorMessage, sentAt)
}

// CancelPending 把批次内尚未发送的收件人全部置为 cancelled。
func (repository *BatchMessageRepository) CancelPending(ctx context.Context, batchID string) (int64, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return 0, errors.New("批量消息存储未初始化")
	}
	return repository.store.BatchMessages.CancelPending(ctx, batchID)
}

// ResolveByItem 返回购买过指定商品的去重买家（排除已取消与退款中订单）。
func (repository *BatchMessageRepository) ResolveByItem(ctx context.Context, cookieID, itemID string) ([]chatapp.BatchRecipient, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// rows、readErr 分别是数据库收件人候选与读取错误。
	rows, readErr := repository.store.BatchMessages.ResolveByItem(ctx, cookieID, itemID)
	if readErr != nil {
		return nil, readErr
	}
	return toBatchRecipientsApp(rows), nil
}

// ResolveByReceipt 按收货状态返回买家；itemID 不为空时仅统计该商品。
func (repository *BatchMessageRepository) ResolveByReceipt(ctx context.Context, cookieID, receiptFilter, itemID string) ([]chatapp.BatchRecipient, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// rows、readErr 分别是数据库收件人候选与读取错误。
	rows, readErr := repository.store.BatchMessages.ResolveByReceipt(ctx, cookieID, receiptFilter, itemID)
	if readErr != nil {
		return nil, readErr
	}
	return toBatchRecipientsApp(rows), nil
}

// ListBuyers 返回账号下全部有可见会话的买家（按最近消息倒序），供手动选择使用。
func (repository *BatchMessageRepository) ListBuyers(ctx context.Context, cookieID string) ([]chatapp.BatchRecipient, error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return nil, errors.New("批量消息存储未初始化")
	}
	// rows、readErr 分别是数据库买家候选与读取错误。
	rows, readErr := repository.store.BatchMessages.ListBuyers(ctx, cookieID)
	if readErr != nil {
		return nil, readErr
	}
	return toBatchRecipientsApp(rows), nil
}

// FindSession 查找某买家最适合发送的会话；无可见会话时 ok=false。
func (repository *BatchMessageRepository) FindSession(ctx context.Context, cookieID, buyerID, itemID string) (chatID, buyerName string, ok bool, err error) {
	if repository == nil || repository.store == nil || repository.store.BatchMessages == nil {
		return "", "", false, errors.New("批量消息存储未初始化")
	}
	return repository.store.BatchMessages.FindSession(ctx, cookieID, buyerID, itemID)
}

// toBatchMessageApp 把数据库批次行转换为应用模型。
func toBatchMessageApp(row *db.BatchMessage) chatapp.BatchMessage {
	if row == nil {
		return chatapp.BatchMessage{}
	}
	return chatapp.BatchMessage{
		ID: row.ID, CookieID: row.CookieID, Mode: row.Mode, ItemID: row.ItemID,
		ReceiptFilter: row.ReceiptFilter, Message: row.Message, DelaySeconds: row.DelaySeconds,
		Status: row.Status, TotalCount: row.TotalCount, SentCount: row.SentCount,
		FailedCount: row.FailedCount, SkippedCount: row.SkippedCount, ErrorMessage: row.ErrorMessage,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt,
	}
}

// toBatchMessageRecipientsApp 把数据库收件人行转换为应用模型。
func toBatchMessageRecipientsApp(rows []db.BatchMessageRecipient) []chatapp.BatchMessageRecipient {
	// result 保存转换后的应用模型列表。
	result := make([]chatapp.BatchMessageRecipient, 0, len(rows))
	// row 是当前待转换的数据库收件人行。
	for _, row := range rows {
		result = append(result, chatapp.BatchMessageRecipient{
			BuyerID: row.BuyerID, ChatID: row.ChatID, BuyerName: row.BuyerName,
			Status: row.Status, ErrorMessage: row.ErrorMessage, SentAt: row.SentAt,
		})
	}
	return result
}

// toBatchRecipientsApp 把数据库收件人候选转换为应用模型。
func toBatchRecipientsApp(rows []db.BatchRecipientCandidate) []chatapp.BatchRecipient {
	// result 保存转换后的应用模型列表。
	result := make([]chatapp.BatchRecipient, 0, len(rows))
	// row 是当前待转换的数据库收件人候选行。
	for _, row := range rows {
		result = append(result, chatapp.BatchRecipient{
			BuyerID: row.BuyerID, BuyerName: row.BuyerName, ChatID: row.ChatID, OrderCount: row.OrderCount,
		})
	}
	return result
}
