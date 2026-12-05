package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBuyerAISettingsHandlersEnforceOwnershipAndValidation 验证买家级 AI 配置接口的越权、买家不存在、请求格式和取值校验，
// 以及失败请求不会留下任何配置、列表与单条读取一致、重置为继承后恢复默认。
func TestBuyerAISettingsHandlersEnforceOwnershipAndValidation(t *testing.T) {
	// srv、store、cleanup 是带管理员账号 acc1 的 HTTP 测试服务及其存储。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是写入夹具时使用的独立上下文。
	ctx := context.Background()
	// 管理员账号 acc1 下有一位买家；另一用户拥有账号 other-acc。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions
		(cookie_id, chat_id, buyer_id, buyer_name, last_message_at, is_visible, user_hidden_at)
		VALUES ('acc1','chat-1','buyer-1','买家甲',3000,1,0)`); execErr != nil {
		t.Fatal(execErr)
	}
	// createErr 保存 Create 调用返回的错误，随后断言它是否符合该场景的预期。
	if _, createErr := store.Users.Create(ctx, "other-owner", "other@example.com", "password"); createErr != nil {
		t.Fatal(createErr)
	}
	// other、otherErr 是另一用户及其查询错误。
	other, otherErr := store.Users.GetByUsername(ctx, "other-owner")
	if otherErr != nil {
		t.Fatal(otherErr)
	}
	// saveErr 保存 Save 调用返回的错误，随后断言它是否符合该场景的预期。
	if saveErr := store.Cookies.Save(ctx, "other-acc", "unb=2", other.ID); saveErr != nil {
		t.Fatal(saveErr)
	}
	// handler、sessionCookie 是完整路由树及管理员会话。
	handler := srv.Router()
	// sessionCookie 保存 loginHelper 调用的返回结果，供随后的断言使用。
	sessionCookie := loginHelper(t, handler)
	// call 发送带管理员会话的请求并返回响应记录；body 为空表示无请求体。
	call := func(method, path, body string) *httptest.ResponseRecorder {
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
		return recorder
	}

	// 未登录请求必须被认证层拒绝。
	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/api/v1/buyers/acc1", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("未登录读取应返回 401，got %d", anonymous.Code)
	}

	// cases 覆盖列表、读取与保存的各类失败，每项都必须得到明确的状态码。
	cases := []struct {
		// name 是子用例说明。
		name string
		// method、path、body 是请求内容。
		method, path, body string
		// want 是期望状态码。
		want int
	}{
		{"读取他人账号列表", http.MethodGet, "/api/v1/buyers/other-acc", "", http.StatusForbidden},
		{"读取他人账号", http.MethodGet, "/api/v1/buyers/other-acc/buyer-1/ai-settings", "", http.StatusForbidden},
		{"保存他人账号", http.MethodPut, "/api/v1/buyers/other-acc/buyer-1/ai-settings", `{"ai_override":"enabled"}`, http.StatusForbidden},
		{"读取不存在账号", http.MethodGet, "/api/v1/buyers/ghost/buyer-1/ai-settings", "", http.StatusNotFound},
		{"读取不存在买家", http.MethodGet, "/api/v1/buyers/acc1/ghost-buyer/ai-settings", "", http.StatusNotFound},
		{"保存不存在买家", http.MethodPut, "/api/v1/buyers/acc1/ghost-buyer/ai-settings", `{"ai_override":"enabled"}`, http.StatusNotFound},
		{"请求体不是 JSON", http.MethodPut, "/api/v1/buyers/acc1/buyer-1/ai-settings", `not-json`, http.StatusBadRequest},
		{"覆盖值非法", http.MethodPut, "/api/v1/buyers/acc1/buyer-1/ai-settings", `{"ai_override":"always"}`, http.StatusBadRequest},
	}
	// tc 是当前失败场景。
	for _, tc := range cases {
		// recorder 保存 call 调用的返回结果，供随后的断言使用。
		if recorder := call(tc.method, tc.path, tc.body); recorder.Code != tc.want {
			t.Errorf("%s: 状态码=%d want %d body=%s", tc.name, recorder.Code, tc.want, recorder.Body.String())
		}
	}
	// 所有失败请求之后，买家仍应是默认继承配置。
	var afterFailures buyerAISettingsResponse
	// recorder 保存 call 调用的返回结果，供随后的断言使用。
	recorder := call(http.MethodGet, "/api/v1/buyers/acc1/buyer-1/ai-settings", "")
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &afterFailures) != nil || afterFailures.AIOverride != "inherit" {
		t.Fatalf("失败请求不得留下配置: code=%d %+v", recorder.Code, afterFailures)
	}

	// 保存强制启用后，单条读取与买家列表都应体现 enabled。
	if saved := call(http.MethodPut, "/api/v1/buyers/acc1/buyer-1/ai-settings", `{"ai_override":"enabled"}`); saved.Code != http.StatusOK {
		t.Fatalf("保存强制启用应成功: %d %s", saved.Code, saved.Body.String())
	}
	// list 保存买家列表接口响应解码后的买家集合。
	var list buyerAIListResponse
	// listRecorder 保存 call 调用的返回结果，供随后的断言使用。
	listRecorder := call(http.MethodGet, "/api/v1/buyers/acc1", "")
	if json.Unmarshal(listRecorder.Body.Bytes(), &list) != nil || len(list.Buyers) != 1 || list.Buyers[0].AIOverride != "enabled" || list.Buyers[0].BuyerName != "买家甲" {
		t.Fatalf("买家列表必须反映保存后的 ai_override: %s", listRecorder.Body.String())
	}
	// 重置为继承后，读取恢复默认并且列表回到 inherit。
	if reset := call(http.MethodPut, "/api/v1/buyers/acc1/buyer-1/ai-settings", `{"ai_override":"inherit"}`); reset.Code != http.StatusOK {
		t.Fatalf("重置应成功: %d", reset.Code)
	}
	// resetValue 保存重置后读取到的买家 AI 配置响应。
	var resetValue buyerAISettingsResponse
	// resetRecorder 保存 call 调用的返回结果，供随后的断言使用。
	resetRecorder := call(http.MethodGet, "/api/v1/buyers/acc1/buyer-1/ai-settings", "")
	if json.Unmarshal(resetRecorder.Body.Bytes(), &resetValue) != nil || resetValue.AIOverride != "inherit" {
		t.Fatalf("重置后读取应恢复继承: %s", resetRecorder.Body.String())
	}
	// resetList 保存重置后买家列表接口响应。
	var resetList buyerAIListResponse
	// resetListRecorder 保存 call 调用的返回结果，供随后的断言使用。
	resetListRecorder := call(http.MethodGet, "/api/v1/buyers/acc1", "")
	if json.Unmarshal(resetListRecorder.Body.Bytes(), &resetList) != nil || len(resetList.Buyers) != 1 || resetList.Buyers[0].AIOverride != "inherit" {
		t.Fatalf("重置后列表应恢复继承: %s", resetListRecorder.Body.String())
	}
}
