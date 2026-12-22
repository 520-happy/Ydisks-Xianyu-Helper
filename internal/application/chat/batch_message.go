package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// BatchMessageModeItem 是按商品选择收件人。
	BatchMessageModeItem = "item"
	// BatchMessageModeManual 是手动勾选收件人。
	BatchMessageModeManual = "manual"
	// BatchMessageModeReceipt 是按收货状态选择收件人。
	BatchMessageModeReceipt = "receipt"
	// BatchMessageReceiptReceived 是已收货筛选：有已完成订单且无进行中订单的买家。
	BatchMessageReceiptReceived = "received"
	// BatchMessageReceiptNotReceived 是未收货筛选：有进行中订单的买家。
	BatchMessageReceiptNotReceived = "not_received"
	// MaxBatchRecipients 是单批次收件人上限；超过时创建直接拒绝，不静默截断。
	MaxBatchRecipients = 100
	// DefaultBatchDelaySeconds 是相邻两次发送之间的默认间隔秒数。
	DefaultBatchDelaySeconds = 5
	// MinBatchDelaySeconds 是发送间隔下限；低于下限按此值钳制。
	MinBatchDelaySeconds = 2
	// MaxBatchDelaySeconds 是发送间隔上限；高于上限按此值钳制。
	MaxBatchDelaySeconds = 30
	// MaxBatchMessageRunes 是批量消息内容的最大字符数，与聊天发送的 2000 字上限一致。
	MaxBatchMessageRunes = 2000
	// MaxConsecutiveBatchFailures 是连续失败熔断阈值；达到后停止本批次。
	MaxConsecutiveBatchFailures = 3
)

var (
	// ErrBatchMessageForbidden 表示当前用户无权操作指定账号。
	ErrBatchMessageForbidden = errors.New("无权限操作该账号")
	// ErrBatchMessageInvalidInput 表示批量消息创建或预览输入无效。
	ErrBatchMessageInvalidInput = errors.New("批量消息输入无效")
	// ErrBatchMessageTooLarge 表示解析出的收件人超过单批次上限。
	ErrBatchMessageTooLarge = errors.New("收件人超过单批次上限")
	// ErrBatchMessageNotFound 表示指定账号下找不到批量消息批次。
	ErrBatchMessageNotFound = errors.New("批量消息批次不存在")
	// ErrBatchMessageNotCancellable 表示批次已处于终态，无法取消。
	ErrBatchMessageNotCancellable = errors.New("批量消息批次已结束，无法取消")
)

// BatchRecipient 是批量消息的收件人候选：一个买家及其可发送会话。
type BatchRecipient struct {
	// BuyerID 是账号范围内的买家平台标识。
	BuyerID string
	// BuyerName 是买家展示昵称（无会话时可能为空）。
	BuyerName string
	// ChatID 是可发送的会话 ID；为空表示该买家当前无可见会话，发送时跳过。
	ChatID string
	// OrderCount 是该买家符合筛选条件的订单数；手动模式为 0。
	OrderCount int
}

// HasSession 判断该收件人是否有可发送的会话。
func (recipient BatchRecipient) HasSession() bool { return recipient.ChatID != "" }

// BatchMessageRecipient 是批量消息单个收件人的发送结果。
type BatchMessageRecipient struct {
	// BuyerID 是收件买家 ID。
	BuyerID string
	// ChatID 是发送目标会话 ID；为空表示发送时无会话而跳过。
	ChatID string
	// BuyerName 是收件买家昵称快照。
	BuyerName string
	// Status 是收件人状态：pending / sent / failed / skipped / cancelled / uncertain。
	Status string
	// ErrorMessage 是该收件人的失败或跳过原因。
	ErrorMessage string
	// SentAt 是发送成功时的毫秒时间戳，0 表示未发送。
	SentAt int64
}

// BatchMessage 是批量消息批次的应用层模型。
type BatchMessage struct {
	// ID 是批次主键，形如 bm_ + 16 位十六进制随机串。
	ID string
	// CookieID 是批次所属账号。
	CookieID string
	// Mode 是收件人选择模式：item / manual / receipt。
	Mode string
	// ItemID 是按商品模式的商品 ID（可选收货筛选也用它），其余模式为空。
	ItemID string
	// ReceiptFilter 是按收货模式的筛选：received / not_received，其余模式为空。
	ReceiptFilter string
	// Message 是群发的文本内容。
	Message string
	// DelaySeconds 是相邻两次发送之间的间隔秒数。
	DelaySeconds int
	// Status 是批次状态：pending / running / completed / completed_with_failures / failed / cancelled / interrupted。
	Status string
	// TotalCount 是收件人总数。
	TotalCount int
	// SentCount 是已发送成功的收件人数。
	SentCount int
	// FailedCount 是发送失败的收件人数。
	FailedCount int
	// SkippedCount 是被跳过的收件人数。
	SkippedCount int
	// ErrorMessage 是批次级失败原因（成功或取消时为空）。
	ErrorMessage string
	// CreatedAt / UpdatedAt / StartedAt / FinishedAt 是毫秒时间戳，0 表示未发生。
	CreatedAt  int64
	UpdatedAt  int64
	StartedAt  int64
	FinishedAt int64
	// Recipients 是批次的收件人列表；列表接口不填充。
	Recipients []BatchMessageRecipient
}

// BatchMessageCreateInput 是创建批量消息的输入。
type BatchMessageCreateInput struct {
	// Mode 是收件人选择模式：item / manual / receipt。
	Mode string
	// ItemID 是按商品模式的商品 ID；按收货模式为可选商品过滤。
	ItemID string
	// ReceiptFilter 是按收货模式的筛选：received / not_received。
	ReceiptFilter string
	// Message 是群发的文本内容。
	Message string
	// DelaySeconds 是发送间隔秒数；0 表示使用默认值，越界时钳制到 [2, 30]。
	DelaySeconds int
	// BuyerIDs 是手动模式勾选的买家 ID 列表。
	BuyerIDs []string
}

// BatchPreviewResult 是收件人预览结果。
type BatchPreviewResult struct {
	// Recipients 是解析出的收件人（不超过上限）。
	Recipients []BatchRecipient
	// TotalCount 是解析出的收件人总数（含被上限截掉的部分）。
	TotalCount int
	// Capped 表示收件人总数超过单批次上限，列表已被截断。
	Capped bool
}

// BatchMessageRepository 定义批量消息用例所需的最小归属与持久化能力。
type BatchMessageRepository interface {
	// AccountOwned 判断账号是否属于指定用户，不读取账号凭证。
	AccountOwned(ctx context.Context, userID int64, cookieID string) (bool, error)
	// Create 在一个事务内写入批次及其收件人；批次初始状态为 pending。
	Create(ctx context.Context, batch BatchMessage, recipients []BatchMessageRecipient) error
	// Get 读取指定账号下的批次及其全部收件人；找不到返回 ErrBatchMessageNotFound。
	Get(ctx context.Context, cookieID, batchID string) (BatchMessage, []BatchMessageRecipient, error)
	// List 返回指定账号最近的批次（按创建时间倒序），limit<=0 时默认 20。
	List(ctx context.Context, cookieID string, limit int) ([]BatchMessage, error)
	// MarkRunning 把批次置为 running 并记录开始时间；仅当状态仍为 pending 时生效。
	MarkRunning(ctx context.Context, batchID string) error
	// UpdateCounts 更新批次的发送计数（sent/failed/skipped）。
	UpdateCounts(ctx context.Context, batchID string, sent, failed, skipped int) error
	// MarkFinished 把批次置为终态并记录结束时间与批次级错误信息。
	MarkFinished(ctx context.Context, batchID, status, errorMessage string) error
	// UpdateRecipient 更新单个收件人的状态、错误信息与发送时间。
	UpdateRecipient(ctx context.Context, batchID, buyerID, status, errorMessage string, sentAt int64) error
	// CancelPending 把批次内尚未发送的收件人全部置为 cancelled；返回受影响行数。
	CancelPending(ctx context.Context, batchID string) (int64, error)
	// ResolveByItem 返回购买过指定商品的去重买家（排除已取消与退款中订单）。
	ResolveByItem(ctx context.Context, cookieID, itemID string) ([]BatchRecipient, error)
	// ResolveByReceipt 按收货状态返回买家；itemID 不为空时仅统计该商品。
	ResolveByReceipt(ctx context.Context, cookieID, receiptFilter, itemID string) ([]BatchRecipient, error)
	// ListBuyers 返回某账号下全部有可见会话的买家（按最近消息倒序），供手动选择使用。
	ListBuyers(ctx context.Context, cookieID string) ([]BatchRecipient, error)
	// FindSession 查找某买家最适合发送的会话；无可见会话时 ok=false。
	FindSession(ctx context.Context, cookieID, buyerID, itemID string) (chatID, buyerName string, ok bool, err error)
}

// BatchMessageSender 定义批量消息发送依赖的最小聊天发送能力；
// 由聊天 Service 的 SendText 实现，复用已有账号运行时发送路径与 MTOP 节流。
type BatchMessageSender interface {
	// SendText 创建并发送一条文字消息；返回的错误语义与聊天 Service 一致。
	SendText(ctx context.Context, input OutgoingInput) (*Message, error)
}

// BatchMessageService 编排批量消息的授权、收件人解析、异步发送与取消。
//
// 并发与生命周期：每个运行中的批次由一个 goroutine 拥有，所有权属于本服务；
// 运行中批次的取消函数登记在 running 映射中（mu 保护），Create 注册后启动；
// 每批次的运行 Context 由服务级 Context 派生，服务级 Context 由进程生命周期 Context 派生，
// 用户取消只取消单批次 Context，服务关闭或进程关闭则取消服务级 Context；
// wg 等待全部运行中批次收束，Close 幂等，取消全部批次并等待其退出。
type BatchMessageService struct {
	// repository 保存批次与收件人的归属和持久化端口。
	repository BatchMessageRepository
	// sender 保存复用聊天发送路径的发送端口。
	sender BatchMessageSender
	// lifecycleCtx 是进程生命周期 Context；服务级 Context 由它派生，关闭时终止发送。
	lifecycleCtx context.Context
	// serviceCtx 是服务级 Context；Close 时取消，区分用户取消（cancelled）与服务关闭（interrupted）。
	serviceCtx context.Context
	// serviceCancel 是服务级 Context 的取消函数，仅 Close 调用。
	serviceCancel context.CancelFunc
	// sleep 是发送间隔等待函数；默认等待计时器或 Context 取消，测试可注入立即返回的实现。
	sleep func(ctx context.Context, delay time.Duration) error
	// mu 保护 running 与 stopped；锁内不执行任何 I/O。
	mu sync.Mutex
	// running 保存运行中批次 ID 到其取消函数的映射。
	running map[string]context.CancelFunc
	// wg 等待全部运行中批次 goroutine 收束。
	wg sync.WaitGroup
	// stopped 表示服务已关闭；关闭后不再接受新批次。
	stopped bool
}

// NewBatchMessageService 创建批量消息服务并校验必需端口；
// lifecycleCtx 为空时退化为 context.Background()，发送仍可取消（用户取消与 Close）。
func NewBatchMessageService(repository BatchMessageRepository, sender BatchMessageSender, lifecycleCtx context.Context) (*BatchMessageService, error) {
	if repository == nil {
		return nil, errors.New("批量消息仓储端口不能为空")
	}
	if sender == nil {
		return nil, errors.New("批量消息发送端口不能为空")
	}
	if lifecycleCtx == nil {
		lifecycleCtx = context.Background()
	}
	// serviceCtx、serviceCancel 分别是服务级 Context 与取消函数；Close 时取消全部运行中批次。
	serviceCtx, serviceCancel := context.WithCancel(lifecycleCtx)
	// service 是完成装配的批量消息服务。
	service := &BatchMessageService{
		repository:    repository,
		sender:        sender,
		lifecycleCtx:  lifecycleCtx,
		serviceCtx:    serviceCtx,
		serviceCancel: serviceCancel,
		running:       make(map[string]context.CancelFunc),
	}
	service.sleep = sleepWithContext
	return service, nil
}

// sleepWithContext 等待指定间隔；Context 取消时提前返回其错误。
func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	// timer 是发送间隔计时器。
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Start 是生命周期启动端口；批量发送按创建请求按需启动，此处不做任何事。
func (service *BatchMessageService) Start(_ context.Context) error { return nil }

// Close 取消全部运行中批次并等待其收束；可重复调用，第二次直接返回。
func (service *BatchMessageService) Close(ctx context.Context) error {
	service.mu.Lock()
	if !service.stopped {
		service.stopped = true
		// serviceCancel 取消服务级 Context，全部运行中批次的运行 Context 随之取消，终态为 interrupted。
		service.serviceCancel()
	}
	service.mu.Unlock()
	// done 是全部批次 goroutine 收束的信号。
	done := make(chan struct{})
	go func() {
		service.wg.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// authorize 校验用户对账号的访问权；未授权返回 ErrBatchMessageForbidden。
func (service *BatchMessageService) authorize(ctx context.Context, userID int64, cookieID string) error {
	// accountOwned 和 accountErr 保存不读取凭证的账号归属检查结果。
	accountOwned, accountErr := service.repository.AccountOwned(ctx, userID, cookieID)
	if accountErr != nil {
		return accountErr
	}
	if !accountOwned {
		return ErrBatchMessageForbidden
	}
	return nil
}

// ListBuyers 校验授权后返回账号下可手动选择的买家列表。
func (service *BatchMessageService) ListBuyers(ctx context.Context, userID int64, cookieID string) ([]BatchRecipient, error) {
	// normalizedCookieID 是去除边界空白后的稳定业务标识。
	normalizedCookieID := strings.TrimSpace(cookieID)
	if service == nil || service.repository == nil {
		return nil, errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return nil, ErrBatchMessageForbidden
	}
	// err 是买家列表的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return nil, err
	}
	return service.repository.ListBuyers(ctx, normalizedCookieID)
}

// Preview 校验授权与输入后解析收件人，不发送任何消息；
// 超过上限时只返回前 100 名并置 Capped=true。
func (service *BatchMessageService) Preview(ctx context.Context, userID int64, cookieID string, input BatchMessageCreateInput) (BatchPreviewResult, error) {
	// normalizedCookieID 是去除边界空白后的稳定业务标识。
	normalizedCookieID := strings.TrimSpace(cookieID)
	if service == nil || service.repository == nil {
		return BatchPreviewResult{}, errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return BatchPreviewResult{}, ErrBatchMessageForbidden
	}
	// normalizedInput 是规范化后的创建输入。
	normalizedInput, err := normalizeBatchMessageInput(input)
	if err != nil {
		return BatchPreviewResult{}, err
	}
	// err 是收件人预览的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return BatchPreviewResult{}, err
	}
	// recipients 是按模式解析出的全部收件人。
	recipients, err := service.resolveRecipients(ctx, normalizedCookieID, normalizedInput)
	if err != nil {
		return BatchPreviewResult{}, err
	}
	// result 是截断后的预览结果。
	result := BatchPreviewResult{TotalCount: len(recipients)}
	if len(recipients) > MaxBatchRecipients {
		result.Capped = true
		result.Recipients = recipients[:MaxBatchRecipients]
	} else {
		result.Recipients = recipients
	}
	return result, nil
}

// Create 校验授权与输入、解析收件人、持久化 pending 批次并启动后台发送；
// 收件人超过上限时直接拒绝，不静默截断；调用立即返回批次摘要，发送在后台进行。
func (service *BatchMessageService) Create(ctx context.Context, userID int64, cookieID string, input BatchMessageCreateInput) (BatchMessage, error) {
	// normalizedCookieID 是去除边界空白后的稳定业务标识。
	normalizedCookieID := strings.TrimSpace(cookieID)
	if service == nil || service.repository == nil || service.sender == nil {
		return BatchMessage{}, errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return BatchMessage{}, ErrBatchMessageForbidden
	}
	// normalizedInput 是规范化后的创建输入。
	normalizedInput, err := normalizeBatchMessageInput(input)
	if err != nil {
		return BatchMessage{}, err
	}
	// err 是创建批次的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return BatchMessage{}, err
	}
	// recipients 是按模式解析出的全部收件人。
	recipients, err := service.resolveRecipients(ctx, normalizedCookieID, normalizedInput)
	if err != nil {
		return BatchMessage{}, err
	}
	if len(recipients) == 0 {
		return BatchMessage{}, fmt.Errorf("%w：没有可发送的买家", ErrBatchMessageInvalidInput)
	}
	if len(recipients) > MaxBatchRecipients {
		return BatchMessage{}, fmt.Errorf("%w：共 %d 人，上限 %d 人", ErrBatchMessageTooLarge, len(recipients), MaxBatchRecipients)
	}
	// batchID 是本次创建的批次主键。
	batchID, err := newBatchMessageID()
	if err != nil {
		return BatchMessage{}, err
	}
	// now 是本次创建的毫秒时间戳；仓储层写入时会再次取当前时间，两者相差不足 1 毫秒。
	now := time.Now().UnixMilli()
	// batch 是待持久化的批次；初始状态 pending，计数为 0。
	batch := BatchMessage{
		ID: batchID, CookieID: normalizedCookieID, Mode: normalizedInput.Mode,
		ItemID: normalizedInput.ItemID, ReceiptFilter: normalizedInput.ReceiptFilter,
		Message: normalizedInput.Message, DelaySeconds: normalizedInput.DelaySeconds,
		Status: "pending", TotalCount: len(recipients), CreatedAt: now, UpdatedAt: now,
	}
	// dbRecipients 是待持久化的收件人行（初始 pending）。
	dbRecipients := make([]BatchMessageRecipient, 0, len(recipients))
	// recipient 是当前待持久化的收件人候选。
	for _, recipient := range recipients {
		dbRecipients = append(dbRecipients, BatchMessageRecipient{
			BuyerID: recipient.BuyerID, ChatID: recipient.ChatID, BuyerName: recipient.BuyerName,
			Status: "pending",
		})
	}
	// err 是批次与收件人持久化失败原因；失败即不启动发送。
	if err := service.repository.Create(ctx, batch, dbRecipients); err != nil {
		return BatchMessage{}, err
	}
	batch.Recipients = dbRecipients
	// started 表示后台发送 goroutine 是否已登记；服务已关闭时不启动发送。
	started := service.startRunner(batch, dbRecipients)
	if !started {
		// markErr 是服务关闭后把批次置为失败的持久化错误；忽略它，创建失败本身已返回。
		_ = service.repository.MarkFinished(ctx, batchID, "failed", "服务已关闭，批次未发送")
		return BatchMessage{}, errors.New("批量消息服务已关闭")
	}
	return batch, nil
}

// startRunner 在运行映射中登记批次取消函数并启动后台发送 goroutine；
// 服务已关闭时返回 false，调用方负责把批次置为失败。
func (service *BatchMessageService) startRunner(batch BatchMessage, recipients []BatchMessageRecipient) bool {
	service.mu.Lock()
	if service.stopped {
		service.mu.Unlock()
		return false
	}
	// runCtx 是本批次的运行 Context，由服务级 Context 派生；用户取消只取消它，服务关闭取消其父级。
	runCtx, cancel := context.WithCancel(service.serviceCtx)
	service.running[batch.ID] = cancel
	service.wg.Add(1)
	service.mu.Unlock()
	go service.runBatch(runCtx, batch, recipients)
	return true
}

// Get 校验授权后返回批次及其收件人；
// 运行中但已不在运行映射里的批次视为进程重启后残留，读取时修复为 interrupted。
func (service *BatchMessageService) Get(ctx context.Context, userID int64, cookieID, batchID string) (BatchMessage, error) {
	// normalizedCookieID、normalizedBatchID 是去除边界空白后的稳定业务标识。
	normalizedCookieID, normalizedBatchID := strings.TrimSpace(cookieID), strings.TrimSpace(batchID)
	if service == nil || service.repository == nil {
		return BatchMessage{}, errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" || normalizedBatchID == "" {
		return BatchMessage{}, ErrBatchMessageForbidden
	}
	// err 是读取批次详情的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return BatchMessage{}, err
	}
	// batch、recipients 是当前查询出的批次与收件人。
	batch, recipients, err := service.repository.Get(ctx, normalizedCookieID, normalizedBatchID)
	if err != nil {
		if errors.Is(err, ErrBatchMessageNotFound) {
			return BatchMessage{}, err
		}
		return BatchMessage{}, err
	}
	batch.Recipients = recipients
	if batch.Status == "running" && !service.isRunning(batch.ID) {
		// repairErr 是残留运行态修复失败原因；忽略它，只返回修复后的状态。
		_ = service.repository.MarkFinished(ctx, batch.ID, "interrupted", "进程重启后批次未继续发送")
		batch.Status = "interrupted"
		batch.ErrorMessage = "进程重启后批次未继续发送"
	}
	return batch, nil
}

// List 校验授权后返回账号最近的批次（不含收件人明细）。
func (service *BatchMessageService) List(ctx context.Context, userID int64, cookieID string, limit int) ([]BatchMessage, error) {
	// normalizedCookieID 是去除边界空白后的稳定业务标识。
	normalizedCookieID := strings.TrimSpace(cookieID)
	if service == nil || service.repository == nil {
		return nil, errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return nil, ErrBatchMessageForbidden
	}
	// err 是最近批次的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return nil, err
	}
	return service.repository.List(ctx, normalizedCookieID, limit)
}

// Cancel 取消指定批次：运行中时取消其发送 goroutine（由 goroutine 收尾置为 cancelled）；
// 尚未开始时直接在库里置为 cancelled；已终态返回 ErrBatchMessageNotCancellable；
// 运行中但运行映射里已无记录时视为残留，按用户取消置为 cancelled。
func (service *BatchMessageService) Cancel(ctx context.Context, userID int64, cookieID, batchID string) error {
	// normalizedCookieID、normalizedBatchID 是去除边界空白后的稳定业务标识。
	normalizedCookieID, normalizedBatchID := strings.TrimSpace(cookieID), strings.TrimSpace(batchID)
	if service == nil || service.repository == nil {
		return errors.New("批量消息服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" || normalizedBatchID == "" {
		return ErrBatchMessageForbidden
	}
	// err 是取消批次的账号归属校验失败原因。
	if err := service.authorize(ctx, userID, normalizedCookieID); err != nil {
		return err
	}
	// batch 是当前批次的最新状态。
	batch, _, err := service.repository.Get(ctx, normalizedCookieID, normalizedBatchID)
	if err != nil {
		return err
	}
	switch batch.Status {
	case "pending":
		// cancelErr 是取消待发送收件人的持久化错误。
		if _, cancelErr := service.repository.CancelPending(ctx, batch.ID); cancelErr != nil {
			return cancelErr
		}
		return service.repository.MarkFinished(ctx, batch.ID, "cancelled", "")
	case "running":
		service.mu.Lock()
		// cancel 是运行中批次的取消函数；不存在表示残留运行态。
		cancel, ok := service.running[batch.ID]
		service.mu.Unlock()
		if ok && cancel != nil {
			cancel()
			return nil
		}
		// 残留运行态：运行 goroutine 已不存在，直接按用户取消收尾。
		if _, cancelErr := service.repository.CancelPending(ctx, batch.ID); cancelErr != nil {
			return cancelErr
		}
		return service.repository.MarkFinished(ctx, batch.ID, "cancelled", "")
	default:
		return ErrBatchMessageNotCancellable
	}
}

// isRunning 判断指定批次是否在运行映射中。
func (service *BatchMessageService) isRunning(batchID string) bool {
	service.mu.Lock()
	defer service.mu.Unlock()
	// cancel 是运行中批次的取消函数；存在即表示仍在运行。
	_, ok := service.running[batchID]
	return ok
}

// normalizeBatchMessageInput 校验并规范化创建输入：消息非空且不超过 2000 字，
// 模式与筛选值合法，发送间隔钳制到 [2, 30]（0 表示默认值 5 秒）。
func normalizeBatchMessageInput(input BatchMessageCreateInput) (BatchMessageCreateInput, error) {
	// normalized 是规范化后的创建输入。
	normalized := BatchMessageCreateInput{
		Mode:          strings.TrimSpace(input.Mode),
		ItemID:        strings.TrimSpace(input.ItemID),
		ReceiptFilter: strings.TrimSpace(input.ReceiptFilter),
		Message:       strings.TrimSpace(input.Message),
		DelaySeconds:  input.DelaySeconds,
		BuyerIDs:      input.BuyerIDs,
	}
	if normalized.Message == "" {
		return BatchMessageCreateInput{}, fmt.Errorf("%w：消息内容不能为空", ErrBatchMessageInvalidInput)
	}
	if utf8.RuneCountInString(normalized.Message) > MaxBatchMessageRunes {
		return BatchMessageCreateInput{}, fmt.Errorf("%w：消息不能超过 %d 字", ErrBatchMessageInvalidInput, MaxBatchMessageRunes)
	}
	switch normalized.Mode {
	case BatchMessageModeItem:
		if normalized.ItemID == "" {
			return BatchMessageCreateInput{}, fmt.Errorf("%w：按商品发送必须指定商品", ErrBatchMessageInvalidInput)
		}
	case BatchMessageModeManual:
		if len(normalized.BuyerIDs) == 0 {
			return BatchMessageCreateInput{}, fmt.Errorf("%w：手动选择至少需要一个买家", ErrBatchMessageInvalidInput)
		}
	case BatchMessageModeReceipt:
		if normalized.ReceiptFilter != BatchMessageReceiptReceived && normalized.ReceiptFilter != BatchMessageReceiptNotReceived {
			return BatchMessageCreateInput{}, fmt.Errorf("%w：收货筛选值无效", ErrBatchMessageInvalidInput)
		}
	default:
		return BatchMessageCreateInput{}, fmt.Errorf("%w：未知的收件人选择模式", ErrBatchMessageInvalidInput)
	}
	if normalized.DelaySeconds <= 0 {
		normalized.DelaySeconds = DefaultBatchDelaySeconds
	}
	if normalized.DelaySeconds < MinBatchDelaySeconds {
		normalized.DelaySeconds = MinBatchDelaySeconds
	}
	if normalized.DelaySeconds > MaxBatchDelaySeconds {
		normalized.DelaySeconds = MaxBatchDelaySeconds
	}
	return normalized, nil
}

// resolveRecipients 按模式解析收件人；手动模式对买家 ID 去重并逐个查找会话。
func (service *BatchMessageService) resolveRecipients(ctx context.Context, cookieID string, input BatchMessageCreateInput) ([]BatchRecipient, error) {
	switch input.Mode {
	case BatchMessageModeItem:
		return service.repository.ResolveByItem(ctx, cookieID, input.ItemID)
	case BatchMessageModeReceipt:
		return service.repository.ResolveByReceipt(ctx, cookieID, input.ReceiptFilter, input.ItemID)
	case BatchMessageModeManual:
		// seen 是已出现的买家 ID 集合，用于去重。
		seen := make(map[string]struct{})
		// recipients 是去重后的收件人列表。
		recipients := make([]BatchRecipient, 0, len(input.BuyerIDs))
		// buyerID 是当前待去重的手动选择买家标识。
		for _, buyerID := range input.BuyerIDs {
			// normalizedBuyerID 是去除边界空白后的买家 ID。
			normalizedBuyerID := strings.TrimSpace(buyerID)
			if normalizedBuyerID == "" {
				continue
			}
			// dup 表示该买家标识已在本次选择中出现过。
			if _, dup := seen[normalizedBuyerID]; dup {
				continue
			}
			seen[normalizedBuyerID] = struct{}{}
			// chatID、buyerName 是该买家的会话查找结果；无会话时 ChatID 为空，发送时跳过。
			chatID, buyerName, _, err := service.repository.FindSession(ctx, cookieID, normalizedBuyerID, "")
			if err != nil {
				return nil, err
			}
			recipients = append(recipients, BatchRecipient{BuyerID: normalizedBuyerID, BuyerName: buyerName, ChatID: chatID})
		}
		return recipients, nil
	default:
		return nil, fmt.Errorf("%w：未知的收件人选择模式", ErrBatchMessageInvalidInput)
	}
}

// runBatch 是单个批次的后台发送 goroutine 体；
// 先在运行映射中登记（Create 已登记），再把库状态置为 running，避免读取时误判为残留；
// 逐个发送，每次发送后更新计数；发送结果不确定、风控验证、账号离线或发送服务未启用时
// 立即停止本批次，普通失败继续下一人，连续失败 3 次熔断；
// 用户取消或进程关闭时剩余收件人置为 cancelled，终态按取消方区分为 cancelled 或 interrupted。
func (service *BatchMessageService) runBatch(runCtx context.Context, batch BatchMessage, recipients []BatchMessageRecipient) {
	defer service.wg.Done()
	defer func() {
		service.mu.Lock()
		delete(service.running, batch.ID)
		service.mu.Unlock()
	}()
	// markErr 是把批次置为 running 的持久化错误；仅当状态已非 pending 时放弃发送。
	if markErr := service.repository.MarkRunning(context.Background(), batch.ID); markErr != nil {
		if errors.Is(markErr, ErrBatchMessageNotFound) {
			return
		}
		// finishErr 是运行态写入失败后把批次置为 failed 的持久化错误；忽略它，只停止发送。
		_ = service.repository.MarkFinished(context.Background(), batch.ID, "failed", markErr.Error())
		return
	}
	// sent、failed、skipped 是本次发送的计数。
	sent, failed, skipped := 0, 0, 0
	// consecutiveFailures 是连续失败计数；成功一次即清零。
	consecutiveFailures := 0
	// stopReason 是提前停止的原因；为空表示正常跑完。
	stopReason := ""
	// delay 是相邻两次发送之间的间隔。
	delay := time.Duration(batch.DelaySeconds) * time.Second
	// index、recipient 是当前待发送收件人的下标与收件人。
	for index, recipient := range recipients {
		if runCtx.Err() != nil {
			stopReason = batchCancelReason(service.serviceCtx)
			break
		}
		if index > 0 {
			// sleepErr 是发送间隔等待被取消的原因；取消时停止本批次。
			if sleepErr := service.sleep(runCtx, delay); sleepErr != nil {
				stopReason = batchCancelReason(service.serviceCtx)
				break
			}
		}
		if recipient.ChatID == "" {
			skipped++
			// updateErr 是跳过收件人状态写入失败原因；忽略它，继续下一人。
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "skipped", "该买家没有可发送的会话", 0)
			// countsErr 是发送计数更新失败原因；忽略它，继续下一人。
			_ = service.repository.UpdateCounts(context.Background(), batch.ID, sent, failed, skipped)
			continue
		}
		// sendErr 是本次发送失败原因；成功时为空。
		sendErr := service.sendOne(runCtx, batch, recipient)
		if sendErr == nil {
			sent++
			consecutiveFailures = 0
			// updateErr 是发送成功收件人状态写入失败原因；忽略它，继续下一人。
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "sent", "", time.Now().UnixMilli())
		} else if errors.Is(sendErr, ErrSendUncertain) {
			// 发送结果不确定时绝不重试，记录 uncertain 并立即停止本批次。
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "uncertain", sendErr.Error(), 0)
			stopReason = "发送结果不确定，已停止（" + sendErr.Error() + "）"
			break
		} else if errors.Is(sendErr, ErrOffline) || errors.Is(sendErr, ErrUnavailable) {
			failed++
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "failed", sendErr.Error(), 0)
			stopReason = "发送服务不可用，已停止（" + sendErr.Error() + "）"
			break
		} else if isBatchRiskVerificationErr(sendErr) {
			failed++
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "failed", sendErr.Error(), 0)
			stopReason = "触发平台风控验证，已停止（" + sendErr.Error() + "）"
			break
		} else {
			failed++
			consecutiveFailures++
			_ = service.repository.UpdateRecipient(context.Background(), batch.ID, recipient.BuyerID, "failed", sendErr.Error(), 0)
			if consecutiveFailures >= MaxConsecutiveBatchFailures {
				stopReason = fmt.Sprintf("连续失败 %d 次，已停止", MaxConsecutiveBatchFailures)
				break
			}
		}
		// countsErr 是发送计数更新失败原因；忽略它，继续下一人。
		_ = service.repository.UpdateCounts(context.Background(), batch.ID, sent, failed, skipped)
	}
	// 提前停止时把尚未发送的收件人置为 cancelled。
	if stopReason != "" {
		// cancelErr 是取消待发送收件人的持久化错误；忽略它，只按终态收尾。
		_, _ = service.repository.CancelPending(context.Background(), batch.ID)
	}
	// countsErr 是最终计数更新失败原因；忽略它，只按终态收尾。
	_ = service.repository.UpdateCounts(context.Background(), batch.ID, sent, failed, skipped)
	// finalStatus、finalError 是批次终态与批次级错误信息。
	finalStatus, finalError := batchFinalStatus(stopReason, sent, failed, skipped)
	// finishErr 是批次终态写入失败原因；忽略它，goroutine 到此收尾。
	_ = service.repository.MarkFinished(context.Background(), batch.ID, finalStatus, finalError)
}

// sendOne 向单个收件人发送批量消息；返回聊天发送端口的原始错误。
func (service *BatchMessageService) sendOne(ctx context.Context, batch BatchMessage, recipient BatchMessageRecipient) error {
	// _, sendErr 分别是发送结果与发送错误；成功时 sendErr 为空。
	_, sendErr := service.sender.SendText(ctx, OutgoingInput{
		Session: Session{
			AccountID:  batch.CookieID,
			ChatID:     recipient.ChatID,
			PeerUserID: recipient.BuyerID,
			PeerName:   recipient.BuyerName,
			ItemID:     batch.ItemID,
		},
		Text: batch.Message,
	})
	return sendErr
}

// batchCancelReason 区分用户取消与服务关闭：服务级 Context 已取消时为 interrupted，否则为 cancelled。
func batchCancelReason(serviceCtx context.Context) string {
	if serviceCtx != nil && serviceCtx.Err() != nil {
		return "interrupted"
	}
	return "cancelled"
}

// batchFinalStatus 按停止原因与计数决定批次终态：
//   - cancelled / interrupted：用户取消或进程关闭；
//   - 其他停止原因：failed；
//   - 正常跑完且无失败无跳过：completed；否则 completed_with_failures。
func batchFinalStatus(stopReason string, sent, failed, skipped int) (status, errorMessage string) {
	switch stopReason {
	case "cancelled":
		return "cancelled", ""
	case "interrupted":
		return "interrupted", "进程关闭，批次未完成"
	case "":
		if failed == 0 && skipped == 0 {
			return "completed", ""
		}
		return "completed_with_failures", ""
	default:
		return "failed", stopReason
	}
}

// isBatchRiskVerificationErr 判断发送错误是否属于平台风控验证；
// 与 mtop.IsRiskVerificationErr 使用相同的字符串标记集合（小写匹配），
// 应用层不得直接依赖 mtop 包，因此在此处按错误文本匹配——
// SendText 的错误经 %v 包装后仍保留原始平台文本，标记不会丢失。
func isBatchRiskVerificationErr(err error) bool {
	if err == nil {
		return false
	}
	// msg 是小写后的错误文本。
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "fail_sys_user_validate") ||
		strings.Contains(msg, "rgv587") ||
		strings.Contains(msg, "punish") ||
		strings.Contains(msg, "captcha") ||
		strings.Contains(msg, "x5secdata")
}

// newBatchMessageID 生成批次主键：bm_ + 16 位十六进制随机串。
func newBatchMessageID() (string, error) {
	// randomBytes 是 8 字节随机数。
	randomBytes := make([]byte, 8)
	// err 是随机数读取失败原因；失败即无法生成批次标识。
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("生成批量消息批次 ID 失败: %w", err)
	}
	return "bm_" + hex.EncodeToString(randomBytes), nil
}
