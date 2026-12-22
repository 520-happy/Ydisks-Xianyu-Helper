package adapter

import (
	"context"
	"errors"
	"testing"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// TestBatchMessageRepositoryRejectsMissingStore 验证批量消息适配器缺少依赖时每个方法都快速失败，不伪装成功。
func TestBatchMessageRepositoryRejectsMissingStore(t *testing.T) {
	// ctx 是本测试共用的非取消上下文。
	ctx := context.Background()
	// repositories 覆盖三种缺少依赖的构造方式：nil 工厂、空 Store 工厂以及 nil 接收者。
	repositories := map[string]*BatchMessageRepository{
		"nil工厂":  NewBatchMessageRepository(nil),
		"空仓储":    {},
		"nil接收者": nil,
	}
	// name、repository 是当前验证的装配场景及其适配器。
	for name, repository := range repositories {
		t.Run(name, func(t *testing.T) {
			// err 保存 AccountOwned 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.AccountOwned(ctx, 1, "cid"); err == nil {
				t.Fatal("缺少账号仓储时 AccountOwned 必须返回错误")
			}
			// err 保存 Create 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.Create(ctx, chatapp.BatchMessage{ID: "bm_x", CookieID: "cid"}, nil); err == nil {
				t.Fatal("缺少批量消息存储时 Create 必须返回错误")
			}
			// err 保存 Get 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, _, err := repository.Get(ctx, "cid", "bm_x"); err == nil {
				t.Fatal("缺少批量消息存储时 Get 必须返回错误")
			}
			// err 保存 List 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.List(ctx, "cid", 10); err == nil {
				t.Fatal("缺少批量消息存储时 List 必须返回错误")
			}
			// err 保存 MarkRunning 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.MarkRunning(ctx, "bm_x"); err == nil {
				t.Fatal("缺少批量消息存储时 MarkRunning 必须返回错误")
			}
			// err 保存 UpdateCounts 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.UpdateCounts(ctx, "bm_x", 0, 0, 0); err == nil {
				t.Fatal("缺少批量消息存储时 UpdateCounts 必须返回错误")
			}
			// err 保存 MarkFinished 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.MarkFinished(ctx, "bm_x", "failed", ""); err == nil {
				t.Fatal("缺少批量消息存储时 MarkFinished 必须返回错误")
			}
			// err 保存 UpdateRecipient 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.UpdateRecipient(ctx, "bm_x", "buyer", "sent", "", 0); err == nil {
				t.Fatal("缺少批量消息存储时 UpdateRecipient 必须返回错误")
			}
			// err 保存 CancelPending 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.CancelPending(ctx, "bm_x"); err == nil {
				t.Fatal("缺少批量消息存储时 CancelPending 必须返回错误")
			}
			// err 保存 ResolveByItem 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.ResolveByItem(ctx, "cid", "item-1"); err == nil {
				t.Fatal("缺少批量消息存储时 ResolveByItem 必须返回错误")
			}
			// err 保存 ResolveByReceipt 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.ResolveByReceipt(ctx, "cid", "received", ""); err == nil {
				t.Fatal("缺少批量消息存储时 ResolveByReceipt 必须返回错误")
			}
			// err 保存 ListBuyers 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.ListBuyers(ctx, "cid"); err == nil {
				t.Fatal("缺少批量消息存储时 ListBuyers 必须返回错误")
			}
			// err 保存 FindSession 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, _, _, err := repository.FindSession(ctx, "cid", "buyer", ""); err == nil {
				t.Fatal("缺少批量消息存储时 FindSession 必须返回错误")
			}
		})
	}
}

// TestChatDependenciesCreatesBatchMessageRepository 验证聊天依赖工厂能创建绑定同一 Store 的批量消息适配器，
// 且 nil 工厂返回的适配器在使用时快速失败而不是 panic。
func TestChatDependenciesCreatesBatchMessageRepository(t *testing.T) {
	// dependencies 是由真实 Store 构造的聊天依赖。
	dependencies := NewChatDependencies(db.NewStore(nil, db.DialectSQLite))
	if dependencies.NewBatchMessageRepository() == nil {
		t.Fatal("有效依赖必须返回批量消息适配器")
	}
	// missing 是未初始化的依赖工厂，其适配器方法必须快速失败而不是 panic。
	missing := (*ChatDependencies)(nil)
	// repository 是 nil 工厂创建的适配器。
	repository := missing.NewBatchMessageRepository()
	if repository == nil {
		t.Fatal("nil 工厂也必须返回适配器占位")
	}
	// err 保存 nil 工厂适配器调用返回的错误；应为未初始化错误而非 panic。
	if _, err := repository.ListBuyers(context.Background(), "cid"); err == nil {
		t.Fatal("nil 工厂适配器调用必须返回错误")
	}
}

// TestBatchMessageRepositoryRoundTrip 验证适配器在真实 SQLite 库上的批次创建与读取往返，
// 以及不存在批次时数据库未找到错误映射为应用层未找到错误。
func TestBatchMessageRepositoryRoundTrip(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// repository 是绑定测试库的批量消息适配器。
	repository := NewBatchMessageRepository(NewChatDependencies(store))
	// batch 是待创建的应用层批次。
	batch := chatapp.BatchMessage{ID: "bm_roundtrip00001", CookieID: "cid", Mode: "manual", Message: "您好", DelaySeconds: 5, Status: "pending", TotalCount: 1}
	// recipients 是待创建的应用层收件人。
	recipients := []chatapp.BatchMessageRecipient{{BuyerID: "buyer-a", ChatID: "chat-a", BuyerName: "买家甲", Status: "pending"}}
	if // createErr 是适配器创建批次的错误。
	createErr := repository.Create(ctx, batch, recipients); createErr != nil {
		t.Fatal(createErr)
	}
	// got、gotRecipients、getErr 分别是适配器读取出的批次、收件人与读取错误。
	got, gotRecipients, getErr := repository.Get(ctx, "cid", batch.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got.ID != batch.ID || got.Message != "您好" || len(gotRecipients) != 1 || gotRecipients[0].BuyerID != "buyer-a" {
		t.Fatalf("适配器往返结果异常: batch=%+v recipients=%+v", got, gotRecipients)
	}
	// _, _, missingErr 是读取不存在批次的错误；应映射为应用层未找到错误。
	if _, _, missingErr := repository.Get(ctx, "cid", "bm_missing"); !errors.Is(missingErr, chatapp.ErrBatchMessageNotFound) {
		t.Fatalf("不存在的批次应映射为应用层未找到错误，实际：%v", missingErr)
	}
}
