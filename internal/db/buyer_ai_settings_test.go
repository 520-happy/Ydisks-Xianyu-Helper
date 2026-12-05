package db

import (
	"context"
	"testing"
)

// seedBuyerSessions 为买家列表测试写入两条不同买家的可见会话与一条重复买家的旧会话。
func seedBuyerSessions(t *testing.T, store *Store, cookieID string) {
	t.Helper()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// sessions 是待写入的会话种子：买家 A 两条会话（新旧各一）、买家 B 一条会话。
	sessions := []struct {
		// chatID 是会话主键。
		chatID string
		// buyerID 是会话所属买家标识。
		buyerID string
		// buyerName 是买家展示昵称。
		buyerName string
		// lastMessageAt 是会话最后消息毫秒时间戳。
		lastMessageAt int64
	}{
		{chatID: "chat-a-old", buyerID: "buyer-a", buyerName: "买家甲", lastMessageAt: 1000},
		{chatID: "chat-a-new", buyerID: "buyer-a", buyerName: "买家甲", lastMessageAt: 3000},
		{chatID: "chat-b", buyerID: "buyer-b", buyerName: "买家乙", lastMessageAt: 2000},
	}
	// session 是当前待写入的会话种子，循环内每次处理一条。
	for _, session := range sessions {
		// err 保存写入会话种子时的数据库错误。
		if _, err := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions
			(cookie_id, chat_id, buyer_id, buyer_name, last_message_at, is_visible, user_hidden_at)
			VALUES (?, ?, ?, ?, ?, 1, 0)`, cookieID, session.chatID, session.buyerID, session.buyerName, session.lastMessageAt); err != nil {
			t.Fatalf("写入会话种子失败: %v", err)
		}
	}
}

// TestBuyerAISettingsLifecycle 验证买家级 AI 配置的默认继承、保存、更新、删除和非法值拒绝。
func TestBuyerAISettingsLifecycle(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// ownerID、cookieID 是测试账号所有者与账号标识。
	ownerID, cookieID := seedAccount(t, store)
	_ = ownerID
	// initial 是没有独立记录时的默认继承配置。
	initial, initialErr := store.BuyerAISettings.Get(ctx, cookieID, "buyer-1")
	if initialErr != nil || initial.Override != BuyerAIOverrideInherit {
		t.Fatalf("默认买家 AI 配置异常: settings=%+v err=%v", initial, initialErr)
	}
	if // upsertErr 是首次保存买家配置时的错误。
	upsertErr := store.BuyerAISettings.Upsert(ctx, BuyerAISettingsRow{CookieID: cookieID, BuyerID: "buyer-1", Override: BuyerAIOverrideEnabled}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// saved 是写入后读取到的完整配置。
	saved, savedErr := store.BuyerAISettings.Get(ctx, cookieID, "buyer-1")
	if savedErr != nil || saved.Override != BuyerAIOverrideEnabled {
		t.Fatalf("保存买家 AI 配置异常: settings=%+v err=%v", saved, savedErr)
	}
	if // updateErr 是切换买家覆盖值时的错误。
	updateErr := store.BuyerAISettings.Upsert(ctx, BuyerAISettingsRow{CookieID: cookieID, BuyerID: "buyer-1", Override: BuyerAIOverrideDisabled}); updateErr != nil {
		t.Fatal(updateErr)
	}
	// updated 是更新后读取到的配置。
	updated, updatedErr := store.BuyerAISettings.Get(ctx, cookieID, "buyer-1")
	if updatedErr != nil || updated.Override != BuyerAIOverrideDisabled {
		t.Fatalf("更新买家 AI 配置异常: settings=%+v err=%v", updated, updatedErr)
	}
	if // invalidErr 是非法覆盖值写入错误。
	invalidErr := store.BuyerAISettings.Upsert(ctx, BuyerAISettingsRow{CookieID: cookieID, BuyerID: "buyer-1", Override: "invalid"}); invalidErr == nil {
		t.Fatal("非法覆盖值应被拒绝")
	}
	if // deleteErr 是重置独立买家配置时的错误。
	deleteErr := store.BuyerAISettings.Delete(ctx, cookieID, "buyer-1"); deleteErr != nil {
		t.Fatal(deleteErr)
	}
	// reset 是删除独立记录后恢复的默认继承配置。
	reset, resetErr := store.BuyerAISettings.Get(ctx, cookieID, "buyer-1")
	if resetErr != nil || reset.Override != BuyerAIOverrideInherit {
		t.Fatalf("删除后买家 AI 配置应恢复继承: settings=%+v err=%v", reset, resetErr)
	}
}

// TestBuyerAISettingsList 验证买家列表按最近消息倒序、同一买家只取最近一条会话并带上覆盖值。
func TestBuyerAISettingsList(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// ownerID、cookieID 是测试账号所有者与账号标识。
	ownerID, cookieID := seedAccount(t, store)
	_ = ownerID
	seedBuyerSessions(t, store, cookieID)
	if // upsertErr 是给买家乙保存强制停用配置时的错误。
	upsertErr := store.BuyerAISettings.Upsert(ctx, BuyerAISettingsRow{CookieID: cookieID, BuyerID: "buyer-b", Override: BuyerAIOverrideDisabled}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// buyers、listErr 是按最近消息倒序的买家列表及其读取错误。
	buyers, listErr := store.BuyerAISettings.List(ctx, cookieID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(buyers) != 2 {
		t.Fatalf("买家列表长度异常: got=%d want=2", len(buyers))
	}
	if buyers[0].BuyerID != "buyer-a" || buyers[0].LastMessageAt != 3000 || buyers[0].Override != BuyerAIOverrideInherit {
		t.Fatalf("首行买家甲异常: %+v", buyers[0])
	}
	if buyers[1].BuyerID != "buyer-b" || buyers[1].BuyerName != "买家乙" || buyers[1].Override != BuyerAIOverrideDisabled {
		t.Fatalf("次行买家乙异常: %+v", buyers[1])
	}
	// exists 是买家甲的会话存在性，absent 是不存在买家的会话存在性。
	exists, existsErr := store.BuyerAISettings.BuyerExists(ctx, cookieID, "buyer-a")
	if existsErr != nil || !exists {
		t.Fatalf("买家甲应存在可见会话: exists=%v err=%v", exists, existsErr)
	}
	// absent 是不存在买家的会话存在性。
	absent, absentErr := store.BuyerAISettings.BuyerExists(ctx, cookieID, "buyer-ghost")
	if absentErr != nil || absent {
		t.Fatalf("不存在的买家应返回不存在: exists=%v err=%v", absent, absentErr)
	}
}

// TestBuyerAISettingsCascade 验证删除账号时买家级 AI 配置随账号级联清理。
func TestBuyerAISettingsCascade(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// ownerID、cookieID 是测试账号所有者与账号标识。
	ownerID, cookieID := seedAccount(t, store)
	_ = ownerID
	if // upsertErr 是保存买家配置时的错误。
	upsertErr := store.BuyerAISettings.Upsert(ctx, BuyerAISettingsRow{CookieID: cookieID, BuyerID: "buyer-1", Override: BuyerAIOverrideEnabled}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	if // deleteErr 是删除账号 Cookie 时的错误。
	deleteErr := store.Cookies.Delete(ctx, cookieID); deleteErr != nil {
		t.Fatal(deleteErr)
	}
	// remaining 是账号删除后残留的买家配置条数，应为零。
	var remaining int
	if // scanErr 是统计残留配置条数时的错误。
	scanErr := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM buyer_ai_settings WHERE cookie_id=?`, cookieID).Scan(&remaining); scanErr != nil {
		t.Fatal(scanErr)
	}
	if remaining != 0 {
		t.Fatalf("账号删除后买家配置应级联清理: remaining=%d", remaining)
	}
}
