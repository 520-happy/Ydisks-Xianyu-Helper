package db

import (
	"context"
	"testing"
)

// TestRecordSellerMessageDedupAndEchoFolding 验证卖家消息镜像的去重与 AI 回显折叠（本地补丁）。
func TestRecordSellerMessageDedupAndEchoFolding(t *testing.T) {
	// store、cleanup 提供迁移后的 SQLite 测试数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试共用的数据库上下文。
	ctx := context.Background()
	// cookieID 是卖家账号标识。
	_, cookieID := seedAccount(t, store)

	// err 是首次镜像写入错误。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "pnm-1", "链接发你了"); err != nil {
		t.Fatal(err)
	}
	// 重复回显同键不得重复记账。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "pnm-1", "链接发你了"); err != nil {
		t.Fatal(err)
	}
	// history、historyErr 保存镜像后的 AI 历史。
	history, historyErr := store.AIReply.ConversationHistory(ctx, cookieID, "chat-1", "item-1", 10)
	if historyErr != nil || len(history) != 1 || history[0].Role != "assistant" || history[0].Content != "链接发你了" {
		t.Fatalf("history=%+v err=%v", history, historyErr)
	}

	// AI 自身回复先落库（无键 assistant 行），其平台回显应被折叠。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.AddConversationExchange(ctx, cookieID, "chat-1", "buyer-1", "item-1",
		AIConversationMessage{Role: "user", Content: "在吗"},
		AIConversationMessage{Role: "assistant", Content: "在的"}); err != nil {
		t.Fatal(err)
	}
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "pnm-2", "在的"); err != nil {
		t.Fatal(err)
	}
	history, historyErr = store.AIReply.ConversationHistory(ctx, cookieID, "chat-1", "item-1", 10)
	if historyErr != nil || len(history) != 3 {
		t.Fatalf("echo folding history=%+v err=%v", history, historyErr)
	}

	// 买家新消息之后卖家重复发送相同文字，最新行是 user，不得误折叠。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.AddConversation(ctx, cookieID, "chat-1", "buyer-1", "item-1",
		AIConversationMessage{Role: "user", Content: "还在吗"}); err != nil {
		t.Fatal(err)
	}
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "pnm-3", "在的"); err != nil {
		t.Fatal(err)
	}
	history, historyErr = store.AIReply.ConversationHistory(ctx, cookieID, "chat-1", "item-1", 10)
	if historyErr != nil || len(history) != 5 || history[4].Content != "在的" {
		t.Fatalf("repeat send history=%+v err=%v", history, historyErr)
	}

	// 空键与空正文不写入。
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "", "x"); err != nil {
		t.Fatal(err)
	}
	// err 是本次写入或镜像的错误，失败即终止测试。
	if err := store.AIReply.RecordSellerMessage(ctx, cookieID, "chat-1", "buyer-1", "item-1", "pnm-4", "  "); err != nil {
		t.Fatal(err)
	}
	history, _ = store.AIReply.ConversationHistory(ctx, cookieID, "chat-1", "item-1", 10)
	if len(history) != 5 {
		t.Fatalf("empty guard history=%+v", history)
	}
}
