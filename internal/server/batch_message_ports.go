package server

import (
	"context"

	chatapp "xianyu-go/internal/application/chat"
)

// BatchMessagePort 定义批量消息买家列表、收件人预览、创建、查询与取消能力。
type BatchMessagePort interface {
	// ListBuyers 按最近消息倒序列出账号下全部有可见会话的买家，供手动选择使用。
	ListBuyers(context.Context, int64, string) ([]chatapp.BatchRecipient, error)
	// Preview 解析收件人但不发送；超过上限时只返回前 100 名并置 Capped=true。
	Preview(context.Context, int64, string, chatapp.BatchMessageCreateInput) (chatapp.BatchPreviewResult, error)
	// Create 创建批次并启动后台发送；调用立即返回批次摘要。
	Create(context.Context, int64, string, chatapp.BatchMessageCreateInput) (chatapp.BatchMessage, error)
	// Get 返回批次及其收件人发送结果。
	Get(context.Context, int64, string, string) (chatapp.BatchMessage, error)
	// List 返回账号最近的批次（不含收件人明细）。
	List(context.Context, int64, string, int) ([]chatapp.BatchMessage, error)
	// Cancel 取消指定批次。
	Cancel(context.Context, int64, string, string) error
}

// batchMessageApplication 返回批量消息用例 Port。
func (server *Server) batchMessageApplication() BatchMessagePort {
	return server.applicationServiceSet().batchMessage
}
