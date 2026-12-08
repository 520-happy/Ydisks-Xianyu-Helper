import { beforeEach,describe,expect,test,vi } from 'vitest';

// apiMocks 保存批量消息请求使用的契约客户端替身。
const apiMocks = vi.hoisted(/* apiMockFactory 创建 GET 与 POST 请求替身。 */ () => ({ get: vi.fn(), post: vi.fn() }));

// ContractMockResult 是测试契约请求回调返回的最小响应模型。
interface ContractMockResult {
  // data 是契约客户端解码后的成功数据。
  data?: unknown;
}

vi.mock('../../../shared/api-contract/client', /* contractClientMockFactory 提供批量消息 API 测试依赖。 */ () => ({
  // contractClientMock 暴露当前测试覆盖的 GET 与 POST 方法。
  contractClient: { GET: apiMocks.get, POST: apiMocks.post },
  // runContractRequestMock 执行 feature adapter 构造的请求并返回成功数据。
  runContractRequest: /* runContractRequestMock 执行批量消息 API 请求回调。 */ async (/* execute 是待运行的契约请求动作。 */ execute: (signal: AbortSignal) => Promise<ContractMockResult>) => (await execute(new AbortController().signal)).data,
}));

import { cancelBatchMessage,createBatchMessage,getBatchMessage,getBatchMessageBuyers,getBatchMessageItems,listBatchMessages,previewBatchMessage } from './api';

describe('批量消息 API 适配器', /* batchMessageAPIAdapterSuite 验证路径、DTO 与取消信号映射。 */ () => {
  beforeEach(/* apiMockReset 重置每个用例的请求替身。 */ () => {
    vi.clearAllMocks();
    apiMocks.get.mockResolvedValue({ data: { buyers: [{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', order_count: 2, has_session: true }] } });
    apiMocks.post.mockResolvedValue({ data: { recipients: [], total_count: 0, capped: false } });
  });

  test('读取买家列表时按账号请求并转换行 DTO', /* getBuyersCase 验证 GET 路径参数与取消信号。 */ async () => {
    // buyers 是读取后转换的买家列表。
    const buyers = await getBatchMessageBuyers('account-1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}/buyers', expect.objectContaining({
      params: { path: { cookie_id: 'account-1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(buyers).toEqual([{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', order_count: 2, has_session: true }]);
  });

  test('读取商品列表时按账号请求并只保留标识与标题', /* getItemsCase 验证 GET 查询参数与集合归一。 */ async () => {
    apiMocks.get.mockResolvedValue({ data: { items: [{ item_id: 'item-1', item_title: '商品甲', item_price: '9.9' }] } });
    // items 是读取后转换的商品列表。
    const items = await getBatchMessageItems('account-1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/items', expect.objectContaining({
      params: { query: { cookie_id: 'account-1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(items).toEqual([{ item_id: 'item-1', item_title: '商品甲' }]);
  });

  test('预览收件人时提交模式与消息且不发送', /* previewCase 验证 POST 路径与请求体。 */ async () => {
    apiMocks.post.mockResolvedValue({ data: { recipients: [{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', order_count: 1, has_session: true }], total_count: 1, capped: false } });
    // preview 是预览后转换的收件人结果。
    const preview = await previewBatchMessage('account-1', { mode: 'item', item_id: 'item-1', message: '您好' });
    expect(apiMocks.post).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}/preview', expect.objectContaining({
      params: { path: { cookie_id: 'account-1' } },
      body: { mode: 'item', item_id: 'item-1', receipt_filter: '', message: '您好', delay_seconds: 0, buyer_ids: [] },
      signal: expect.any(AbortSignal),
    }));
    expect(preview.total_count).toBe(1);
    expect(preview.capped).toBe(false);
  });

  test('创建批次时提交完整输入并转换摘要', /* createCase 验证 POST 路径与请求体。 */ async () => {
    apiMocks.post.mockResolvedValue({ data: { id: 'bm_1', cookie_id: 'account-1', mode: 'manual', item_id: '', receipt_filter: '', message: '您好', delay_seconds: 5, status: 'pending', total_count: 1, sent_count: 0, failed_count: 0, skipped_count: 0, error_message: '', created_at: 1000, updated_at: 1000, started_at: 0, finished_at: 0 } });
    // created 是创建后转换的批次摘要。
    const created = await createBatchMessage('account-1', { mode: 'manual', message: '您好', delay_seconds: 5, buyer_ids: ['buyer-1'] });
    expect(apiMocks.post).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}', expect.objectContaining({
      params: { path: { cookie_id: 'account-1' } },
      body: { mode: 'manual', item_id: '', receipt_filter: '', message: '您好', delay_seconds: 5, buyer_ids: ['buyer-1'] },
      signal: expect.any(AbortSignal),
    }));
    expect(created.id).toBe('bm_1');
    expect(created.status).toBe('pending');
  });

  test('读取批次详情时携带账号与批次标识', /* getDetailCase 验证 GET 路径参数。 */ async () => {
    apiMocks.get.mockResolvedValue({ data: { id: 'bm_1', cookie_id: 'account-1', mode: 'item', item_id: 'item-1', receipt_filter: '', message: '您好', delay_seconds: 5, status: 'completed', total_count: 1, sent_count: 1, failed_count: 0, skipped_count: 0, error_message: '', created_at: 1000, updated_at: 1000, started_at: 1000, finished_at: 2000, recipients: [{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', status: 'sent', error_message: '', sent_at: 1500 }] } });
    // detail 是读取后转换的批次详情。
    const detail = await getBatchMessage('account-1', 'bm_1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}/{batch_id}', expect.objectContaining({
      params: { path: { cookie_id: 'account-1', batch_id: 'bm_1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(detail.status).toBe('completed');
    expect(detail.recipients).toHaveLength(1);
    expect(detail.recipients[0].status).toBe('sent');
  });

  test('读取批次列表时按账号请求并转换摘要', /* listCase 验证 GET 路径参数。 */ async () => {
    apiMocks.get.mockResolvedValue({ data: { batches: [] } });
    // batches 是读取后转换的批次摘要列表。
    const batches = await listBatchMessages('account-1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}', expect.objectContaining({
      params: { path: { cookie_id: 'account-1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(batches).toEqual([]);
  });

  test('取消批次时提交取消请求并转换详情', /* cancelCase 验证 POST 路径参数。 */ async () => {
    apiMocks.post.mockResolvedValue({ data: { id: 'bm_1', cookie_id: 'account-1', mode: 'item', item_id: 'item-1', receipt_filter: '', message: '您好', delay_seconds: 5, status: 'cancelled', total_count: 1, sent_count: 0, failed_count: 0, skipped_count: 0, error_message: '', created_at: 1000, updated_at: 1000, started_at: 1000, finished_at: 2000, recipients: [{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', status: 'cancelled', error_message: '', sent_at: 0 }] } });
    // cancelled 是取消后转换的批次详情。
    const cancelled = await cancelBatchMessage('account-1', 'bm_1');
    expect(apiMocks.post).toHaveBeenCalledWith('/api/v1/batch-messages/{cookie_id}/{batch_id}/cancel', expect.objectContaining({
      params: { path: { cookie_id: 'account-1', batch_id: 'bm_1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(cancelled.status).toBe('cancelled');
  });
});
