package chat

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// batchFake 提供纯内存 CAS 和模拟发送，绝不接入真实买家。
type batchFake struct {
	// raw 是每次读写独立解析的 JSON，避免测试共享指针掩盖问题。
	raw string
	// version 单调递增保护任务领取。
	version int64
	// rows 保存候选会话夹具。
	rows []Session
	// owned 可模拟归属撤销。
	owned bool
	// calls 统计模拟投递次数。
	calls int
	// fail 模拟平台风控或未知结果。
	fail error
	// during 在模拟投递中插入暂停或取消。
	during func()
	// conflict 模拟跨进程版本冲突。
	conflict bool
}

// AccountOwned 返回可撤销的本地权限夹具。
func (f *batchFake) AccountOwned(context.Context, int64, string) (bool, error) { return f.owned, nil }

// Candidates 返回本地会话夹具。
func (f *batchFake) Candidates(context.Context, int64, string) ([]Session, error) { return f.rows, nil }

// Load 返回独立 JSON 文档和版本。
func (f *batchFake) Load(context.Context, string) (string, int64, error) {
	return f.raw, f.version, nil
}

// Save 模拟原子版本条件；失败绝不覆盖原文档。
func (f *batchFake) Save(_ context.Context, _ int64, _ string, v int64, raw string) (bool, error) {
	if f.conflict || v != f.version {
		return false, nil
	}
	f.raw = raw
	f.version++
	return true, nil
}

// Accounts 为生命周期测试提供一个本地账号。
func (f *batchFake) Accounts(context.Context) (map[string]int64, error) {
	return map[string]int64{"a": 1}, nil
}

// SendText 只记录参数，不请求任何外部平台。
func (f *batchFake) SendText(context.Context, OutgoingInput) (*Message, error) {
	f.calls++
	if f.during != nil {
		f.during()
	}
	return &Message{MessageKey: "mock-message"}, f.fail
}

// batchFixture 创建两个买家及重复会话和不应被纳入的卖家会话。
func batchFixture() (*BatchService, *batchFake) {
	// fake 是每个用例独立的持久化和投递替身。
	fake := &batchFake{owned: true, rows: []Session{{AccountID: "a", ChatID: "c1", PeerUserID: "b1", BuyerUserID: "b1", PeerName: "甲", AccountRole: "seller", ItemID: "item", LastMessageAt: 100}, {AccountID: "a", ChatID: "c2", PeerUserID: "b1", BuyerUserID: "b1", AccountRole: "seller"}, {AccountID: "a", ChatID: "c3", PeerUserID: "b2", BuyerUserID: "b2", AccountRole: "seller"}, {AccountID: "a", ChatID: "c4", PeerUserID: "seller", AccountRole: "buyer"}}}
	return NewBatchService(fake, fake), fake
}

// TestBatchPreviewAndControls 验证冻结、去重、筛选、越权和显式确认状态机。
func TestBatchPreviewAndControls(t *testing.T) {
	// ctx 是测试上下文，全部投递只经过 fake。
	ctx := context.Background()
	// service 和 fake 是独立服务与持久化替身。
	service, fake := batchFixture()
	// state 和 err 是首次预览结果。
	state, err := service.Preview(ctx, 1, "a", BatchFilter{Text: "交易通知"})
	if err != nil || len(state.Tasks[0].Recipients) != 2 {
		t.Fatalf("预览去重失败 %v", err)
	}
	if fake.calls != 0 {
		t.Fatal("预览产生发送")
	}
	// id 指向冻结的唯一任务。
	id := state.Tasks[0].ID
	if _, err = service.Control(ctx, 1, "a", "stale", "confirm"); !errors.Is(err, ErrBatchConflict) {
		t.Fatal("旧预览应拒绝")
	}
	if _, err = service.Preview(ctx, 1, "a", BatchFilter{Text: "重复"}); !errors.Is(err, ErrBatchConflict) {
		t.Fatal("活动任务应阻止重建")
	}
	if _, err = service.Control(ctx, 1, "a", id, "confirm"); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Control(ctx, 1, "a", id, "confirm"); !errors.Is(err, ErrBatchConflict) {
		t.Fatal("重复确认必须拒绝")
	}
	if _, err = service.Control(ctx, 1, "a", id, "pause"); err != nil {
		t.Fatal(err)
	}
	if err = service.Step(ctx, 1, "a"); err != nil || fake.calls != 0 {
		t.Fatal("暂停后不得发送")
	}
	if _, err = service.Control(ctx, 1, "a", id, "resume"); err != nil {
		t.Fatal(err)
	}
	if err = service.Step(ctx, 1, "a"); err != nil || fake.calls != 1 {
		t.Fatal("应发送一条", err)
	}
	if err = service.Step(ctx, 1, "a"); err != nil || fake.calls != 1 {
		t.Fatal("必须执行持久化间隔")
	}
	if _, err = service.Control(ctx, 1, "a", id, "cancel"); err != nil {
		t.Fatal(err)
	}
	// filtered 是本地商品、昵称与时间筛选结果。
	filtered, err := service.Preview(ctx, 1, "a", BatchFilter{Text: "售后", Search: "甲", ItemID: "item", Since: 50, Until: 150})
	if err != nil || len(filtered.Tasks[1].Recipients) != 1 {
		t.Fatal("筛选失败", err)
	}
	fake.owned = false
	if _, err = service.Get(ctx, 2, "a"); !errors.Is(err, ErrSessionForbidden) {
		t.Fatal("权限撤销必须阻断")
	}
}

// TestBatchStopsOnEveryFailure 验证任意平台异常、未知结果和本地持久化冲突均不继续发送。
func TestBatchStopsOnEveryFailure(t *testing.T) {
	// failure 遍历风险、会话失效和平台投递不确定错误。
	for _, failure := range []error{errors.New("RGV587"), ErrOffline, ErrSendUncertain, ErrStatusSave} {
		// service 和 fake 为本轮异常创建独立任务。
		service, fake := batchFixture()
		fake.fail = failure
		// state 是冻结后的任务快照。
		state, err := service.Preview(context.Background(), 1, "a", BatchFilter{Text: "通知"})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "confirm")
		if err = service.Step(context.Background(), 1, "a"); err != nil {
			t.Fatal(err)
		}
		state, _ = service.Get(context.Background(), 1, "a")
		if state.Tasks[0].Status != "needs_review" || fake.calls != 1 {
			t.Fatal("异常没有停止")
		}
		state.NextAt = 0
		// raw 是绕过等待的故障恢复夹具，不改变任务异常状态。
		raw, _ := json.Marshal(state)
		fake.raw = string(raw)
		_ = service.Step(context.Background(), 1, "a")
		if fake.calls != 1 {
			t.Fatal("异常任务被重放")
		}
	}
	// service 和 fake 模拟领取 CAS 失败。
	service, fake := batchFixture()
	// state 保存当前场景的冻结草稿，后续仅用其 ID 控制。
	state, _ := service.Preview(context.Background(), 1, "a", BatchFilter{Text: "通知"})
	_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "confirm")
	fake.conflict = true
	// err 是 CAS 领取失败的结果，必须在投递前返回。
	if err := service.Step(context.Background(), 1, "a"); !errors.Is(err, ErrBatchConflict) || fake.calls != 0 {
		t.Fatal("持久化失败仍发送")
	}
}

// TestBatchConcurrentCancelAndRecovery 验证发送中的取消被保留且遗留 sending 不重放。
func TestBatchConcurrentCancelAndRecovery(t *testing.T) {
	// service 和 fake 是模拟的任务及发送端口。
	service, fake := batchFixture()
	// state 保存当前场景的冻结草稿，后续仅用其 ID 控制。
	state, _ := service.Preview(context.Background(), 1, "a", BatchFilter{Text: "通知"})
	_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "confirm")
	fake.during = func() { // 发送内插入取消，模拟用户与 worker 的交错。
		_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "cancel")
	}
	_ = service.Step(context.Background(), 1, "a")
	state, _ = service.Get(context.Background(), 1, "a")
	if state.Tasks[0].Status != "cancelled" || state.Tasks[0].Recipients[0].Status != "sent" {
		t.Fatal("取消丢失或成功记录丢失")
	}
	state.Tasks[0].Status = "running"
	state.Tasks[0].Recipients[0].Status = "sending"
	state.NextAt = time.Now().Add(-2 * time.Minute).UnixMilli()
	// raw 模拟进程在平台请求发出后崩溃留下的文档。
	raw, _ := json.Marshal(state)
	fake.raw = string(raw)
	fake.calls = 0
	// restarted 使用同一个持久化文档，模拟重启而非重新创建任务。
	restarted := NewBatchService(fake, fake)
	_ = restarted.Step(context.Background(), 1, "a")
	state, _ = restarted.Get(context.Background(), 1, "a")
	if fake.calls != 0 || state.Tasks[0].Status != "needs_review" {
		t.Fatal("崩溃遗留任务被重放")
	}
	// err 是 worker 启动结果，启动不得重放发送。
	if err := restarted.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	// err 验证进程取消可以等待 worker 正常退出。
	if err := restarted.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = restarted.Close(context.Background())
}

// TestBatchInvalidAndDeletedTargets 验证非法正文、时间、未知操作及会话删除全部安全停止。
func TestBatchInvalidAndDeletedTargets(t *testing.T) {
	// service 和 fake 为输入和删除场景提供本地夹具。
	service, fake := batchFixture()
	// filter 是本次非法输入，不应保存任务。
	for _, filter := range []BatchFilter{{}, {Text: "x", Since: 2, Until: 1}, {Text: "x", Search: "不存在"}} {
		// err 验证非法输入不会产生有效任务。
		if _, err := service.Preview(context.Background(), 1, "a", filter); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("非法输入被接受")
		}
	}
	// state 是有效草稿快照。
	// state 保存当前场景的冻结草稿，后续仅用其 ID 控制。
	state, _ := service.Preview(context.Background(), 1, "a", BatchFilter{Text: "通知"})
	// err 验证未知操作不能改变任务状态。
	if _, err := service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "unknown"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("未知操作被接受")
	}
	_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "confirm")
	fake.rows = nil
	_ = service.Step(context.Background(), 1, "a")
	state, _ = service.Get(context.Background(), 1, "a")
	if fake.calls != 0 || state.Tasks[0].Status != "needs_review" {
		t.Fatal("删除的会话仍发送")
	}
}

// TestBatchSingleRecipientAndPauseDuringSend 验证单条完成和发送末条期间暂停后的收口。
func TestBatchSingleRecipientAndPauseDuringSend(t *testing.T) {
	// pause 控制是否在模拟投递期间主动暂停。
	for _, pause := range []bool{false, true} {
		// service 和 fake 是唯一买家任务的独立替身。
		service, fake := batchFixture()
		// state 通过商品筛选只选中首个买家。
		state, err := service.Preview(context.Background(), 1, "a", BatchFilter{Text: "通知", ItemID: "item"})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "confirm")
		if pause {
			fake.during = func() { // 模拟末条发送过程中用户暂停。
				_, _ = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "pause")
			}
		}
		if err = service.Step(context.Background(), 1, "a"); err != nil {
			t.Fatal(err)
		}
		if pause {
			_, err = service.Control(context.Background(), 1, "a", state.Tasks[0].ID, "resume")
			if err != nil {
				t.Fatal(err)
			}
		}
		state, _ = service.Get(context.Background(), 1, "a")
		if state.Tasks[0].Status != "completed" || fake.calls != 1 {
			t.Fatal("单条完成状态未收口")
		}
	}
}
