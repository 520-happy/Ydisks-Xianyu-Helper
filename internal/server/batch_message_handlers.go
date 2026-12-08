package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
)

// batchMessageCreateRequest 是创建与预览批量消息的 HTTP 请求 DTO。
type batchMessageCreateRequest struct {
	// Mode 是收件人选择模式：item / manual / receipt。
	Mode string `json:"mode"`
	// ItemID 是按商品模式的商品 ID；按收货模式为可选商品过滤。
	ItemID string `json:"item_id"`
	// ReceiptFilter 是按收货模式的筛选：received / not_received。
	ReceiptFilter string `json:"receipt_filter"`
	// Message 是群发的文本内容。
	Message string `json:"message"`
	// DelaySeconds 是相邻两次发送之间的间隔秒数；0 表示默认值。
	DelaySeconds int `json:"delay_seconds"`
	// BuyerIDs 是手动模式勾选的买家 ID 列表。
	BuyerIDs []string `json:"buyer_ids"`
}

// batchMessageRecipientResponse 是收件人候选的响应 DTO。
type batchMessageRecipientResponse struct {
	// BuyerID 是买家平台标识。
	BuyerID string `json:"buyer_id"`
	// ChatID 是可发送的会话 ID；为空表示该买家当前无可见会话。
	ChatID string `json:"chat_id"`
	// BuyerName 是买家展示昵称。
	BuyerName string `json:"buyer_name"`
	// OrderCount 是该买家符合筛选条件的订单数；手动模式为 0。
	OrderCount int `json:"order_count"`
	// HasSession 表示该买家是否有可发送的会话。
	HasSession bool `json:"has_session"`
}

// batchMessagePreviewResponse 是收件人预览接口的具名响应 DTO。
type batchMessagePreviewResponse struct {
	// Recipients 是解析出的收件人（不超过单批次上限）。
	Recipients []batchMessageRecipientResponse `json:"recipients"`
	// TotalCount 是解析出的收件人总数（含被上限截掉的部分）。
	TotalCount int `json:"total_count"`
	// Capped 表示收件人总数超过单批次上限，列表已被截断。
	Capped bool `json:"capped"`
}

// batchMessageRecipientResultResponse 是单个收件人发送结果的响应 DTO。
type batchMessageRecipientResultResponse struct {
	// BuyerID 是收件买家 ID。
	BuyerID string `json:"buyer_id"`
	// ChatID 是发送目标会话 ID；为空表示发送时无会话而跳过。
	ChatID string `json:"chat_id"`
	// BuyerName 是收件买家昵称快照。
	BuyerName string `json:"buyer_name"`
	// Status 是收件人状态：pending / sent / failed / skipped / cancelled / uncertain。
	Status string `json:"status"`
	// ErrorMessage 是该收件人的失败或跳过原因。
	ErrorMessage string `json:"error_message"`
	// SentAt 是发送成功时的毫秒时间戳，0 表示未发送。
	SentAt int64 `json:"sent_at"`
}

// batchMessageSummaryResponse 是批量消息批次摘要的响应 DTO（不含收件人明细）。
type batchMessageSummaryResponse struct {
	// ID 是批次主键。
	ID string `json:"id"`
	// CookieID 是批次所属账号。
	CookieID string `json:"cookie_id"`
	// Mode 是收件人选择模式：item / manual / receipt。
	Mode string `json:"mode"`
	// ItemID 是按商品模式的商品 ID（可选收货筛选也用它）。
	ItemID string `json:"item_id"`
	// ReceiptFilter 是按收货模式的筛选：received / not_received。
	ReceiptFilter string `json:"receipt_filter"`
	// Message 是群发的文本内容。
	Message string `json:"message"`
	// DelaySeconds 是相邻两次发送之间的间隔秒数。
	DelaySeconds int `json:"delay_seconds"`
	// Status 是批次状态。
	Status string `json:"status"`
	// TotalCount 是收件人总数。
	TotalCount int `json:"total_count"`
	// SentCount 是已发送成功的收件人数。
	SentCount int `json:"sent_count"`
	// FailedCount 是发送失败的收件人数。
	FailedCount int `json:"failed_count"`
	// SkippedCount 是被跳过的收件人数。
	SkippedCount int `json:"skipped_count"`
	// ErrorMessage 是批次级失败原因。
	ErrorMessage string `json:"error_message"`
	// CreatedAt / UpdatedAt / StartedAt / FinishedAt 是毫秒时间戳，0 表示未发生。
	CreatedAt  int64 `json:"created_at"`
	UpdatedAt  int64 `json:"updated_at"`
	StartedAt  int64 `json:"started_at"`
	FinishedAt int64 `json:"finished_at"`
}

// batchMessageDetailResponse 是批量消息批次详情的响应 DTO（含收件人发送结果）。
type batchMessageDetailResponse struct {
	batchMessageSummaryResponse
	// Recipients 是批次的收件人发送结果。
	Recipients []batchMessageRecipientResultResponse `json:"recipients"`
}

// batchMessageListResponse 是批量消息批次列表接口的具名响应 DTO。
type batchMessageListResponse struct {
	// Batches 是账号最近的批次（不含收件人明细）。
	Batches []batchMessageSummaryResponse `json:"batches"`
}

// batchMessageBuyersResponse 是手动选择买家列表接口的具名响应 DTO。
type batchMessageBuyersResponse struct {
	// Buyers 是按最近消息倒序排列的买家。
	Buyers []batchMessageRecipientResponse `json:"buyers"`
}

// listBatchMessageBuyers 返回账号下全部有可见会话的买家，供手动选择收件人使用。
func (s *Server) listBatchMessageBuyers(w http.ResponseWriter, r *http.Request) {
	// cookieID 是当前请求定位账号的稳定标识。
	cookieID := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// buyers 和 err 是应用服务完成归属校验后的买家列表结果。
	buyers, err := s.batchMessageApplication().ListBuyers(r.Context(), session.UserID, cookieID)
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessageBuyersHTTPResponse(buyers))
}

// previewBatchMessage 解析收件人但不发送；超过上限时只返回前 100 名并置 capped=true。
func (s *Server) previewBatchMessage(w http.ResponseWriter, r *http.Request) {
	// cookieID 是当前请求定位账号的稳定标识。
	cookieID := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// request 保存解码后的批量消息创建输入。
	var request batchMessageCreateRequest
	if // err 是请求正文解码错误。
	err := decodeJSON(r, &request); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// result 和 err 是应用服务完成归属校验与收件人解析后的预览结果。
	result, err := s.batchMessageApplication().Preview(r.Context(), session.UserID, cookieID, batchMessageCreateInput(request))
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessagePreviewHTTPResponse(result))
}

// createBatchMessage 创建批次并启动后台发送；调用立即返回批次摘要，发送进度用查询接口轮询。
func (s *Server) createBatchMessage(w http.ResponseWriter, r *http.Request) {
	// cookieID 是当前请求定位账号的稳定标识。
	cookieID := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// request 保存解码后的批量消息创建输入。
	var request batchMessageCreateRequest
	if // err 是请求正文解码错误。
	err := decodeJSON(r, &request); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// batch 和 err 是应用服务完成归属校验、收件人解析与持久化后的批次摘要。
	batch, err := s.batchMessageApplication().Create(r.Context(), session.UserID, cookieID, batchMessageCreateInput(request))
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessageSummaryHTTPResponse(batch))
}

// getBatchMessage 返回批次及其收件人发送结果。
func (s *Server) getBatchMessage(w http.ResponseWriter, r *http.Request) {
	// cookieID 和 batchID 是当前请求定位批次的稳定标识。
	cookieID, batchID := chi.URLParam(r, "cookie_id"), chi.URLParam(r, "batch_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// batch 和 err 是应用服务完成归属校验后的批次详情。
	batch, err := s.batchMessageApplication().Get(r.Context(), session.UserID, cookieID, batchID)
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessageDetailHTTPResponse(batch))
}

// listBatchMessages 返回账号最近的批次（不含收件人明细）；limit 查询参数默认 20，钳制到 [1, 100]。
func (s *Server) listBatchMessages(w http.ResponseWriter, r *http.Request) {
	// cookieID 是当前请求定位账号的稳定标识。
	cookieID := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// limit 是查询参数指定的返回条数；缺省 20，非数字返回 400。
	limit := 20
	// rawLimit 是查询参数 limit 的原始字符串；非空时解析为整数。
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		// parsedLimit、parseErr 分别是解析出的条数与解析错误。
		parsedLimit, parseErr := strconv.Atoi(rawLimit)
		if parseErr != nil {
			writeErr(w, http.StatusBadRequest, "limit 参数无效")
			return
		}
		limit = parsedLimit
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// batches 和 err 是应用服务完成归属校验后的批次列表。
	batches, err := s.batchMessageApplication().List(r.Context(), session.UserID, cookieID, limit)
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessageListHTTPResponse(batches))
}

// cancelBatchMessage 取消指定批次；运行中时取消其发送 goroutine，尚未开始时直接置为 cancelled。
func (s *Server) cancelBatchMessage(w http.ResponseWriter, r *http.Request) {
	// cookieID 和 batchID 是当前请求定位批次的稳定标识。
	cookieID, batchID := chi.URLParam(r, "cookie_id"), chi.URLParam(r, "batch_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	if // err 是批量消息取消失败原因。
	err := s.batchMessageApplication().Cancel(r.Context(), session.UserID, cookieID, batchID); err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	// batch 和 err 是取消后重新读取的批次详情。
	batch, err := s.batchMessageApplication().Get(r.Context(), session.UserID, cookieID, batchID)
	if err != nil {
		s.writeBatchMessageError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchMessageDetailHTTPResponse(batch))
}

// writeBatchMessageError 将应用层稳定错误映射为 HTTP 状态。
func (s *Server) writeBatchMessageError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, chatapp.ErrBatchMessageForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, chatapp.ErrBatchMessageNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, chatapp.ErrBatchMessageInvalidInput), errors.Is(err, chatapp.ErrBatchMessageTooLarge):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, chatapp.ErrBatchMessageNotCancellable):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeInternalErr(w, r, http.StatusInternalServerError, "批量消息操作失败", err)
	}
}

// batchMessageCreateInput 将 HTTP 请求 DTO 转换为应用层创建输入。
func batchMessageCreateInput(request batchMessageCreateRequest) chatapp.BatchMessageCreateInput {
	return chatapp.BatchMessageCreateInput{
		Mode: request.Mode, ItemID: request.ItemID, ReceiptFilter: request.ReceiptFilter,
		Message: request.Message, DelaySeconds: request.DelaySeconds, BuyerIDs: request.BuyerIDs,
	}
}

// batchMessageBuyersHTTPResponse 将应用模型买家列表转换为具名成功响应 DTO。
func batchMessageBuyersHTTPResponse(buyers []chatapp.BatchRecipient) batchMessageBuyersResponse {
	// items 保存转换后的买家列表；空列表返回空数组而非 null。
	items := make([]batchMessageRecipientResponse, 0, len(buyers))
	// buyer 是当前待转换为响应的买家。
	for _, buyer := range buyers {
		items = append(items, batchMessageRecipientResponse{
			BuyerID: buyer.BuyerID, ChatID: buyer.ChatID, BuyerName: buyer.BuyerName,
			OrderCount: buyer.OrderCount, HasSession: buyer.HasSession(),
		})
	}
	return batchMessageBuyersResponse{Buyers: items}
}

// batchMessagePreviewHTTPResponse 将应用模型预览结果转换为具名成功响应 DTO。
func batchMessagePreviewHTTPResponse(result chatapp.BatchPreviewResult) batchMessagePreviewResponse {
	// items 保存转换后的收件人列表；空列表返回空数组而非 null。
	items := make([]batchMessageRecipientResponse, 0, len(result.Recipients))
	// recipient 是当前待转换为响应的预览收件人。
	for _, recipient := range result.Recipients {
		items = append(items, batchMessageRecipientResponse{
			BuyerID: recipient.BuyerID, ChatID: recipient.ChatID, BuyerName: recipient.BuyerName,
			OrderCount: recipient.OrderCount, HasSession: recipient.HasSession(),
		})
	}
	return batchMessagePreviewResponse{Recipients: items, TotalCount: result.TotalCount, Capped: result.Capped}
}

// batchMessageSummaryHTTPResponse 将应用模型批次转换为摘要响应 DTO。
func batchMessageSummaryHTTPResponse(batch chatapp.BatchMessage) batchMessageSummaryResponse {
	return batchMessageSummaryResponse{
		ID: batch.ID, CookieID: batch.CookieID, Mode: batch.Mode, ItemID: batch.ItemID,
		ReceiptFilter: batch.ReceiptFilter, Message: batch.Message, DelaySeconds: batch.DelaySeconds,
		Status: batch.Status, TotalCount: batch.TotalCount, SentCount: batch.SentCount,
		FailedCount: batch.FailedCount, SkippedCount: batch.SkippedCount, ErrorMessage: batch.ErrorMessage,
		CreatedAt: batch.CreatedAt, UpdatedAt: batch.UpdatedAt, StartedAt: batch.StartedAt, FinishedAt: batch.FinishedAt,
	}
}

// batchMessageDetailHTTPResponse 将应用模型批次转换为详情响应 DTO（含收件人发送结果）。
func batchMessageDetailHTTPResponse(batch chatapp.BatchMessage) batchMessageDetailResponse {
	// recipients 保存转换后的收件人发送结果；空列表返回空数组而非 null。
	recipients := make([]batchMessageRecipientResultResponse, 0, len(batch.Recipients))
	// recipient 是当前待转换为响应的收件人发送结果。
	for _, recipient := range batch.Recipients {
		recipients = append(recipients, batchMessageRecipientResultResponse{
			BuyerID: recipient.BuyerID, ChatID: recipient.ChatID, BuyerName: recipient.BuyerName,
			Status: recipient.Status, ErrorMessage: recipient.ErrorMessage, SentAt: recipient.SentAt,
		})
	}
	return batchMessageDetailResponse{batchMessageSummaryResponse: batchMessageSummaryHTTPResponse(batch), Recipients: recipients}
}

// batchMessageListHTTPResponse 将应用模型批次列表转换为具名成功响应 DTO。
func batchMessageListHTTPResponse(batches []chatapp.BatchMessage) batchMessageListResponse {
	// items 保存转换后的批次摘要列表；空列表返回空数组而非 null。
	items := make([]batchMessageSummaryResponse, 0, len(batches))
	// batch 是当前待转换为响应的批次摘要。
	for _, batch := range batches {
		items = append(items, batchMessageSummaryHTTPResponse(batch))
	}
	return batchMessageListResponse{Batches: items}
}
