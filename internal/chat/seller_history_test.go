package chat

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestMirrorSellerMessageToAIHistory 验证出站文本镜像钩子的过滤与商品作用域回查（本地补丁）。
func TestMirrorSellerMessageToAIHistory(t *testing.T) {
	// store、cleanup 提供带两个账号的 SQLite 测试库。
	store, cleanup := chatTestStore(t)
	defer cleanup()
	// ctx 是本测试共用的数据库上下文。
	ctx := context.Background()
	// repository 是生产聊天仓储适配器，镜像钩子挂在其 SaveMessage 上。
	repository := storeRepository{store: store}
	// session 是带商品绑定的会话摘要，先落库供出站观察路径回查作用域。
	session := db.ChatSession{CookieID: "account-1", ChatID: "chat-1", BuyerID: "buyer-1", ItemID: "item-1"}
	// err 是会话摘要落库错误。
	if err := store.Chats.UpsertSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	// bareSession 模拟出站观察路径只有账号与会话标识的 session。
	bareSession := db.ChatSession{CookieID: "account-1", ChatID: "chat-1", BuyerID: "buyer-1"}

	// 平台回显的卖家文本应镜像进 AI 历史且带商品作用域。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if _, _, err := repository.SaveMessage(ctx, bareSession, db.ChatMessage{
		MessageKey: "pnm-1", Direction: "outgoing", SenderID: "account-1", MessageType: "text",
		Content: "手动发的链接", Status: "sent", SentAt: 1000,
	}, false); err != nil {
		t.Fatal(err)
	}
	// 本地待发送键与入站消息不得镜像。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if _, _, err := repository.SaveMessage(ctx, bareSession, db.ChatMessage{
		MessageKey: "local-1", Direction: "outgoing", SenderID: "account-1", MessageType: "text",
		Content: "面板发送中", Status: "sending", SentAt: 2000,
	}, false); err != nil {
		t.Fatal(err)
	}
	// err 是本次写入或镜像的错误，失败即终止测试。
	if _, _, err := repository.SaveMessage(ctx, bareSession, db.ChatMessage{
		MessageKey: "in-1", Direction: "incoming", SenderID: "buyer-1", MessageType: "text",
		Content: "买家的话", Status: "received", SentAt: 3000,
	}, true); err != nil {
		t.Fatal(err)
	}
	// history、historyErr 保存镜像后的 AI 历史，应只有卖家平台回显一条。
	history, historyErr := store.AIReply.ConversationHistory(ctx, "account-1", "chat-1", "item-1", 10)
	if historyErr != nil || len(history) != 1 || history[0].Content != "手动发的链接" {
		t.Fatalf("history=%+v err=%v", history, historyErr)
	}
}
