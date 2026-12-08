package chat

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrBatchConflict 表示任务快照已变化或当前状态不允许操作。
var ErrBatchConflict = errors.New("任务已变化或状态不允许，请刷新后重试")

// BatchRecipient 保存确认时冻结的买家会话和逐项投递结果。
type BatchRecipient struct {
	// Session 仅保存本地确认的买家会话，不含凭证。
	Session Session
	// Status 为 pending、sending、sent 或 needs_review。
	Status string
	// MessageKey 关联原聊天发送记录，便于人工核对。
	MessageKey string
}

// BatchTask 是持久化的不可修改消息快照；只有状态和投递记录可以变化。
type BatchTask struct {
	// ID 用于确认和控制时防止操作旧快照。
	ID string
	// Text 是经操作者预览的完整正文。
	Text string
	// Status 为 draft、running、paused、cancelled、completed 或 needs_review。
	Status string
	// CreatedAt 为创建时的 Unix 毫秒。
	CreatedAt int64
	// Recipients 按本地最近会话排序且买家唯一，最多一百人。
	Recipients []BatchRecipient
}

// BatchState 是账号级 CAS 文档，统一限制多个任务之间的发送间隔。
type BatchState struct {
	// Tasks 保留任务及逐项记录，不自动删除历史。
	Tasks []BatchTask
	// NextAt 是该账号下一次允许开始发送的 Unix 毫秒。
	NextAt int64
}

// BatchFilter 只查询本地缓存，绝不扇出刷新平台联系人。
type BatchFilter struct {
	// Search 按昵称或买家标识包含匹配。
	Search string
	// ItemID 限定商品；空值包含全部本地商品。
	ItemID string
	// Since 限定最近消息的最早 Unix 毫秒，零值不限。
	Since int64
	// Until 限定最近消息的最晚 Unix 毫秒，零值不限。
	Until int64
	// Text 是售后或交易通知正文，不展开隐式模板。
	Text string
}

// BatchRepository 提供归属检查、本地候选会话与原子版本持久化。
type BatchRepository interface {
	// AccountOwned 只读取非敏感归属。
	AccountOwned(context.Context, int64, string) (bool, error)
	// Candidates 最多读取五百条最近可见会话。
	Candidates(context.Context, int64, string) ([]Session, error)
	// Load 返回文档和版本，缺失时返回空文档、零版本。
	Load(context.Context, string) (string, int64, error)
	// Save 以版本条件原子更新；冲突返回 false。
	Save(context.Context, int64, string, int64, string) (bool, error)
	// Accounts 返回有持久化文档的账号及其原操作者。
	Accounts(context.Context) (map[string]int64, error)
}

// BatchSender 复用聊天发送、平台确认及不确定结果分类。
type BatchSender interface {
	// SendText 执行一次聊天投递，无批量自动重试。
	SendText(context.Context, OutgoingInput) (*Message, error)
}

// BatchService 拥有唯一串行 worker；mu 仅保护生命周期，不跨网络调用持锁。
type BatchService struct {
	// repo 是版本化持久化和授权端口。
	repo BatchRepository
	// sender 是现有聊天发送应用服务。
	sender BatchSender
	// mu 保护 cancel 和 done 的启动关闭状态。
	mu sync.Mutex
	// cancel 由 Close 触发，取消 worker 和正在进行的发送。
	cancel context.CancelFunc
	// done 在 worker 退出后关闭，Close 负责等待。
	done chan struct{}
}

// NewBatchService 只装配依赖，不隐式启动后台操作。
func NewBatchService(repo BatchRepository, sender BatchSender) *BatchService {
	return &BatchService{repo: repo, sender: sender}
}

// read 复核 user 对 account 的归属后读取独立快照和 CAS 版本。
func (s *BatchService) read(ctx context.Context, user int64, account string) (BatchState, int64, error) {
	// owned 和 err 是不读取凭证的权限检查结果。
	owned, err := s.repo.AccountOwned(ctx, user, account)
	if err != nil {
		return BatchState{}, 0, err
	}
	if !owned {
		return BatchState{}, 0, ErrSessionForbidden
	}
	// raw 和 version 保存持久化文档及版本。
	raw, version, err := s.repo.Load(ctx, account)
	// state 缺失时仍返回空数组，方便 UI 和契约保持一致。
	state := BatchState{Tasks: []BatchTask{}}
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &state)
	}
	return state, version, err
}

// write 先序列化快照再原子比较版本，失败不允许发起平台动作。
func (s *BatchService) write(ctx context.Context, user int64, account string, version int64, state BatchState) error {
	// raw 和 err 保存账号文档编码结果。
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	// saved 表示调用者仍拥有刚读取的版本。
	saved, err := s.repo.Save(ctx, user, account, version, string(raw))
	if err != nil {
		return err
	}
	if !saved {
		return ErrBatchConflict
	}
	return nil
}

// Get 返回操作者账号的任务历史，不改变任何平台状态。
func (s *BatchService) Get(ctx context.Context, user int64, account string) (BatchState, error) {
	// state 和 err 是授权后的持久化快照读取结果。
	state, _, err := s.read(ctx, user, account)
	return state, err
}

// Preview 从最多五百条本地会话中筛选并按买家去重，冻结最多一百人的草稿。
func (s *BatchService) Preview(ctx context.Context, user int64, account string, filter BatchFilter) (BatchState, error) {
	// state、version 和 err 保存授权后的文档和版本。
	state, version, err := s.read(ctx, user, account)
	if err != nil {
		return state, err
	}
	if strings.TrimSpace(filter.Text) == "" || utf8.RuneCountInString(filter.Text) > 1000 || filter.Since < 0 || filter.Until < 0 || (filter.Until > 0 && filter.Since > filter.Until) {
		return state, ErrInvalidInput
	}
	// task 是已有任务，任何尚未终结任务都必须先处理。
	for _, task := range state.Tasks {
		if task.Status != "completed" && task.Status != "cancelled" {
			return state, ErrBatchConflict
		}
	}
	// rows 为本地候选，不请求平台补全身份。
	rows, err := s.repo.Candidates(ctx, user, account)
	if err != nil {
		return state, err
	}
	// task 冻结正文和目标；seen 在单账号范围内去重。
	task := BatchTask{ID: uuid.NewString(), Text: filter.Text, Status: "draft", CreatedAt: time.Now().UnixMilli(), Recipients: []BatchRecipient{}}
	// seen 以买家平台标识为键，不按昵称去重。
	seen := map[string]bool{}
	// row 是当前待判断的本地会话。
	for _, row := range rows {
		if row.AccountRole != "seller" || row.PeerUserID == "" || row.BuyerUserID != row.PeerUserID || row.ChatID == "" || row.AccountID != account {
			continue
		}
		if filter.ItemID != "" && row.ItemID != filter.ItemID || row.LastMessageAt < filter.Since || filter.Until > 0 && row.LastMessageAt > filter.Until || !strings.Contains(strings.ToLower(row.PeerName+row.PeerUserID), strings.ToLower(filter.Search)) {
			continue
		}
		if seen[row.PeerUserID] {
			continue
		}
		seen[row.PeerUserID] = true
		task.Recipients = append(task.Recipients, BatchRecipient{Session: row, Status: "pending"})
		if len(task.Recipients) > 100 {
			return state, ErrInvalidInput
		}
	}
	if len(task.Recipients) == 0 {
		return state, ErrInvalidInput
	}
	state.Tasks = append(state.Tasks, task)
	return state, s.write(ctx, user, account, version, state)
}

// Control 只接受精确草稿 ID；确认、暂停、继续和取消都通过 CAS 防止旧请求覆盖。
func (s *BatchService) Control(ctx context.Context, user int64, account, id, action string) (BatchState, error) {
	// state、version 和 err 是最新授权快照。
	state, version, err := s.read(ctx, user, account)
	if err != nil {
		return state, err
	}
	// i 和 task 分别定位本次控制的任务与状态。
	for i, task := range state.Tasks {
		if task.ID != id {
			continue
		}
		switch action {
		case "confirm":
			if task.Status != "draft" {
				return state, ErrBatchConflict
			}
			task.Status = "running"
		case "pause":
			if task.Status != "running" {
				return state, ErrBatchConflict
			}
			task.Status = "paused"
		case "resume":
			if task.Status != "paused" {
				return state, ErrBatchConflict
			}
			task.Status = "running"
			// complete 表示暂停发生于最后一条发送期间，继续时直接收口。
			complete := true
			// recipient 是待判断是否已发送完成的记录。
			for _, recipient := range task.Recipients {
				if recipient.Status != "sent" {
					complete = false
				}
			}
			if complete {
				task.Status = "completed"
			}
		case "cancel":
			if task.Status == "completed" || task.Status == "cancelled" {
				return state, ErrBatchConflict
			}
			task.Status = "cancelled"
		default:
			return state, ErrInvalidInput
		}
		state.Tasks[i] = task
		return state, s.write(ctx, user, account, version, state)
	}
	return state, ErrBatchConflict
}

// Step 单次最多发送一条；先持久化 sending，任何错误均阻断账号，不自动重放。
func (s *BatchService) Step(ctx context.Context, user int64, account string) error {
	// state、version 和 err 保存领取前版本。
	state, version, err := s.read(ctx, user, account)
	if err != nil {
		return err
	}
	if time.Now().UnixMilli() < state.NextAt {
		return nil
	}
	// ti 和 task 遍历任务；ri 和 recipient 定位下一条未发送项。
	for ti, task := range state.Tasks {
		// ri 和 recipient 定位冻结目标中的投递项，用于领取前检查。
		for ri, recipient := range task.Recipients {
			if recipient.Status == "sending" {
				if time.Now().UnixMilli() > state.NextAt+60000 {
					state.Tasks[ti].Recipients[ri].Status = "needs_review"
					if task.Status != "cancelled" {
						state.Tasks[ti].Status = "needs_review"
					}
					return s.write(ctx, user, account, version, state)
				}
				return nil
			} // 崩溃遗留的发送结果必须人工核对，永不自动领取。
			if task.Status != "running" || recipient.Status != "pending" {
				continue
			}
			// candidates 在发送前再次检查本地可见性与买家身份，删除或身份变化立即停止。
			candidates, checkErr := s.repo.Candidates(ctx, user, account)
			// valid 表示冻结目标仍出现在当前可见买家会话内。
			valid := false
			// candidate 是本地当前会话，不产生平台查询。
			for _, candidate := range candidates {
				if candidate.ChatID == recipient.Session.ChatID && candidate.AccountRole == "seller" && candidate.BuyerUserID == recipient.Session.PeerUserID && candidate.PeerUserID == recipient.Session.PeerUserID {
					valid = true
				}
			}
			if checkErr != nil {
				return checkErr
			}
			if !valid {
				state.Tasks[ti].Status = "needs_review"
				return s.write(ctx, user, account, version, state)
			}
			state.Tasks[ti].Recipients[ri].Status = "sending"
			state.NextAt = time.Now().Add(30 * time.Second).UnixMilli()
			if err = s.write(ctx, user, account, version, state); err != nil {
				return err
			}
			// message 和 sendErr 复用现有聊天消息记录及平台结果，不解析或泄露平台错误正文。
			// sendCtx 和 sendCancel 限制一次发送最长二十五秒；超时不会重试。
			sendCtx, sendCancel := context.WithTimeout(ctx, 25*time.Second)
			// message 关联既有聊天记录；sendErr 的任意失败都阻断后续目标。
			message, sendErr := s.sender.SendText(sendCtx, OutgoingInput{Session: recipient.Session, Text: task.Text})
			sendCancel()
			// finishCtx 和 cancel 允许客户端或进程取消后仍有五秒保存结果。
			finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			// latest 和 latestVersion 在发送后重新读取，保留同时发生的暂停或取消。
			latest, latestVersion, loadErr := s.read(finishCtx, user, account)
			if loadErr != nil {
				return loadErr
			}
			latest.Tasks[ti].Recipients[ri].Status = "sent"
			if message != nil {
				latest.Tasks[ti].Recipients[ri].MessageKey = message.MessageKey
			}
			if sendErr != nil {
				latest.Tasks[ti].Recipients[ri].Status = "needs_review"
				latest.Tasks[ti].Status = "needs_review"
			} else if ri == len(task.Recipients)-1 && latest.Tasks[ti].Status == "running" {
				latest.Tasks[ti].Status = "completed"
			}
			return s.write(finishCtx, user, account, latestVersion, latest)
		}
	}
	return nil
}

// Start 由进程生命周期启动唯一串行扫描器；重启遗留 sending 会阻断，无隐式重试。
func (s *BatchService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return nil
	}
	// workerCtx 由进程根上下文派生；Close 取消并等待 done。
	workerCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() { // 后台循环串行处理账号，每次扫描每账号最多一条，间隔仍由持久化 NextAt 限制。
		defer close(s.done)
		// ticker 每秒扫描本地文档，不直接刷新平台数据。
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				// accounts 和 err 是本地任务账号清单；读取失败本轮不发送。
				accounts, err := s.repo.Accounts(workerCtx)
				if err != nil {
					continue
				}
				// account 和 user 是任务原始操作者，发送前重新验证归属。
				for account, user := range accounts {
					if workerCtx.Err() != nil {
						return
					}
					_ = s.Step(workerCtx, user, account)
				}
			}
		}
	}()
	return nil
}

// Close 幂等取消 worker 并在 ctx 预算内等待退出，不持锁等待外部发送。
func (s *BatchService) Close(ctx context.Context) error {
	s.mu.Lock()
	// done 是本次等待目标，未启动时无需关闭。
	done := s.done
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
