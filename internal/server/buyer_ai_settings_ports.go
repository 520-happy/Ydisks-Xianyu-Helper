package server

import (
	"context"

	chatapp "xianyu-go/internal/application/chat"
)

// BuyerAISettingsPort 定义买家级 AI 配置列表、读取与保存能力。
type BuyerAISettingsPort interface {
	// List 按最近消息倒序列出账号下全部可见会话的买家及其 AI 覆盖值。
	List(context.Context, int64, string) ([]chatapp.BuyerAISettings, error)
	// Get 读取账号下单个买家的 AI 配置；无独立记录时返回继承账号配置。
	Get(context.Context, int64, string, string) (chatapp.BuyerAISettings, error)
	// Save 保存账号下单个买家的 AI 配置；继承时删除独立记录。
	Save(context.Context, int64, chatapp.BuyerAISettings) error
}

// buyerAISettingsApplication 返回买家级 AI 配置用例。
func (server *Server) buyerAISettingsApplication() BuyerAISettingsPort {
	return server.applicationServiceSet().buyerAISettings
}
