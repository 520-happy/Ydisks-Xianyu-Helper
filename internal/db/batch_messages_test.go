package db

import (
	"context"
	"errors"
	"testing"
)

// seedBatchOrder 为批量消息解析测试写入一笔订单。
func seedBatchOrder(t *testing.T, store *Store, cookieID, orderID, itemID, buyerID, status string) {
	t.Helper()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// err 保存写入订单种子时的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO orders
		(order_id, item_id, buyer_id, order_status, cookie_id, version)
		VALUES (?, ?, ?, ?, ?, 1)`, orderID, itemID, buyerID, status, cookieID); err != nil {
		t.Fatalf("写入订单种子失败: %v", err)
	}
}

// seedBatchSession 为批量消息解析测试写入一条买家会话。
func seedBatchSession(t *testing.T, store *Store, cookieID, chatID, buyerID, buyerName, itemID string, lastMessageAt int64, visible int) {
	t.Helper()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// err 保存写入会话种子时的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions
		(cookie_id, chat_id, buyer_id, buyer_name, item_id, last_message_at, is_visible, user_hidden_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0)`, cookieID, chatID, buyerID, buyerName, itemID, lastMessageAt, visible); err != nil {
		t.Fatalf("写入会话种子失败: %v", err)
	}
}

// TestBatchMessagesLifecycle 验证批量消息批次的创建、读取、列表与状态推进。
func TestBatchMessagesLifecycle(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	// batch 是待创建的批次。
	batch := &BatchMessage{
		ID: "bm_test0000000001", CookieID: cookieID, Mode: "item", ItemID: "item-1",
		Message: "您好", DelaySeconds: 5,
	}
	// recipients 是待创建的收件人。
	recipients := []BatchMessageRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a", BuyerName: "买家甲"},
		{BuyerID: "buyer-b", ChatID: "", BuyerName: ""},
	}
	if // createErr 是创建批次时的错误。
	createErr := store.BatchMessages.Create(ctx, batch, recipients); createErr != nil {
		t.Fatal(createErr)
	}
	if batch.Status != BatchMessageStatusPending || batch.TotalCount != 2 || batch.CreatedAt <= 0 {
		t.Fatalf("创建后批次字段异常: %+v", batch)
	}
	// got、gotRecipients、getErr 分别是读取出的批次、收件人与读取错误。
	got, gotRecipients, getErr := store.BatchMessages.Get(ctx, cookieID, batch.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got.ID != batch.ID || len(gotRecipients) != 2 || gotRecipients[0].BuyerID != "buyer-a" {
		t.Fatalf("读取批次异常: batch=%+v recipients=%+v", got, gotRecipients)
	}
	// _, _, missingErr 是读取不存在批次的错误；应为 ErrBatchMessageNotFound。
	_, _, missingErr := store.BatchMessages.Get(ctx, cookieID, "bm_missing")
	if !errors.Is(missingErr, ErrBatchMessageNotFound) {
		t.Fatalf("不存在的批次应返回 ErrBatchMessageNotFound，实际：%v", missingErr)
	}
	// list、listErr 分别是账号最近批次与读取错误。
	list, listErr := store.BatchMessages.List(ctx, cookieID, 10)
	if listErr != nil || len(list) != 1 || list[0].ID != batch.ID {
		t.Fatalf("批次列表异常: list=%+v err=%v", list, listErr)
	}
	if // runErr 是把批次置为 running 的错误。
	runErr := store.BatchMessages.MarkRunning(ctx, batch.ID); runErr != nil {
		t.Fatal(runErr)
	}
	if // rerunErr 是重复把批次置为 running 的错误；状态已非 pending，应失败。
	rerunErr := store.BatchMessages.MarkRunning(ctx, batch.ID); rerunErr == nil {
		t.Fatal("重复 MarkRunning 应失败")
	}
	if // countsErr 是更新发送计数的错误。
	countsErr := store.BatchMessages.UpdateCounts(ctx, batch.ID, 1, 0, 1); countsErr != nil {
		t.Fatal(countsErr)
	}
	if // recipientErr 是更新单个收件人状态的错误。
	recipientErr := store.BatchMessages.UpdateRecipient(ctx, batch.ID, "buyer-a", BatchRecipientStatusSent, "", 123456789); recipientErr != nil {
		t.Fatal(recipientErr)
	}
	if // cancelErr 是取消待发送收件人的错误。
	_, cancelErr := store.BatchMessages.CancelPending(ctx, batch.ID); cancelErr != nil {
		t.Fatal(cancelErr)
	}
	if // finishErr 是把批次置为终态的错误。
	finishErr := store.BatchMessages.MarkFinished(ctx, batch.ID, BatchMessageStatusCompletedWithFailures, ""); finishErr != nil {
		t.Fatal(finishErr)
	}
	// finished、finishedRecipients、finishedErr 分别是终态批次、收件人与读取错误。
	finished, finishedRecipients, finishedErr := store.BatchMessages.Get(ctx, cookieID, batch.ID)
	if finishedErr != nil {
		t.Fatal(finishedErr)
	}
	if finished.Status != BatchMessageStatusCompletedWithFailures || finished.SentCount != 1 || finished.SkippedCount != 1 || finished.FinishedAt <= 0 {
		t.Fatalf("终态批次字段异常: %+v", finished)
	}
	// recipientByID 是按买家 ID 索引的收件人终态。
	recipientByID := map[string]BatchMessageRecipient{}
	// recipient 是当前待按买家 ID 索引的收件人终态。
	for _, recipient := range finishedRecipients {
		recipientByID[recipient.BuyerID] = recipient
	}
	if recipientByID["buyer-a"].Status != BatchRecipientStatusSent || recipientByID["buyer-a"].SentAt != 123456789 {
		t.Fatalf("买家甲收件人终态异常: %+v", recipientByID["buyer-a"])
	}
	if recipientByID["buyer-b"].Status != BatchRecipientStatusCancelled {
		t.Fatalf("买家乙收件人应被取消: %+v", recipientByID["buyer-b"])
	}
}

// TestBatchMessagesResolveByItem 验证按商品解析买家：排除已取消与退款中订单，
// 数字状态码与文本状态等价，同一买家多单只算一次，会话优先匹配该商品。
func TestBatchMessagesResolveByItem(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	seedBatchOrder(t, store, cookieID, "order-a1", "item-1", "buyer-a", "completed")
	seedBatchOrder(t, store, cookieID, "order-a2", "item-1", "buyer-a", "shipped")
	seedBatchOrder(t, store, cookieID, "order-b1", "item-1", "buyer-b", "shipped")
	seedBatchOrder(t, store, cookieID, "order-c1", "item-1", "buyer-c", "cancelled")
	seedBatchOrder(t, store, cookieID, "order-d1", "item-1", "buyer-d", "5")
	seedBatchOrder(t, store, cookieID, "order-e1", "item-2", "buyer-e", "completed")
	seedBatchOrder(t, store, cookieID, "order-f1", "item-1", "buyer-f", "2")
	seedBatchOrder(t, store, cookieID, "order-g1", "item-1", "buyer-g", "6")
	seedBatchSession(t, store, cookieID, "chat-a-item1", "buyer-a", "买家甲", "item-1", 1000, 1)
	seedBatchSession(t, store, cookieID, "chat-a-item2", "buyer-a", "买家甲", "item-2", 3000, 1)
	seedBatchSession(t, store, cookieID, "chat-b-other", "buyer-b", "买家乙", "item-9", 2000, 1)
	// recipients、resolveErr 分别是解析出的收件人与解析错误。
	recipients, resolveErr := store.BatchMessages.ResolveByItem(ctx, cookieID, "item-1")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	// byID 是按买家 ID 索引的解析结果。
	byID := map[string]BatchRecipientCandidate{}
	// recipient 是当前待按买家 ID 索引的解析结果。
	for _, recipient := range recipients {
		byID[recipient.BuyerID] = recipient
	}
	if len(byID) != 3 {
		t.Fatalf("按商品应解析出 3 名买家，实际：%+v", recipients)
	}
	if byID["buyer-a"].OrderCount != 2 || byID["buyer-a"].ChatID != "chat-a-item1" {
		t.Fatalf("买家甲应有 2 单且优先匹配商品会话，实际：%+v", byID["buyer-a"])
	}
	if byID["buyer-b"].OrderCount != 1 || byID["buyer-b"].ChatID != "chat-b-other" {
		t.Fatalf("买家乙应有 1 单且回退到最新会话，实际：%+v", byID["buyer-b"])
	}
	if byID["buyer-f"].OrderCount != 1 || byID["buyer-f"].ChatID != "" {
		t.Fatalf("买家己（数字状态 2）应被包含且无会话，实际：%+v", byID["buyer-f"])
	}
}

// TestBatchMessagesResolveByReceipt 验证按收货状态解析买家：
// 已收货要求有已完成订单且无进行中订单；未收货要求有进行中订单；
// 数字状态码 4/11 等价 completed，2/3 等价 pending_ship/shipped；商品过滤同时约束内外层。
func TestBatchMessagesResolveByReceipt(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	seedBatchOrder(t, store, cookieID, "order-a1", "item-1", "buyer-a", "completed")
	seedBatchOrder(t, store, cookieID, "order-b1", "item-1", "buyer-b", "4")
	seedBatchOrder(t, store, cookieID, "order-c1", "item-1", "buyer-c", "11")
	seedBatchOrder(t, store, cookieID, "order-d1", "item-1", "buyer-d", "completed")
	seedBatchOrder(t, store, cookieID, "order-d2", "item-2", "buyer-d", "shipped")
	seedBatchOrder(t, store, cookieID, "order-e1", "item-1", "buyer-e", "shipped")
	seedBatchOrder(t, store, cookieID, "order-f1", "item-1", "buyer-f", "3")
	seedBatchOrder(t, store, cookieID, "order-g1", "item-1", "buyer-g", "paid")
	seedBatchOrder(t, store, cookieID, "order-h1", "item-1", "buyer-h", "cancelled")
	seedBatchOrder(t, store, cookieID, "order-i1", "item-1", "buyer-i", "2")
	// received、receivedErr 分别是已收货解析结果与解析错误。
	received, receivedErr := store.BatchMessages.ResolveByReceipt(ctx, cookieID, "received", "")
	if receivedErr != nil {
		t.Fatal(receivedErr)
	}
	// receivedIDs 是已收货买家 ID 集合。
	receivedIDs := map[string]bool{}
	// recipient 是当前待收集 ID 的已收货买家。
	for _, recipient := range received {
		receivedIDs[recipient.BuyerID] = true
	}
	if len(receivedIDs) != 3 || !receivedIDs["buyer-a"] || !receivedIDs["buyer-b"] || !receivedIDs["buyer-c"] {
		t.Fatalf("已收货应为甲乙丙，实际：%+v", received)
	}
	// notReceived、notReceivedErr 分别是未收货解析结果与解析错误。
	notReceived, notReceivedErr := store.BatchMessages.ResolveByReceipt(ctx, cookieID, "not_received", "")
	if notReceivedErr != nil {
		t.Fatal(notReceivedErr)
	}
	// notReceivedIDs 是未收货买家 ID 集合。
	notReceivedIDs := map[string]bool{}
	// recipient 是当前待收集 ID 的未收货买家。
	for _, recipient := range notReceived {
		notReceivedIDs[recipient.BuyerID] = true
	}
	if len(notReceivedIDs) != 5 || !notReceivedIDs["buyer-d"] || !notReceivedIDs["buyer-e"] || !notReceivedIDs["buyer-f"] || !notReceivedIDs["buyer-g"] || !notReceivedIDs["buyer-i"] {
		t.Fatalf("未收货应为丁戊己庚壬（含数字状态 3、2 与 paid），实际：%+v", notReceived)
	}
	// receivedItem1、itemErr 分别是按商品 item-1 过滤的已收货结果与解析错误；
	// 买家丁在 item-1 已完成、item-2 进行中，按 item-1 过滤时应算已收货。
	receivedItem1, itemErr := store.BatchMessages.ResolveByReceipt(ctx, cookieID, "received", "item-1")
	if itemErr != nil {
		t.Fatal(itemErr)
	}
	// receivedItem1IDs 是按商品过滤的已收货买家 ID 集合。
	receivedItem1IDs := map[string]bool{}
	// recipient 是当前待收集 ID 的按商品过滤已收货买家。
	for _, recipient := range receivedItem1 {
		receivedItem1IDs[recipient.BuyerID] = true
	}
	if len(receivedItem1IDs) != 4 || !receivedItem1IDs["buyer-a"] || !receivedItem1IDs["buyer-b"] || !receivedItem1IDs["buyer-c"] || !receivedItem1IDs["buyer-d"] {
		t.Fatalf("按 item-1 过滤的已收货应为甲乙丙丁，实际：%+v", receivedItem1)
	}
	// invalidErr 是非法收货筛选的错误；应返回错误。
	if _, invalidErr := store.BatchMessages.ResolveByReceipt(ctx, cookieID, "unknown", ""); invalidErr == nil {
		t.Fatal("非法收货筛选应返回错误")
	}
}

// TestBatchMessagesListBuyers 验证手动选择买家列表：按最近消息倒序、同一买家只取最新会话、隐藏会话排除。
func TestBatchMessagesListBuyers(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	seedBatchSession(t, store, cookieID, "chat-a-old", "buyer-a", "买家甲", "item-1", 1000, 1)
	seedBatchSession(t, store, cookieID, "chat-a-new", "buyer-a", "买家甲", "item-1", 3000, 1)
	seedBatchSession(t, store, cookieID, "chat-b", "buyer-b", "买家乙", "item-2", 2000, 1)
	seedBatchSession(t, store, cookieID, "chat-c-hidden", "buyer-c", "买家丙", "item-1", 4000, 0)
	// buyers、listErr 分别是买家列表与读取错误。
	buyers, listErr := store.BatchMessages.ListBuyers(ctx, cookieID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(buyers) != 2 || buyers[0].BuyerID != "buyer-a" || buyers[0].ChatID != "chat-a-new" || buyers[1].BuyerID != "buyer-b" {
		t.Fatalf("买家列表应为甲（最新会话）、乙，实际：%+v", buyers)
	}
}

// TestBatchMessagesFindSession 验证会话查找：优先匹配指定商品，否则取最新会话，无会话返回 ok=false。
func TestBatchMessagesFindSession(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	seedBatchSession(t, store, cookieID, "chat-a-item1", "buyer-a", "买家甲", "item-1", 1000, 1)
	seedBatchSession(t, store, cookieID, "chat-a-item2", "buyer-a", "买家甲", "item-2", 3000, 1)
	// chatID、buyerName、ok、findErr 分别是商品匹配会话查找结果。
	chatID, buyerName, ok, findErr := store.BatchMessages.FindSession(ctx, cookieID, "buyer-a", "item-1")
	if findErr != nil || !ok || chatID != "chat-a-item1" || buyerName != "买家甲" {
		t.Fatalf("按商品查找应返回 item-1 会话，实际：chatID=%s buyerName=%s ok=%v err=%v", chatID, buyerName, ok, findErr)
	}
	// latestChatID、latestOK、latestErr 分别是无商品限定的最新会话查找结果。
	latestChatID, _, latestOK, latestErr := store.BatchMessages.FindSession(ctx, cookieID, "buyer-a", "")
	if latestErr != nil || !latestOK || latestChatID != "chat-a-item2" {
		t.Fatalf("无商品限定时应返回最新会话，实际：chatID=%s ok=%v err=%v", latestChatID, latestOK, latestErr)
	}
	// missingChatID、missingOK、missingErr 分别是无会话买家的查找结果。
	_, _, missingOK, missingErr := store.BatchMessages.FindSession(ctx, cookieID, "buyer-missing", "")
	if missingErr != nil || missingOK {
		t.Fatalf("无会话买家应返回 ok=false，实际：ok=%v err=%v", missingOK, missingErr)
	}
}

// TestBatchMessagesDeletedWithAccount 验证删除账号时批量消息批次与收件人一并清理（多批次场景，
// 覆盖 MySQL 上游缺陷 #121367 下多行中间表级联漏删的风险；显式删除见 deleteCookieTx）。
func TestBatchMessagesDeletedWithAccount(t *testing.T) {
	// store、cleanup 是隔离的 SQLite 测试数据库及其资源。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本测试全部数据库操作共用的上下文。
	ctx := context.Background()
	// _, cookieID 是测试账号所有者与账号标识。
	_, cookieID := seedAccount(t, store)
	// batchIDs 是待创建的两个批次主键。
	batchIDs := []string{"bm_del00000000001", "bm_del00000000002"}
	// batchID 是当前待创建的批次主键。
	for _, batchID := range batchIDs {
		// batch 是待创建的批次。
		batch := &BatchMessage{ID: batchID, CookieID: cookieID, Mode: "manual", Message: "您好", DelaySeconds: 5}
		// recipients 是待创建的收件人。
		recipients := []BatchMessageRecipient{{BuyerID: "buyer-a", ChatID: "chat-a", BuyerName: "买家甲"}}
		// createErr 是创建批次时的错误。
		if createErr := store.BatchMessages.Create(ctx, batch, recipients); createErr != nil {
			t.Fatal(createErr)
		}
	}
	// countRows 是按 SQL 统计行数的测试辅助函数。
	countRows := func(query string) int {
		// count 是统计出的行数。
		var count int
		// scanErr 是统计行数读取失败原因。
		scanErr := store.DB.QueryRowContext(ctx, query).Scan(&count)
		if scanErr != nil {
			t.Fatal(scanErr)
		}
		return count
	}
	if countRows(`SELECT COUNT(*) FROM batch_messages`) != 2 || countRows(`SELECT COUNT(*) FROM batch_message_recipients`) != 2 {
		t.Fatal("删除账号前应存在 2 个批次与 2 名收件人")
	}
	// deleteErr 是删除账号时的错误。
	if deleteErr := store.Cookies.Delete(ctx, cookieID); deleteErr != nil {
		t.Fatal(deleteErr)
	}
	if countRows(`SELECT COUNT(*) FROM batch_messages`) != 0 || countRows(`SELECT COUNT(*) FROM batch_message_recipients`) != 0 {
		t.Fatal("删除账号后批量消息批次与收件人应全部清理")
	}
}
