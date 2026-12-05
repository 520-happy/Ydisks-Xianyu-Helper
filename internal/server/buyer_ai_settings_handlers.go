package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
)

// buyerAISettingsUpdateRequest 是保存买家级 AI 配置的 HTTP 请求 DTO。
type buyerAISettingsUpdateRequest struct {
	// AIOverride 是 inherit、enabled 或 disabled 三态值。
	AIOverride string `json:"ai_override"`
}

// buyerAISettingsResponse 是买家级 AI 配置接口的具名响应 DTO。
type buyerAISettingsResponse struct {
	// CookieID 是买家所属账号标识。
	CookieID string `json:"cookie_id"`
	// BuyerID 是买家平台标识。
	BuyerID string `json:"buyer_id"`
	// AIOverride 是 inherit、enabled 或 disabled。
	AIOverride string `json:"ai_override"`
}

// buyerAIListItemResponse 是买家列表中一行的响应 DTO。
type buyerAIListItemResponse struct {
	// CookieID 是买家所属账号标识。
	CookieID string `json:"cookie_id"`
	// BuyerID 是买家平台标识。
	BuyerID string `json:"buyer_id"`
	// BuyerName 是买家展示昵称。
	BuyerName string `json:"buyer_name"`
	// BuyerAvatar 是买家头像地址。
	BuyerAvatar string `json:"buyer_avatar_url"`
	// LastMessageAt 是买家最近会话的最后消息毫秒时间戳。
	LastMessageAt int64 `json:"last_message_at"`
	// AIOverride 是 inherit、enabled 或 disabled。
	AIOverride string `json:"ai_override"`
}

// buyerAIListResponse 是买家列表接口的具名响应 DTO。
type buyerAIListResponse struct {
	// Buyers 是按最近消息倒序排列的买家。
	Buyers []buyerAIListItemResponse `json:"buyers"`
}

// listBuyers 返回账号下全部可见会话的买家及其 AI 覆盖值。
func (s *Server) listBuyers(w http.ResponseWriter, r *http.Request) {
	// cookieID 是当前请求定位账号的稳定标识。
	cookieID := chi.URLParam(r, "cookie_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// buyers 和 err 是应用服务完成归属校验后的买家列表结果。
	buyers, err := s.buyerAISettingsApplication().List(r.Context(), session.UserID, cookieID)
	if err != nil {
		s.writeBuyerAISettingsError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, buyerAIListHTTPResponse(buyers))
}

// getBuyerAISettings 返回单个买家的完整 AI 配置；无独立记录时返回继承配置。
func (s *Server) getBuyerAISettings(w http.ResponseWriter, r *http.Request) {
	// cookieID 和 buyerID 是当前请求定位买家的稳定标识。
	cookieID, buyerID := chi.URLParam(r, "cookie_id"), chi.URLParam(r, "buyer_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// settings 和 err 是应用服务完成归属校验后的买家配置结果。
	settings, err := s.buyerAISettingsApplication().Get(r.Context(), session.UserID, cookieID, buyerID)
	if err != nil {
		s.writeBuyerAISettingsError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, buyerAISettingsHTTPResponse(settings))
}

// updateBuyerAISettings 校验并保存单个买家的 AI 覆盖状态。
func (s *Server) updateBuyerAISettings(w http.ResponseWriter, r *http.Request) {
	// cookieID 和 buyerID 是当前请求定位买家的稳定标识。
	cookieID, buyerID := chi.URLParam(r, "cookie_id"), chi.URLParam(r, "buyer_id")
	if !s.requireCookieOwnership(w, r, cookieID) {
		return
	}
	// request 保存解码后的买家 AI 配置。
	var request buyerAISettingsUpdateRequest
	if // err 是请求正文解码错误。
	err := decodeJSON(r, &request); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// session 保存认证中间件注入的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// settings 是传入应用服务的买家级 AI 配置模型。
	settings := chatapp.BuyerAISettings{CookieID: cookieID, BuyerID: buyerID, Override: request.AIOverride}
	if // err 是买家 AI 配置保存失败原因。
	err := s.buyerAISettingsApplication().Save(r.Context(), session.UserID, settings); err != nil {
		s.writeBuyerAISettingsError(w, r, err)
		return
	}
	// saved 是保存后重新读取的规范化配置及读取错误。
	saved, err := s.buyerAISettingsApplication().Get(r.Context(), session.UserID, cookieID, buyerID)
	if err != nil {
		s.writeBuyerAISettingsError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, buyerAISettingsHTTPResponse(saved))
}

// writeBuyerAISettingsError 将应用层稳定错误映射为 HTTP 状态。
func (s *Server) writeBuyerAISettingsError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, chatapp.ErrBuyerAISettingsForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, chatapp.ErrBuyerAISettingsBuyerNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, chatapp.ErrBuyerAISettingsInvalidOverride):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeInternalErr(w, r, http.StatusInternalServerError, "买家 AI 配置操作失败", err)
	}
}

// buyerAISettingsHTTPResponse 将应用模型转换为具名成功响应 DTO。
func buyerAISettingsHTTPResponse(settings chatapp.BuyerAISettings) buyerAISettingsResponse {
	return buyerAISettingsResponse{CookieID: settings.CookieID, BuyerID: settings.BuyerID, AIOverride: settings.Override}
}

// buyerAIListHTTPResponse 将应用模型列表转换为具名成功响应 DTO。
func buyerAIListHTTPResponse(buyers []chatapp.BuyerAISettings) buyerAIListResponse {
	// items 保存转换后的买家列表；空列表返回空数组而非 null。
	items := make([]buyerAIListItemResponse, 0, len(buyers))
	// buyer 是当前待转换为响应 DTO 的应用模型买家。
	for _, buyer := range buyers {
		items = append(items, buyerAIListItemResponse{
			CookieID: buyer.CookieID, BuyerID: buyer.BuyerID, BuyerName: buyer.BuyerName,
			BuyerAvatar: buyer.BuyerAvatar, LastMessageAt: buyer.LastMessageAt, AIOverride: buyer.Override,
		})
	}
	return buyerAIListResponse{Buyers: items}
}
