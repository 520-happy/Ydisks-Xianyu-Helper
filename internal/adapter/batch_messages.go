package adapter

import (
	"context"
	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// BatchRepository 将任务端口接到本地聊天与独立持久化仓储。
type BatchRepository struct {
	// BuyerAISettingsRepository 复用已有的不读取凭证的归属检查。
	*BuyerAISettingsRepository
	// BatchMessages 提供账号文档 CAS，不包含平台逻辑。
	*db.BatchMessages
}

// NewBatchRepository 在构造期装配必需依赖，不启动 worker。
func (d *ChatDependencies) NewBatchRepository() *BatchRepository {
	return &BatchRepository{d.NewBuyerAISettingsRepository(), &db.BatchMessages{DB: d.store.DB}}
}

// Candidates 返回最多五百条本地可见会话，不产生平台请求。
func (r *BatchRepository) Candidates(ctx context.Context, user int64, account string) ([]chatapp.Session, error) {
	// rows 和 err 是已有聊天仓储的最近会话查询结果。
	rows, err := r.store.Chats.ListSessions(ctx, user, account, 500)
	if err != nil {
		return nil, err
	}
	// result 保存脱离数据库模型的非敏感目标。
	result := make([]chatapp.Session, 0, len(rows))
	// row 是待转换的本地聊天会话。
	for _, row := range rows {
		result = append(result, chatapp.Session{AccountID: row.CookieID, ChatID: row.ChatID, PeerUserID: row.BuyerID, PeerName: row.BuyerName, AccountRole: row.AccountRole, BuyerUserID: row.BuyerUserID, ItemID: row.ItemID, ItemTitle: row.ItemTitle, LastMessageAt: row.LastMessageAt})
	}
	return result, nil
}

// BackgroundBatchSender 为复用发送链路上的所有 MTOP 请求增加后台低频标记。
type BackgroundBatchSender struct {
	// Service 复用现有聊天发送与不确定结果记录。
	Service *chatapp.Service
}

// SendText 仅委托一次发送，MTOP 必须经过既有账号 pacer。
func (s BackgroundBatchSender) SendText(ctx context.Context, input chatapp.OutgoingInput) (*chatapp.Message, error) {
	return s.Service.SendText(mtop.WithBackgroundPacing(ctx), input)
}
