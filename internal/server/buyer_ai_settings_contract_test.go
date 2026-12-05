package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBuyerAISettingsHandlersContract 验证买家级 AI 配置三个操作的真实成功响应符合 OpenAPI 契约，
// 并断言列表、单条读取与保存返回的覆盖值一致。
func TestBuyerAISettingsHandlersContract(t *testing.T) {
	// srv、store、cleanup 是带管理员账号 acc1 的 HTTP 测试服务及其存储。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是写入夹具时使用的独立上下文。
	ctx := context.Background()
	// 管理员账号 acc1 下有一位买家。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions
		(cookie_id, chat_id, buyer_id, buyer_name, last_message_at, is_visible, user_hidden_at)
		VALUES ('acc1','chat-1','buyer-1','买家甲',3000,1,0)`); execErr != nil {
		t.Fatal(execErr)
	}
	// handler、sessionCookie 是完整路由树及管理员会话。
	handler := srv.Router()
	// sessionCookie 保存 loginHelper 调用的返回结果，供随后的断言使用。
	sessionCookie := loginHelper(t, handler)
	// call 发送带管理员会话的请求并返回请求与响应记录；body 为空表示无请求体。
	call := func(method, path, body string) (*http.Request, *httptest.ResponseRecorder) {
		// request 保存按是否带正文构造出的测试请求。
		var request *http.Request
		if body == "" {
			request = httptest.NewRequest(method, path, nil)
		} else {
			request = httptest.NewRequest(method, path, strings.NewReader(body))
		}
		request.AddCookie(sessionCookie)
		// recorder 保存 NewRecorder 调用的返回结果，供随后的断言使用。
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return request, recorder
	}

	// listRequest、listRecorder 是买家列表读取请求及其响应。
	listRequest, listRecorder := call(http.MethodGet, "/api/v1/buyers/acc1", "")
	assertOpenAPISuccessResponse(t, listRequest, listRecorder)
	// list 保存买家列表接口响应解码后的买家集合。
	var list buyerAIListResponse
	// err 保存买家列表响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &list); err != nil || len(list.Buyers) != 1 || list.Buyers[0].BuyerID != "buyer-1" || list.Buyers[0].AIOverride != "inherit" {
		t.Fatalf("买家列表成功响应异常: body=%s err=%v", listRecorder.Body.String(), err)
	}

	// getRequest、getRecorder 是单条配置读取请求及其响应。
	getRequest, getRecorder := call(http.MethodGet, "/api/v1/buyers/acc1/buyer-1/ai-settings", "")
	assertOpenAPISuccessResponse(t, getRequest, getRecorder)
	// got 保存单条配置接口响应。
	var got buyerAISettingsResponse
	// err 保存单条配置响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(getRecorder.Body.Bytes(), &got); err != nil || got.AIOverride != "inherit" {
		t.Fatalf("单条配置成功响应异常: body=%s err=%v", getRecorder.Body.String(), err)
	}

	// putRequest、putRecorder 是保存强制启用配置的请求及其响应。
	putRequest, putRecorder := call(http.MethodPut, "/api/v1/buyers/acc1/buyer-1/ai-settings", `{"ai_override":"enabled"}`)
	assertOpenAPISuccessResponse(t, putRequest, putRecorder)
	// saved 保存保存接口返回的规范化配置。
	var saved buyerAISettingsResponse
	// err 保存保存响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(putRecorder.Body.Bytes(), &saved); err != nil || saved.AIOverride != "enabled" || saved.BuyerID != "buyer-1" {
		t.Fatalf("保存成功响应异常: body=%s err=%v", putRecorder.Body.String(), err)
	}
}
