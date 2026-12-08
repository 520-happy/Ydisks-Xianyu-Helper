package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestBatchMessageHandlersContract 验证批量消息六个操作的真实成功响应符合 OpenAPI 契约，
// 并断言买家列表、收件人预览、创建、查询、列表与取消返回的状态与计数一致。
// 注意：测试服务器的聊天发送端口未装配在线发送器，创建的批次会因发送服务不可用而失败，
// 因此断言终态为 failed（发送 0 人、失败 1 人、其余取消），覆盖发送停止分支。
func TestBatchMessageHandlersContract(t *testing.T) {
	// srv、store、cleanup 是带管理员账号 acc1 的 HTTP 测试服务及其存储。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是写入夹具时使用的独立上下文。
	ctx := context.Background()
	// 管理员账号 acc1 下有两名买家：甲已收货、乙未收货。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO chat_sessions
		(cookie_id, chat_id, buyer_id, buyer_name, item_id, last_message_at, is_visible, user_hidden_at)
		VALUES ('acc1','chat-a','buyer-a','买家甲','item-1',3000,1,0),
		       ('acc1','chat-b','buyer-b','买家乙','item-1',2000,1,0)`); execErr != nil {
		t.Fatal(execErr)
	}
	// execErr 是订单夹具写入失败原因。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO orders
		(order_id, item_id, buyer_id, order_status, cookie_id, version)
		VALUES ('order-a','item-1','buyer-a','completed','acc1',1),
		       ('order-b','item-1','buyer-b','shipped','acc1',1)`); execErr != nil {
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

	// buyersRequest、buyersRecorder 是手动选择买家列表读取请求及其响应。
	buyersRequest, buyersRecorder := call(http.MethodGet, "/api/v1/batch-messages/acc1/buyers", "")
	assertOpenAPISuccessResponse(t, buyersRequest, buyersRecorder)
	// buyers 保存买家列表接口响应解码后的买家集合。
	var buyers batchMessageBuyersResponse
	// err 保存买家列表响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(buyersRecorder.Body.Bytes(), &buyers); err != nil || len(buyers.Buyers) != 2 || buyers.Buyers[0].BuyerID != "buyer-a" || !buyers.Buyers[0].HasSession {
		t.Fatalf("买家列表成功响应异常: body=%s err=%v", buyersRecorder.Body.String(), err)
	}

	// previewRequest、previewRecorder 是按商品预览收件人的请求及其响应。
	previewRequest, previewRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1/preview", `{"mode":"item","item_id":"item-1","message":"第 12 集更新了"}`)
	assertOpenAPISuccessResponse(t, previewRequest, previewRecorder)
	// preview 保存预览接口响应解码后的收件人结果。
	var preview batchMessagePreviewResponse
	// err 保存预览响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(previewRecorder.Body.Bytes(), &preview); err != nil || preview.TotalCount != 2 || preview.Capped || len(preview.Recipients) != 2 {
		t.Fatalf("按商品预览成功响应异常: body=%s err=%v", previewRecorder.Body.String(), err)
	}

	// receivedRequest、receivedRecorder 是按已收货预览收件人的请求及其响应。
	receivedRequest, receivedRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1/preview", `{"mode":"receipt","receipt_filter":"received","message":"求个好评"}`)
	assertOpenAPISuccessResponse(t, receivedRequest, receivedRecorder)
	// received 保存已收货预览接口响应解码后的收件人结果。
	var received batchMessagePreviewResponse
	// err 保存已收货预览响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(receivedRecorder.Body.Bytes(), &received); err != nil || received.TotalCount != 1 || received.Recipients[0].BuyerID != "buyer-a" {
		t.Fatalf("已收货预览成功响应异常: body=%s err=%v", receivedRecorder.Body.String(), err)
	}

	// notReceivedRequest、notReceivedRecorder 是按未收货预览收件人的请求及其响应。
	notReceivedRequest, notReceivedRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1/preview", `{"mode":"receipt","receipt_filter":"not_received","message":"记得确认收货"}`)
	assertOpenAPISuccessResponse(t, notReceivedRequest, notReceivedRecorder)
	// notReceived 保存未收货预览接口响应解码后的收件人结果。
	var notReceived batchMessagePreviewResponse
	// err 保存未收货预览响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(notReceivedRecorder.Body.Bytes(), &notReceived); err != nil || notReceived.TotalCount != 1 || notReceived.Recipients[0].BuyerID != "buyer-b" {
		t.Fatalf("未收货预览成功响应异常: body=%s err=%v", notReceivedRecorder.Body.String(), err)
	}

	// createRequest、createRecorder 是创建批次的请求及其响应。
	createRequest, createRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1", `{"mode":"item","item_id":"item-1","message":"第 12 集更新了","delay_seconds":2}`)
	assertOpenAPISuccessResponse(t, createRequest, createRecorder)
	// created 保存创建接口响应解码后的批次摘要。
	var created batchMessageSummaryResponse
	// err 保存创建响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil || created.ID == "" || created.TotalCount != 2 || created.DelaySeconds != 2 {
		t.Fatalf("创建成功响应异常: body=%s err=%v", createRecorder.Body.String(), err)
	}

	// getRequest、getRecorder 是轮询批次详情的请求及其响应；等待批次到达终态 failed。
	// finished 保存轮询到的终态批次详情。
	var finished batchMessageDetailResponse
	// deadline 是等待批次终态的截止时间。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		// pollRecorder 是单次轮询请求的响应。
		_, pollRecorder := call(http.MethodGet, "/api/v1/batch-messages/acc1/"+created.ID, "")
		if pollRecorder.Code != http.StatusOK {
			t.Fatalf("轮询批次详情失败: status=%d body=%s", pollRecorder.Code, pollRecorder.Body.String())
		}
		// pollErr 保存单次轮询响应解码失败原因。
		pollErr := json.Unmarshal(pollRecorder.Body.Bytes(), &finished)
		if pollErr != nil {
			t.Fatalf("轮询批次详情解码失败: body=%s err=%v", pollRecorder.Body.String(), pollErr)
		}
		if finished.Status == "failed" || finished.Status == "completed" || finished.Status == "completed_with_failures" || finished.Status == "cancelled" || finished.Status == "interrupted" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if finished.Status != "failed" || finished.SentCount != 0 || finished.FailedCount != 1 || len(finished.Recipients) != 2 {
		t.Fatalf("批次终态异常（测试服务器发送不可用，应失败 1 人、取消 1 人）: %+v", finished)
	}
	// getRequest、getRecorder 是终态批次详情的成功响应断言请求及其响应。
	getRequest, getRecorder := call(http.MethodGet, "/api/v1/batch-messages/acc1/"+created.ID, "")
	assertOpenAPISuccessResponse(t, getRequest, getRecorder)

	// listRequest、listRecorder 是批次列表读取请求及其响应。
	listRequest, listRecorder := call(http.MethodGet, "/api/v1/batch-messages/acc1", "")
	assertOpenAPISuccessResponse(t, listRequest, listRecorder)
	// list 保存批次列表接口响应解码后的批次集合。
	var list batchMessageListResponse
	// err 保存批次列表响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &list); err != nil || len(list.Batches) != 1 || list.Batches[0].ID != created.ID {
		t.Fatalf("批次列表成功响应异常: body=%s err=%v", listRecorder.Body.String(), err)
	}

	// pendingBatchID 是直接写入库的待取消批次主键（绕过后台发送，避免与运行态竞速）。
	pendingBatchID := "bm_pending00000001"
	// execErr 是待取消批次夹具写入失败原因。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO batch_messages
		(id, cookie_id, mode, item_id, receipt_filter, message, delay_seconds, status, total_count, sent_count, failed_count, skipped_count, error_message, created_at, updated_at, started_at, finished_at)
		VALUES (?, 'acc1', 'manual', '', '', '您好', 5, 'pending', 1, 0, 0, 0, '', 1000, 1000, 0, 0)`, pendingBatchID); execErr != nil {
		t.Fatal(execErr)
	}
	// execErr 是收件人夹具写入失败原因。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO batch_message_recipients
		(batch_id, buyer_id, chat_id, buyer_name, status, error_message, sent_at, created_at, updated_at)
		VALUES (?, 'buyer-a', 'chat-a', '买家甲', 'pending', '', 0, 1000, 1000)`, pendingBatchID); execErr != nil {
		t.Fatal(execErr)
	}
	// cancelRequest、cancelRecorder 是取消待发送批次的请求及其响应。
	cancelRequest, cancelRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1/"+pendingBatchID+"/cancel", "")
	assertOpenAPISuccessResponse(t, cancelRequest, cancelRecorder)
	// cancelled 保存取消接口响应解码后的批次详情。
	var cancelled batchMessageDetailResponse
	// err 保存取消响应解码失败原因，随后断言它是否符合该场景的预期。
	if err := json.Unmarshal(cancelRecorder.Body.Bytes(), &cancelled); err != nil || cancelled.Status != "cancelled" || cancelled.Recipients[0].Status != "cancelled" {
		t.Fatalf("取消成功响应异常: body=%s err=%v", cancelRecorder.Body.String(), err)
	}

	// emptyRequest、emptyRecorder 是空消息创建的请求及其响应；应返回 400。
	_, emptyRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1", `{"mode":"item","item_id":"item-1","message":""}`)
	if emptyRecorder.Code != http.StatusBadRequest {
		t.Fatalf("空消息创建应返回 400，实际：status=%d body=%s", emptyRecorder.Code, emptyRecorder.Body.String())
	}
	// missingRequest、missingRecorder 是读取不存在批次的请求及其响应；应返回 404。
	_, missingRecorder := call(http.MethodGet, "/api/v1/batch-messages/acc1/bm_missing", "")
	if missingRecorder.Code != http.StatusNotFound {
		t.Fatalf("不存在的批次应返回 404，实际：status=%d body=%s", missingRecorder.Code, missingRecorder.Body.String())
	}
	// finishedCancelRequest、finishedCancelRecorder 是取消已终态批次的请求及其响应；应返回 409。
	_, finishedCancelRecorder := call(http.MethodPost, "/api/v1/batch-messages/acc1/"+created.ID+"/cancel", "")
	if finishedCancelRecorder.Code != http.StatusConflict {
		t.Fatalf("取消已终态批次应返回 409，实际：status=%d body=%s", finishedCancelRecorder.Code, finishedCancelRecorder.Body.String())
	}
}

// TestBatchMessageHandlersOwnership 验证批量消息接口对非所属账号返回 403。
func TestBatchMessageHandlersOwnership(t *testing.T) {
	// srv、store、cleanup 是带管理员账号 acc1 的 HTTP 测试服务及其存储。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是写入夹具时使用的独立上下文。
	ctx := context.Background()
	// otherUserID、otherCookieID 是另一用户的账号：管理员无权访问。
	if _, execErr := store.DB.ExecContext(ctx, `INSERT INTO users (username, email, password_hash) VALUES ('other', 'other@e.com', 'pw')`); execErr != nil {
		t.Fatal(execErr)
	}
	// otherUser 是新插入的另一用户行。
	otherUser, otherUserErr := store.Users.GetByUsername(ctx, "other")
	if otherUserErr != nil {
		t.Fatal(otherUserErr)
	}
	if // saveErr 是保存另一用户账号的错误。
	saveErr := store.Cookies.Save(ctx, "acc2", "cv=other", otherUser.ID); saveErr != nil {
		t.Fatal(saveErr)
	}
	// handler、sessionCookie 是完整路由树及管理员会话。
	handler := srv.Router()
	// sessionCookie 保存 loginHelper 调用的返回结果，供随后的断言使用。
	sessionCookie := loginHelper(t, handler)
	// request 是管理员访问另一用户账号买家列表的请求。
	request := httptest.NewRequest(http.MethodGet, "/api/v1/batch-messages/acc2/buyers", nil)
	request.AddCookie(sessionCookie)
	// recorder 保存请求响应记录。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("访问非所属账号应返回 403，实际：status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
