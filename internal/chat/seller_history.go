package chat

import (
	"context"
	"log/slog"
	"strings"

	"xianyu-go/internal/db"
)

// mirrorSellerMessageToAIHistory 把首次落库的卖家方向文本消息镜像进 AI 对话历史（本地补丁，2026-11-28 线上验证）。
// 仅处理 outgoing 文本且正文非空的消息；sent-/local- 前缀是本程序发送的本地待发送键，
// 其平台回显另有 PNM 键，在此排除可避免同一条自动化/AI/面板消息以本地键与平台键各记一次。
// 镜像失败只记警告日志，绝不阻断聊天消息本身的落库与广播。
func (r storeRepository) mirrorSellerMessageToAIHistory(ctx context.Context, session db.ChatSession, message db.ChatMessage) {
	if r.store == nil || r.store.AIReply == nil {
		return
	}
	// content 是去除首尾空白后的消息正文，空正文不进入 AI 历史。
	content := strings.TrimSpace(message.Content)
	if message.Direction != "outgoing" || message.MessageType != "text" || content == "" {
		return
	}
	// messageKey 是平台消息幂等键；本地 sent- 键不是平台事实，跳过镜像。
	messageKey := strings.TrimSpace(message.MessageKey)
	if messageKey == "" || strings.HasPrefix(messageKey, "sent-") || strings.HasPrefix(messageKey, "local-") {
		return
	}
	// itemID、buyerID 是镜像写入的商品与买家作用域；出站观察路径的 session 常缺这两项，需回查会话表补齐，
	// 否则镜像行 item_id 为空，ConversationHistory 按商品过滤时看不到。
	itemID, buyerID := session.ItemID, session.BuyerID
	if itemID == "" || buyerID == "" {
		// storedItemID、storedBuyerID、lookupErr 是会话表回查结果；回查失败只降级为已有作用域继续镜像。
		storedItemID, storedBuyerID, lookupErr := r.store.Chats.SessionItemAndBuyer(ctx, session.CookieID, session.ChatID)
		if lookupErr == nil {
			if itemID == "" {
				itemID = storedItemID
			}
			if buyerID == "" {
				buyerID = storedBuyerID
			}
		}
	}
	// err 是镜像写入错误，仅记录不外抛。
	if err := r.store.AIReply.RecordSellerMessage(ctx, session.CookieID, session.ChatID, buyerID, itemID, messageKey, content); err != nil {
		slog.WarnContext(ctx, "卖家消息镜像写入 AI 历史失败", "account_id", session.CookieID, "chat_id", session.ChatID, "err", err)
	}
}
