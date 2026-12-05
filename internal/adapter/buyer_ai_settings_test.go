package adapter

import (
	"context"
	"testing"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// TestBuyerAISettingsRepositoryRejectsMissingStore 验证买家 AI 配置适配器缺少依赖时每个方法都快速失败，不伪装成功。
func TestBuyerAISettingsRepositoryRejectsMissingStore(t *testing.T) {
	// ctx 是本测试共用的非取消上下文。
	ctx := context.Background()
	// repositories 覆盖三种缺少依赖的构造方式：nil 工厂、空 Store 工厂以及 nil 接收者。
	repositories := map[string]*BuyerAISettingsRepository{
		"nil工厂":  NewBuyerAISettingsRepository(nil),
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
			// err 保存 BuyerExists 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.BuyerExists(ctx, "cid", "buyer"); err == nil {
				t.Fatal("缺少买家仓储时 BuyerExists 必须返回错误")
			}
			// err 保存 List 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.List(ctx, "cid"); err == nil {
				t.Fatal("缺少买家仓储时 List 必须返回错误")
			}
			// err 保存 Get 调用返回的错误，随后断言它是否符合该场景的预期。
			if _, err := repository.Get(ctx, "cid", "buyer"); err == nil {
				t.Fatal("缺少配置存储时 Get 必须返回错误")
			}
			// err 保存 Upsert 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.Upsert(ctx, chatapp.BuyerAISettings{CookieID: "cid", BuyerID: "buyer", Override: chatapp.BuyerAIOverrideEnabled}); err == nil {
				t.Fatal("缺少配置存储时 Upsert 必须返回错误")
			}
			// err 保存 Delete 调用返回的错误，随后断言它是否符合该场景的预期。
			if err := repository.Delete(ctx, "cid", "buyer"); err == nil {
				t.Fatal("缺少配置存储时 Delete 必须返回错误")
			}
		})
	}
}

// TestChatDependenciesCreatesBuyerAISettingsRepository 验证聊天依赖工厂能创建绑定同一 Store 的 AI 配置适配器，
// 且 nil 工厂返回的适配器在使用时快速失败而不是 panic。
func TestChatDependenciesCreatesBuyerAISettingsRepository(t *testing.T) {
	// dependencies 是由真实 Store 构造的聊天依赖。
	dependencies := NewChatDependencies(db.NewStore(nil, db.DialectSQLite))
	if dependencies.NewBuyerAISettingsRepository() == nil {
		t.Fatal("有效依赖必须返回买家 AI 配置适配器")
	}
	// missing 是未初始化的依赖工厂，其适配器方法必须快速失败而不是 panic。
	var missing *ChatDependencies
	// missingRepository 是 nil 依赖工厂创建的适配器。
	missingRepository := missing.NewBuyerAISettingsRepository()
	// err 保存 nil 依赖适配器调用返回的错误，随后断言它是否符合该场景的预期。
	if _, err := missingRepository.AccountOwned(context.Background(), 1, "cid"); err == nil {
		t.Fatal("nil 依赖工厂的适配器必须在使用时返回错误")
	}
}
