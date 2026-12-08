package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBatchMessageHandlersContract 验证真实路由权限、草稿冻结和控制响应契约；从不启动真实发送。
func TestBatchMessageHandlersContract(t *testing.T) {
	// srv、store 和 cleanup 是隔离 SQLite 真实路由夹具。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// err 是写入本地模拟买家会话的失败原因。
	if _, err := store.DB.ExecContext(context.Background(), `INSERT INTO chat_sessions(cookie_id,chat_id,buyer_id,buyer_name,account_role,buyer_user_id,is_visible) VALUES('acc1','batch-chat','batch-buyer','模拟买家','seller','batch-buyer',1)`); err != nil {
		t.Fatal(err)
	}
	// handler 是经过全部认证中间件的路由。
	handler := srv.Router()
	// cookie 是本地管理员会话，不能替代账号归属检查。
	cookie := loginHelper(t, handler)
	// call 构造真实 HTTP 请求，成功结果按 OpenAPI 校验。
	call := func(method, path, body string, authenticated bool) *httptest.ResponseRecorder {
		// request 和 recorder 分别保存请求与响应证据。
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if authenticated {
			request.AddCookie(cookie)
		}
		// recorder 捕获 handler 的真实响应。
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code == 200 {
			assertOpenAPIRecordedSuccessResponse(t, request, recorder)
		}
		return recorder
	}
	// got 验证匿名用户不能读取通知任务。
	if got := call("GET", "/api/v1/buyers/acc1/batch-messages", "", false); got.Code != 401 {
		t.Fatal("匿名访问被允许")
	}
	// got 验证账号不存在时仍按归属拒绝访问。
	if got := call("GET", "/api/v1/buyers/missing/batch-messages", "", true); got.Code != 404 {
		t.Fatal("越权访问被允许")
	}
	// got 验证非法草稿不会进入确认流程。
	if got := call("POST", "/api/v1/buyers/acc1/batch-messages", `{"action":"preview","text":""}`, true); got.Code != 400 {
		t.Fatal("空正文被允许", got.Code)
	}
	// preview 保存任务但不会确认或投递。
	preview := call("POST", "/api/v1/buyers/acc1/batch-messages", `{"action":"preview","text":"本地模拟售后通知"}`, true)
	if preview.Code != 200 {
		t.Fatal(preview.Code, preview.Body.String())
	}
	// state 是实际响应 DTO，后续只使用服务端 ID。
	var state batchMessageResponse
	// err 是真实响应解码错误，不应掩盖契约失配。
	if err := json.Unmarshal(preview.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Tasks) != 1 || len(state.Tasks[0].Recipients) != 1 {
		t.Fatal("草稿目标错误")
	}
	// taskID 是已预览的唯一任务标识。
	taskID := state.Tasks[0].ID
	// got 验证过时任务 ID 不能确认发送。
	if got := call("POST", "/api/v1/buyers/acc1/batch-messages", `{"action":"confirm","id":"old"}`, true); got.Code != 409 {
		t.Fatal("旧草稿被确认")
	}
	// action 遍历无外部副作用的任务状态转换；worker 未启动。
	for _, action := range []string{"confirm", "pause", "resume", "cancel"} {
		// response 是本次状态转换返回的真实契约响应。
		response := call("POST", "/api/v1/buyers/acc1/batch-messages", `{"action":"`+action+`","id":"`+taskID+`"}`, true)
		if response.Code != http.StatusOK {
			t.Fatal(action, response.Code)
		}
	}
	// got 验证读取成功且禁用浏览器缓存。
	if got := call("GET", "/api/v1/buyers/acc1/batch-messages", "", true); got.Code != 200 || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("状态读取失败")
	}
}
