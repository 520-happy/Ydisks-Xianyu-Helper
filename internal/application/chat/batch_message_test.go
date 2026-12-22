package chat

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBatchRepository 是批量消息服务的内存仓储替身。
type fakeBatchRepository struct {
	// mu 保护 batches 与 recipients。
	mu sync.Mutex
	// owned 表示账号是否属于测试用户。
	owned bool
	// batches 是按 ID 索引的批次。
	batches map[string]BatchMessage
	// recipients 是按批次 ID 索引的收件人。
	recipients map[string][]BatchMessageRecipient
	// resolveByItem 是按商品解析的预设结果。
	resolveByItem map[string][]BatchRecipient
	// resolveByReceipt 是按收货解析的预设结果。
	resolveByReceipt map[string][]BatchRecipient
	// buyers 是手动选择列表的预设结果。
	buyers []BatchRecipient
	// sessions 是买家会话查找的预设结果（buyerID -> 收件人）。
	sessions map[string]BatchRecipient
}

// newFakeBatchRepository 创建空的内存仓储替身（默认账号属于测试用户）。
func newFakeBatchRepository() *fakeBatchRepository {
	return &fakeBatchRepository{
		owned:            true,
		batches:          make(map[string]BatchMessage),
		recipients:       make(map[string][]BatchMessageRecipient),
		resolveByItem:    make(map[string][]BatchRecipient),
		resolveByReceipt: make(map[string][]BatchRecipient),
		sessions:         make(map[string]BatchRecipient),
	}
}

// AccountOwned 判断账号是否属于指定用户。
func (repository *fakeBatchRepository) AccountOwned(_ context.Context, _ int64, _ string) (bool, error) {
	return repository.owned, nil
}

// Create 在内存中写入批次及其收件人；批次初始状态为 pending。
func (repository *fakeBatchRepository) Create(_ context.Context, batch BatchMessage, recipients []BatchMessageRecipient) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// stored 是带时间戳的批次副本。
	stored := batch
	stored.Status = "pending"
	repository.batches[batch.ID] = stored
	// storedRecipients 是收件人副本。
	storedRecipients := make([]BatchMessageRecipient, len(recipients))
	copy(storedRecipients, recipients)
	repository.recipients[batch.ID] = storedRecipients
	return nil
}

// Get 读取内存中的批次及其收件人。
func (repository *fakeBatchRepository) Get(_ context.Context, _, batchID string) (BatchMessage, []BatchMessageRecipient, error) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// batch 是内存中的批次；不存在返回未找到错误。
	batch, ok := repository.batches[batchID]
	if !ok {
		return BatchMessage{}, nil, ErrBatchMessageNotFound
	}
	// recipients 是收件人副本。
	recipients := make([]BatchMessageRecipient, len(repository.recipients[batchID]))
	copy(recipients, repository.recipients[batchID])
	return batch, recipients, nil
}

// List 返回内存中最近的批次（按创建时间倒序）。
func (repository *fakeBatchRepository) List(_ context.Context, _ string, limit int) ([]BatchMessage, error) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	if limit <= 0 {
		limit = 20
	}
	// result 是按创建时间倒序的批次列表。
	result := make([]BatchMessage, 0, len(repository.batches))
	// batch 是当前待加入列表的内存批次。
	for _, batch := range repository.batches {
		result = append(result, batch)
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

// MarkRunning 把批次置为 running；仅当状态仍为 pending 时生效。
func (repository *fakeBatchRepository) MarkRunning(_ context.Context, batchID string) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// batch 是内存中的批次。
	batch, ok := repository.batches[batchID]
	if !ok || batch.Status != "pending" {
		return ErrBatchMessageNotFound
	}
	batch.Status = "running"
	batch.StartedAt = time.Now().UnixMilli()
	repository.batches[batchID] = batch
	return nil
}

// UpdateCounts 更新批次的发送计数。
func (repository *fakeBatchRepository) UpdateCounts(_ context.Context, batchID string, sent, failed, skipped int) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// batch 是内存中的批次。
	batch, ok := repository.batches[batchID]
	if !ok {
		return ErrBatchMessageNotFound
	}
	batch.SentCount, batch.FailedCount, batch.SkippedCount = sent, failed, skipped
	repository.batches[batchID] = batch
	return nil
}

// MarkFinished 把批次置为终态。
func (repository *fakeBatchRepository) MarkFinished(_ context.Context, batchID, status, errorMessage string) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// batch 是内存中的批次。
	batch, ok := repository.batches[batchID]
	if !ok {
		return ErrBatchMessageNotFound
	}
	batch.Status = status
	batch.ErrorMessage = errorMessage
	batch.FinishedAt = time.Now().UnixMilli()
	repository.batches[batchID] = batch
	return nil
}

// UpdateRecipient 更新单个收件人的状态。
func (repository *fakeBatchRepository) UpdateRecipient(_ context.Context, batchID, buyerID, status, errorMessage string, sentAt int64) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// recipients 是内存中的收件人列表。
	recipients, ok := repository.recipients[batchID]
	if !ok {
		return ErrBatchMessageNotFound
	}
	// i 是当前待更新状态的收件人下标。
	for i := range recipients {
		if recipients[i].BuyerID == buyerID {
			recipients[i].Status = status
			recipients[i].ErrorMessage = errorMessage
			recipients[i].SentAt = sentAt
			repository.recipients[batchID] = recipients
			return nil
		}
	}
	return ErrBatchMessageNotFound
}

// CancelPending 把批次内尚未发送的收件人全部置为 cancelled。
func (repository *fakeBatchRepository) CancelPending(_ context.Context, batchID string) (int64, error) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	// recipients 是内存中的收件人列表。
	recipients, ok := repository.recipients[batchID]
	if !ok {
		return 0, ErrBatchMessageNotFound
	}
	// affected 是本次取消的收件人数。
	var affected int64
	// i 是当前待置为已取消的收件人下标。
	for i := range recipients {
		if recipients[i].Status == "pending" {
			recipients[i].Status = "cancelled"
			affected++
		}
	}
	repository.recipients[batchID] = recipients
	return affected, nil
}

// ResolveByItem 返回预设的按商品解析结果。
func (repository *fakeBatchRepository) ResolveByItem(_ context.Context, _, itemID string) ([]BatchRecipient, error) {
	return repository.resolveByItem[itemID], nil
}

// ResolveByReceipt 返回预设的按收货解析结果。
func (repository *fakeBatchRepository) ResolveByReceipt(_ context.Context, _, receiptFilter, itemID string) ([]BatchRecipient, error) {
	return repository.resolveByReceipt[receiptFilter+"|"+itemID], nil
}

// ListBuyers 返回预设的手动选择买家列表。
func (repository *fakeBatchRepository) ListBuyers(_ context.Context, _ string) ([]BatchRecipient, error) {
	return repository.buyers, nil
}

// FindSession 返回预设的买家会话查找结果。
func (repository *fakeBatchRepository) FindSession(_ context.Context, _, buyerID, _ string) (string, string, bool, error) {
	// recipient 是预设的会话收件人；不存在表示无会话。
	recipient, ok := repository.sessions[buyerID]
	if !ok {
		return "", "", false, nil
	}
	return recipient.ChatID, recipient.BuyerName, true, nil
}

// fakeBatchSender 是批量消息发送的替身：按买家返回预设错误并记录调用顺序。
type fakeBatchSender struct {
	// mu 保护 calls 与 behaviors。
	mu sync.Mutex
	// behaviors 是按买家 ID 索引的发送错误；缺省为成功。
	behaviors map[string]error
	// calls 是按调用顺序记录的买家 ID。
	calls []string
}

// SendText 记录调用并返回预设错误。
func (sender *fakeBatchSender) SendText(_ context.Context, input OutgoingInput) (*Message, error) {
	sender.mu.Lock()
	defer sender.mu.Unlock()
	sender.calls = append(sender.calls, input.Session.PeerUserID)
	// err 是该买家的预设发送错误；缺省为成功。
	err, ok := sender.behaviors[input.Session.PeerUserID]
	if !ok {
		return &Message{}, nil
	}
	return nil, err
}

// sentCalls 返回已记录的发送调用顺序副本。
func (sender *fakeBatchSender) sentCalls() []string {
	sender.mu.Lock()
	defer sender.mu.Unlock()
	// calls 是调用顺序副本。
	calls := make([]string, len(sender.calls))
	copy(calls, sender.calls)
	return calls
}

// newTestBatchService 创建带内存仓储与替身发送器的批量消息服务；发送间隔等待立即返回。
func newTestBatchService(t *testing.T, repository *fakeBatchRepository, sender *fakeBatchSender) *BatchMessageService {
	t.Helper()
	// service、serviceErr 分别是测试服务与构造错误。
	service, serviceErr := NewBatchMessageService(repository, sender, context.Background())
	if serviceErr != nil {
		t.Fatalf("构造批量消息服务失败: %v", serviceErr)
	}
	// sleep 是测试用立即返回的间隔等待。
	service.sleep = func(_ context.Context, _ time.Duration) error { return nil }
	return service
}

// waitBatchTerminal 轮询批次直到终态或超时，返回终态批次。
func waitBatchTerminal(t *testing.T, service *BatchMessageService, batchID string) BatchMessage {
	t.Helper()
	// deadline 是等待终态的截止时间。
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		// batch、getErr 分别是当前批次与读取错误。
		batch, getErr := service.Get(context.Background(), 1, "acc1", batchID)
		if getErr != nil {
			t.Fatalf("等待批次终态时读取失败: %v", getErr)
		}
		switch batch.Status {
		case "completed", "completed_with_failures", "failed", "cancelled", "interrupted":
			return batch
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("批次未在 5 秒内到达终态")
	return BatchMessage{}
}

// recipientStatusByID 把收件人结果按买家 ID 索引。
func recipientStatusByID(batch BatchMessage) map[string]BatchMessageRecipient {
	// byID 是按买家 ID 索引的收件人结果。
	byID := make(map[string]BatchMessageRecipient, len(batch.Recipients))
	// recipient 是当前待按买家 ID 索引的收件人结果。
	for _, recipient := range batch.Recipients {
		byID[recipient.BuyerID] = recipient
	}
	return byID
}

// TestBatchMessageServicePreviewValidation 验证预览的输入校验与上限截断。
func TestBatchMessageServicePreviewValidation(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	// manyRecipients 是 101 名收件人，用于验证上限截断。
	manyRecipients := make([]BatchRecipient, 0, 101)
	// i 是当前待生成的收件人下标。
	for i := 0; i < 101; i++ {
		manyRecipients = append(manyRecipients, BatchRecipient{BuyerID: "buyer-" + string(rune('a'+i%26)) + "-" + string(rune('0'+i%10)), ChatID: "chat"})
	}
	repository.resolveByItem["item-1"] = manyRecipients
	// preview、previewErr 分别是超限预览结果与预览错误。
	preview, previewErr := service.Preview(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if previewErr != nil {
		t.Fatal(previewErr)
	}
	if !preview.Capped || preview.TotalCount != 101 || len(preview.Recipients) != MaxBatchRecipients {
		t.Fatalf("超限预览应截断到 100 并置 capped，实际：%+v", preview)
	}
	// invalidInputs 是应被拒绝的输入集合。
	invalidInputs := []BatchMessageCreateInput{
		{Mode: BatchMessageModeItem, ItemID: "item-1", Message: ""},
		{Mode: BatchMessageModeItem, ItemID: "item-1", Message: strings.Repeat("你", MaxBatchMessageRunes+1)},
		{Mode: "unknown", Message: "您好"},
		{Mode: BatchMessageModeItem, Message: "您好"},
		{Mode: BatchMessageModeManual, Message: "您好"},
		{Mode: BatchMessageModeReceipt, ReceiptFilter: "unknown", Message: "您好"},
	}
	// input 是当前待验证的非法创建输入。
	for _, input := range invalidInputs {
		// _, inputErr 是非法输入的预览错误；应返回输入无效错误。
		if _, inputErr := service.Preview(ctx, 1, "acc1", input); !errors.Is(inputErr, ErrBatchMessageInvalidInput) {
			t.Fatalf("输入 %+v 应返回 ErrBatchMessageInvalidInput，实际：%v", input, inputErr)
		}
	}
	// _, forbiddenErr 是无权账号的预览错误；应返回无权限错误。
	if _, forbiddenErr := service.Preview(ctx, 0, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"}); !errors.Is(forbiddenErr, ErrBatchMessageForbidden) {
		t.Fatalf("无权访问应返回 ErrBatchMessageForbidden，实际：%v", forbiddenErr)
	}
}

// TestBatchMessageServiceCreateAndRun 验证创建后后台发送：成功、跳过无会话买家、计数与终态。
func TestBatchMessageServiceCreateAndRun(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", BuyerName: "买家甲", ChatID: "chat-a", OrderCount: 2},
		{BuyerID: "buyer-b", BuyerName: "买家乙", ChatID: "", OrderCount: 1},
		{BuyerID: "buyer-c", BuyerName: "买家丙", ChatID: "chat-c", OrderCount: 1},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "第 12 集更新了", DelaySeconds: 0})
	if createErr != nil {
		t.Fatal(createErr)
	}
	if batch.Status != "pending" || batch.DelaySeconds != DefaultBatchDelaySeconds || batch.TotalCount != 3 {
		t.Fatalf("创建后批次字段异常: %+v", batch)
	}
	// finished 是等待终态后的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "completed_with_failures" || finished.SentCount != 2 || finished.SkippedCount != 1 || finished.FailedCount != 0 {
		t.Fatalf("终态批次计数异常: %+v", finished)
	}
	// byID 是按买家 ID 索引的收件人结果。
	byID := recipientStatusByID(finished)
	if byID["buyer-a"].Status != "sent" || byID["buyer-b"].Status != "skipped" || byID["buyer-c"].Status != "sent" {
		t.Fatalf("收件人状态异常: %+v", byID)
	}
	if byID["buyer-b"].ErrorMessage == "" {
		t.Fatal("被跳过的收件人应有跳过原因")
	}
	// calls 是发送调用顺序；无会话的买家乙不应被发送。
	calls := sender.sentCalls()
	if len(calls) != 2 || calls[0] != "buyer-a" || calls[1] != "buyer-c" {
		t.Fatalf("发送顺序异常: %v", calls)
	}
}

// TestBatchMessageServiceManualDedup 验证手动模式对买家 ID 去重并逐个查找会话。
func TestBatchMessageServiceManualDedup(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.sessions["buyer-a"] = BatchRecipient{BuyerID: "buyer-a", BuyerName: "买家甲", ChatID: "chat-a"}
	// preview、previewErr 分别是手动模式预览结果与预览错误。
	preview, previewErr := service.Preview(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeManual, Message: "您好", BuyerIDs: []string{"buyer-a", "buyer-a", "buyer-missing", " "}})
	if previewErr != nil {
		t.Fatal(previewErr)
	}
	if preview.TotalCount != 2 || preview.Recipients[0].ChatID != "chat-a" || preview.Recipients[1].ChatID != "" {
		t.Fatalf("手动模式应去重并保留无会话买家，实际：%+v", preview)
	}
}

// TestBatchMessageServiceCreateTooLarge 验证创建时收件人超过上限直接拒绝。
func TestBatchMessageServiceCreateTooLarge(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	// manyRecipients 是 101 名收件人。
	manyRecipients := make([]BatchRecipient, 0, 101)
	// i 是当前待生成的收件人下标。
	for i := 0; i < 101; i++ {
		manyRecipients = append(manyRecipients, BatchRecipient{BuyerID: "buyer-x", ChatID: "chat"})
	}
	repository.resolveByItem["item-1"] = manyRecipients
	// _, createErr 是超限创建的错误；应返回上限错误。
	if _, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"}); !errors.Is(createErr, ErrBatchMessageTooLarge) {
		t.Fatalf("超限创建应返回 ErrBatchMessageTooLarge，实际：%v", createErr)
	}
}

// TestBatchMessageServiceRunStopsOnRisk 验证风控错误立即停止本批次，后续收件人取消。
func TestBatchMessageServiceRunStopsOnRisk(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，按预设行为返回发送结果。
	sender := &fakeBatchSender{behaviors: map[string]error{
		"buyer-b": errors.New("mtop fail_sys_user_validate"),
	}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a"},
		{BuyerID: "buyer-b", ChatID: "chat-b"},
		{BuyerID: "buyer-c", ChatID: "chat-c"},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if createErr != nil {
		t.Fatal(createErr)
	}
	// finished 是等待终态后的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "failed" || finished.SentCount != 1 || finished.FailedCount != 1 || finished.ErrorMessage == "" {
		t.Fatalf("风控停止后终态异常: %+v", finished)
	}
	// byID 是按买家 ID 索引的收件人结果。
	byID := recipientStatusByID(finished)
	if byID["buyer-c"].Status != "cancelled" {
		t.Fatalf("风控停止后后续收件人应取消，实际：%+v", byID["buyer-c"])
	}
	// calls 是发送调用顺序；买家丙不应被发送。
	calls := sender.sentCalls()
	if len(calls) != 2 {
		t.Fatalf("风控停止后不应继续发送，实际调用：%v", calls)
	}
}

// TestBatchMessageServiceRunStopsOnUncertain 验证发送结果不确定时记录 uncertain 并立即停止。
func TestBatchMessageServiceRunStopsOnUncertain(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，按预设行为返回发送结果。
	sender := &fakeBatchSender{behaviors: map[string]error{
		"buyer-a": ErrSendUncertain,
	}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a"},
		{BuyerID: "buyer-b", ChatID: "chat-b"},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if createErr != nil {
		t.Fatal(createErr)
	}
	// finished 是等待终态后的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "failed" {
		t.Fatalf("不确定结果后批次应为 failed，实际：%+v", finished)
	}
	// byID 是按买家 ID 索引的收件人结果。
	byID := recipientStatusByID(finished)
	if byID["buyer-a"].Status != "uncertain" || byID["buyer-b"].Status != "cancelled" {
		t.Fatalf("不确定结果后收件人状态异常: %+v", byID)
	}
	if len(sender.sentCalls()) != 1 {
		t.Fatalf("不确定结果后不应继续发送，实际调用：%v", sender.sentCalls())
	}
}

// TestBatchMessageServiceConsecutiveFailures 验证连续失败 3 次熔断，且成功会清零计数。
func TestBatchMessageServiceConsecutiveFailures(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，按预设行为返回发送结果。
	sender := &fakeBatchSender{behaviors: map[string]error{
		"buyer-a": errors.New("网络超时"),
		"buyer-b": errors.New("网络超时"),
		"buyer-d": errors.New("网络超时"),
		"buyer-e": errors.New("网络超时"),
		"buyer-f": errors.New("网络超时"),
	}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a"},
		{BuyerID: "buyer-b", ChatID: "chat-b"},
		{BuyerID: "buyer-c", ChatID: "chat-c"},
		{BuyerID: "buyer-d", ChatID: "chat-d"},
		{BuyerID: "buyer-e", ChatID: "chat-e"},
		{BuyerID: "buyer-f", ChatID: "chat-f"},
		{BuyerID: "buyer-g", ChatID: "chat-g"},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if createErr != nil {
		t.Fatal(createErr)
	}
	// finished 是等待终态后的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "failed" || finished.SentCount != 1 || finished.FailedCount != 5 {
		t.Fatalf("熔断后终态异常: %+v", finished)
	}
	// byID 是按买家 ID 索引的收件人结果。
	byID := recipientStatusByID(finished)
	if byID["buyer-g"].Status != "cancelled" {
		t.Fatalf("熔断后剩余收件人应取消，实际：%+v", byID["buyer-g"])
	}
	if len(sender.sentCalls()) != 6 {
		t.Fatalf("熔断前应发送 6 人，实际调用：%v", sender.sentCalls())
	}
}

// TestBatchMessageServiceCancel 验证运行中取消：发送 goroutine 停止，剩余收件人取消，终态为 cancelled。
func TestBatchMessageServiceCancel(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带可阻塞间隔等待的测试服务。
	service, serviceErr := NewBatchMessageService(repository, sender, context.Background())
	if serviceErr != nil {
		t.Fatal(serviceErr)
	}
	// release 是放行间隔等待的通道。
	release := make(chan struct{})
	// sleep 是阻塞到 release 关闭或 Context 取消的间隔等待。
	service.sleep = func(ctx context.Context, _ time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	}
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a"},
		{BuyerID: "buyer-b", ChatID: "chat-b"},
		{BuyerID: "buyer-c", ChatID: "chat-c"},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if createErr != nil {
		t.Fatal(createErr)
	}
	// 等待第一人发送完成（轮询发送调用记录）。
	for i := 0; i < 100; i++ {
		if len(sender.sentCalls()) >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(sender.sentCalls()) != 1 {
		t.Fatalf("取消前应已发送 1 人，实际调用：%v", sender.sentCalls())
	}
	if // cancelErr 是取消批次的错误。
	cancelErr := service.Cancel(ctx, 1, "acc1", batch.ID); cancelErr != nil {
		t.Fatal(cancelErr)
	}
	// finished 是等待终态后的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "cancelled" || finished.SentCount != 1 {
		t.Fatalf("取消后终态异常: %+v", finished)
	}
	// byID 是按买家 ID 索引的收件人结果。
	byID := recipientStatusByID(finished)
	if byID["buyer-b"].Status != "cancelled" || byID["buyer-c"].Status != "cancelled" {
		t.Fatalf("取消后剩余收件人应取消，实际：%+v", byID)
	}
	if // recancelErr 是重复取消已终态批次的错误；应返回不可取消错误。
	recancelErr := service.Cancel(ctx, 1, "acc1", batch.ID); !errors.Is(recancelErr, ErrBatchMessageNotCancellable) {
		t.Fatalf("重复取消应返回 ErrBatchMessageNotCancellable，实际：%v", recancelErr)
	}
}

// TestBatchMessageServiceStaleRunningRepair 验证读取残留 running 批次时修复为 interrupted。
func TestBatchMessageServiceStaleRunningRepair(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带立即返回间隔等待的测试服务。
	service := newTestBatchService(t, repository, sender)
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	// staleBatch 是直接写入内存的残留 running 批次（无运行中 goroutine）。
	staleBatch := BatchMessage{ID: "bm_stale00000001", CookieID: "acc1", Mode: "item", Status: "running", TotalCount: 1}
	repository.batches[staleBatch.ID] = staleBatch
	// got、getErr 分别是读取后修复的批次与读取错误。
	got, getErr := service.Get(ctx, 1, "acc1", staleBatch.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got.Status != "interrupted" {
		t.Fatalf("残留 running 批次读取时应修复为 interrupted，实际：%s", got.Status)
	}
}

// TestBatchMessageServiceClose 验证关闭取消运行中批次并等待收束，关闭后不再接受新批次。
func TestBatchMessageServiceClose(t *testing.T) {
	// repository、sender 是内存仓储与替身发送器。
	repository := newFakeBatchRepository()
	// sender 是替身发送器，默认全部发送成功。
	sender := &fakeBatchSender{behaviors: map[string]error{}}
	// service 是带可阻塞间隔等待的测试服务。
	service, serviceErr := NewBatchMessageService(repository, sender, context.Background())
	if serviceErr != nil {
		t.Fatal(serviceErr)
	}
	// release 是放行间隔等待的通道。
	release := make(chan struct{})
	// sleep 是阻塞到 release 关闭或 Context 取消的间隔等待。
	service.sleep = func(ctx context.Context, _ time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	}
	// ctx 是本测试全部服务调用共用的上下文。
	ctx := context.Background()
	repository.resolveByItem["item-1"] = []BatchRecipient{
		{BuyerID: "buyer-a", ChatID: "chat-a"},
		{BuyerID: "buyer-b", ChatID: "chat-b"},
	}
	// batch、createErr 分别是创建的批次与创建错误。
	batch, createErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"})
	if createErr != nil {
		t.Fatal(createErr)
	}
	// 等待第一人发送完成。
	for i := 0; i < 100; i++ {
		if len(sender.sentCalls()) >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if // closeErr 是关闭服务的错误。
	closeErr := service.Close(ctx); closeErr != nil {
		t.Fatal(closeErr)
	}
	// finished 是关闭后等待终态的批次。
	finished := waitBatchTerminal(t, service, batch.ID)
	if finished.Status != "interrupted" {
		t.Fatalf("服务关闭后批次应为 interrupted，实际：%+v", finished)
	}
	if // secondCloseErr 是重复关闭的错误；应直接返回空。
	secondCloseErr := service.Close(ctx); secondCloseErr != nil {
		t.Fatalf("重复关闭应返回空，实际：%v", secondCloseErr)
	}
	// _, afterCloseErr 是关闭后创建的错误；应返回服务已关闭错误。
	if _, afterCloseErr := service.Create(ctx, 1, "acc1", BatchMessageCreateInput{Mode: BatchMessageModeItem, ItemID: "item-1", Message: "您好"}); afterCloseErr == nil {
		t.Fatal("关闭后创建应返回错误")
	}
}

// TestBatchMessageRiskMarkers 验证风控标记匹配：小写匹配，与 mtop 标记集合一致。
func TestBatchMessageRiskMarkers(t *testing.T) {
	// riskErrors 是应识别为风控的错误文本。
	riskErrors := []string{
		"RGV587",
		"fail_sys_user_validate",
		"FAIL_SYS_USER_VALIDATE",
		"punish",
		"captcha required",
		"x5secdata missing",
		"聊天消息发送失败: rgv587 风控",
	}
	// text 是当前待判定的风控错误文本。
	for _, text := range riskErrors {
		if !isBatchRiskVerificationErr(errors.New(text)) {
			t.Fatalf("错误文本 %q 应识别为风控", text)
		}
	}
	// safeErrors 是不应识别为风控的错误文本。
	safeErrors := []string{"网络超时", "账号当前离线", ""}
	// text 是当前待判定的非风控错误文本。
	for _, text := range safeErrors {
		if isBatchRiskVerificationErr(errors.New(text)) {
			t.Fatalf("错误文本 %q 不应识别为风控", text)
		}
	}
	if isBatchRiskVerificationErr(nil) {
		t.Fatal("空错误不应识别为风控")
	}
}
