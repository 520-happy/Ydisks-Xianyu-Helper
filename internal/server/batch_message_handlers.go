package server

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
)

// batchMessageRequest 是预览和控制任务的具名请求。
type batchMessageRequest struct {
	// Action 指定 preview、confirm、pause、resume 或 cancel。
	Action string `json:"action"`
	// ID 防止确认或控制过时的草稿。
	ID string `json:"id"`
	// Text 是不做隐式替换的通知正文。
	Text string `json:"text"`
	// Search 按买家昵称或标识筛选。
	Search string `json:"search"`
	// ItemID 限定本地会话商品。
	ItemID string `json:"item_id"`
	// Since 是最近消息的起始毫秒时间。
	Since int64 `json:"since"`
	// Until 是最近消息的截止毫秒时间。
	Until int64 `json:"until"`
}

// batchRecipientResponse 是逐买家投递记录，不包含凭证。
type batchRecipientResponse struct {
	// BuyerID 是平台买家标识。
	BuyerID string `json:"buyer_id"`
	// Name 是预览时冻结的昵称。
	Name string `json:"name"`
	// ChatID 关联本地聊天历史。
	ChatID string `json:"chat_id"`
	// ItemID 是会话关联商品。
	ItemID string `json:"item_id"`
	// Status 表示投递进度；sending 遗留时需人工核对。
	Status string `json:"status"`
	// MessageKey 关联聊天发送记录。
	MessageKey string `json:"message_key"`
}

// batchTaskResponse 是通知任务展示快照。
type batchTaskResponse struct {
	// ID 用于指定确认或控制的任务。
	ID string `json:"id"`
	// Text 为已经预览的正文。
	Text string `json:"text"`
	// Status 为任务生命周期状态。
	Status string `json:"status"`
	// CreatedAt 是创建时 Unix 毫秒。
	CreatedAt int64 `json:"created_at"`
	// Recipients 是已去重的买家和投递记录。
	Recipients []batchRecipientResponse `json:"recipients"`
}

// batchMessageResponse 是账号任务历史响应。
type batchMessageResponse struct {
	// Tasks 按创建先后排列，空集合返回空数组。
	Tasks []batchTaskResponse `json:"tasks"`
	// NextAt 是账号下次允许发送的 Unix 毫秒。
	NextAt int64 `json:"next_at"`
}

// batchMessageHTTP 将应用模型显式转换成 transport DTO。
func batchMessageHTTP(state chatapp.BatchState) batchMessageResponse {
	// result 初始化空集合以保持 JSON 契约。
	result := batchMessageResponse{Tasks: []batchTaskResponse{}, NextAt: state.NextAt}
	// task 是当前待转换的应用层任务。
	for _, task := range state.Tasks {
		// item 是不携带内部会话字段的展示任务。
		item := batchTaskResponse{ID: task.ID, Text: task.Text, Status: task.Status, CreatedAt: task.CreatedAt, Recipients: []batchRecipientResponse{}}
		// recipient 是待转换的买家投递记录。
		for _, recipient := range task.Recipients {
			item.Recipients = append(item.Recipients, batchRecipientResponse{BuyerID: recipient.Session.PeerUserID, Name: recipient.Session.PeerName, ChatID: recipient.Session.ChatID, ItemID: recipient.Session.ItemID, Status: recipient.Status, MessageKey: recipient.MessageKey})
		}
		result.Tasks = append(result.Tasks, item)
	}
	return result
}

// batchMessages 复用登录和账号所有权，解析面板动作后调用应用服务。
func (s *Server) batchMessages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// account 是路径指定的账号，不能由正文覆盖。
	account := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, account) {
		return
	}
	// service 是构造期注入的通知任务能力。
	service := s.applicationServiceSet().batchMessages
	if service == nil {
		writeErr(w, 503, "通知任务未启用")
		return
	}
	// user 是已认证操作者。
	user := auth.SessionFromContext(r.Context()).UserID
	// state 和 err 保存应用层结果。
	var state chatapp.BatchState
	// err 决定安全的通用错误响应，不返回底层平台错误。
	var err error
	if r.Method == http.MethodGet {
		state, err = service.Get(r.Context(), user, account)
	} else {
		// input 是有界解码后的任务请求。
		var input batchMessageRequest
		if err = decodeJSON(r, &input); err != nil {
			writeErr(w, 400, "请求格式错误")
			return
		}
		if input.Action == "preview" {
			state, err = service.Preview(r.Context(), user, account, chatapp.BatchFilter{Text: input.Text, Search: input.Search, ItemID: input.ItemID, Since: input.Since, Until: input.Until})
		} else {
			state, err = service.Control(r.Context(), user, account, input.ID, input.Action)
		}
	}
	switch {
	case err == nil:
		writeJSON(w, 200, batchMessageHTTP(state))
	case errors.Is(err, chatapp.ErrSessionForbidden):
		writeErr(w, 403, "无权操作该账号")
	case errors.Is(err, chatapp.ErrBatchConflict):
		writeErr(w, 409, err.Error())
	case errors.Is(err, chatapp.ErrInvalidInput):
		writeErr(w, 400, "请提供正文和有效时间范围，并筛选出 1–100 位已确认的买家")
	default:
		writeInternalErr(w, r, 500, "通知任务操作失败", err)
	}
}
