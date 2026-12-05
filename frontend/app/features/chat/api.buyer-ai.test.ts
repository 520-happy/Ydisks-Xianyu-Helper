import { beforeEach,describe,expect,test,vi } from 'vitest';

// apiMocks 保存买家级 AI 请求使用的契约客户端替身。
const apiMocks = vi.hoisted(/* apiMockFactory 创建 GET 与 PUT 请求替身。 */ () => ({ get: vi.fn(), put: vi.fn() }));

// ContractMockResult 是测试契约请求回调返回的最小响应模型。
interface ContractMockResult {
  // data 是契约客户端解码后的成功数据。
  data?: unknown;
}

vi.mock('../../../shared/api-contract/client', /* contractClientMockFactory 提供买家级 AI API 测试依赖。 */ () => ({
  // contractClientMock 暴露当前测试覆盖的 GET 与 PUT 方法。
  contractClient: { GET: apiMocks.get, PUT: apiMocks.put },
  // contractMultipartBodyMock 保留其他导出以满足聊天 API 模块初始化。
  contractMultipartBody: <T>(/* form 是调用方提交的原生表单。 */ form: FormData) => form as unknown as T,
  // runContractRequestMock 执行 feature adapter 构造的请求并返回成功数据。
  runContractRequest: /* runContractRequestMock 执行聊天 API 请求回调。 */ async (/* execute 是待运行的契约请求动作。 */ execute: (signal: AbortSignal) => Promise<ContractMockResult>) => (await execute(new AbortController().signal)).data,
}));

import { getBuyerAISettings,getBuyers,updateBuyerAISettings } from './api';

describe('买家级 AI API 适配器', /* buyerAIAPIAdapterSuite 验证路径、DTO 与取消信号映射。 */ () => {
  beforeEach(/* apiMockReset 重置每个用例的请求替身。 */ () => {
    vi.clearAllMocks();
    apiMocks.get.mockResolvedValue({ data: { buyers: [{ cookie_id: 'account-1', buyer_id: 'buyer-1', buyer_name: '买家甲', buyer_avatar_url: '', last_message_at: 3000, ai_override: 'inherit' }] } });
    apiMocks.put.mockResolvedValue({ data: { cookie_id: 'account-1', buyer_id: 'buyer-1', ai_override: 'disabled' } });
  });

  test('读取买家列表时按账号请求并转换行 DTO', /* getBuyersCase 验证 GET 路径参数与取消信号。 */ async () => {
    // buyers 是读取后转换的买家列表。
    const buyers = await getBuyers('account-1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/buyers/{cookie_id}', expect.objectContaining({
      params: { path: { cookie_id: 'account-1' } },
      signal: expect.any(AbortSignal),
    }));
    expect(buyers).toHaveLength(1);
    expect(buyers[0]).toEqual({ cookie_id: 'account-1', buyer_id: 'buyer-1', buyer_name: '买家甲', buyer_avatar_url: '', last_message_at: 3000, ai_override: 'inherit' });
  });

  test('读取单个买家配置时携带账号与买家标识', /* getSettingsCase 验证 GET 路径参数与取消信号。 */ async () => {
    apiMocks.get.mockResolvedValue({ data: { cookie_id: 'account-1', buyer_id: 'buyer-1', ai_override: 'inherit' } });
    await getBuyerAISettings('account-1', 'buyer-1');
    expect(apiMocks.get).toHaveBeenCalledWith('/api/v1/buyers/{cookie_id}/{buyer_id}/ai-settings', expect.objectContaining({
      params: { path: { cookie_id: 'account-1', buyer_id: 'buyer-1' } },
      signal: expect.any(AbortSignal),
    }));
  });

  test('保存买家开关时只提交三态覆盖值', /* putSettingsCase 验证 PUT 请求不会多带无关字段。 */ async () => {
    await updateBuyerAISettings('account-1', 'buyer-1', { cookie_id: 'account-1', buyer_id: 'buyer-1', ai_override: 'disabled' });
    expect(apiMocks.put).toHaveBeenCalledWith('/api/v1/buyers/{cookie_id}/{buyer_id}/ai-settings', expect.objectContaining({
      params: { path: { cookie_id: 'account-1', buyer_id: 'buyer-1' } },
      body: { ai_override: 'disabled' },
      signal: expect.any(AbortSignal),
    }));
  });
});
