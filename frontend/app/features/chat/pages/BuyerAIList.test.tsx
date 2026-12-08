// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeEach,describe,expect,test,vi } from 'vitest';
import type { BuyerAIListItem } from '../models';

// buyerAIListMocks 保存买家 AI 列表页面测试使用的 API 替身。
const buyerAIListMocks = vi.hoisted(/* buyerAIListMockFactory 创建买家列表页面共享替身。 */ () => ({
  getAccountDetails: vi.fn(),
  getBuyers: vi.fn(),
  updateBuyerAISettings: vi.fn(),
}));

vi.mock('../api', /* buyerAIListApiMockFactory 提供买家列表页面 API 替身。 */ () => ({
  getAccountDetails: buyerAIListMocks.getAccountDetails,
  getBuyers: buyerAIListMocks.getBuyers,
  updateBuyerAISettings: buyerAIListMocks.updateBuyerAISettings,
}));

vi.mock('../components/BatchMessagePanel', /* 通知面板由独立行为测试验证，原买家开关测试保持隔离。 */ () => ({ BatchMessagePanel: /* 原开关测试无需加载通知面板副作用。 */ () => null }));

import { BuyerAIList } from './BuyerAIList';

// buyerAccounts 是买家列表页面测试使用的两个账号摘要。
const buyerAccounts = [
  { id: 'account-1', enabled: true, auto_confirm: false, nickname: '主账号' },
  { id: 'account-2', enabled: true, auto_confirm: false, nickname: '小号' },
];

// buyerList 是账号一的买家列表：一位跟随、一位强制停用。
const buyerList: BuyerAIListItem[] = [
  { cookie_id: 'account-1', buyer_id: 'buyer-1', buyer_name: '买家甲', buyer_avatar_url: '', last_message_at: 3000, ai_override: 'inherit' },
  { cookie_id: 'account-1', buyer_id: 'buyer-2', buyer_name: '买家乙', buyer_avatar_url: '', last_message_at: 2000, ai_override: 'disabled' },
];

describe('买家 AI 设置页面', /* buyerAIListSuite 验证列表渲染、开关保存、账号切换与过期响应。 */ () => {
  beforeEach(/* buyerAIListMockReset 重置每个用例的 API 替身与默认买家数据。 */ () => {
    vi.clearAllMocks();
    buyerAIListMocks.getAccountDetails.mockResolvedValue(buyerAccounts);
    buyerAIListMocks.getBuyers.mockImplementation(/* getBuyersMock 按账号返回固定买家列表。 */ async (cookieId: string) => cookieId === 'account-1' ? buyerList : []);
    buyerAIListMocks.updateBuyerAISettings.mockImplementation(/* updateMock 返回保存后的规范化配置。 */ async (cookieId: string, buyerId: string, settings: {
      // ai_override 是本次保存的三态覆盖值。
      ai_override: string;
    }) => {
      // savedOverride 是服务端保存后返回的三态覆盖值。
      const savedOverride = settings.ai_override;
      return {
        cookie_id: cookieId,
        buyer_id: buyerId,
        // ai_override 是保存后返回的三态覆盖值。
        ai_override: savedOverride,
      };
    });
  });

  afterEach(/* buyerAIListCleanup 卸载每个用例渲染的页面。 */ () => {
    cleanup();
  });

  test('成功时按买家列出三态开关并高亮当前状态', /* renderBuyersCase 验证列表与开关渲染。 */ async () => {
    render(<BuyerAIList />);
    expect(await screen.findByText('买家甲')).toBeTruthy();
    expect(screen.getByText('买家乙')).toBeTruthy();
    // buyerOneGroup 是买家甲的三态开关组，当前应高亮“跟随”。
    const buyerOneGroup = screen.getByLabelText('买家甲 的 AI 客服开关');
    expect(buyerOneGroup.querySelector('[aria-pressed="true"]')?.textContent).toContain('跟随');
    // buyerTwoGroup 是买家乙的三态开关组，当前应高亮“停用 AI”。
    const buyerTwoGroup = screen.getByLabelText('买家乙 的 AI 客服开关');
    expect(buyerTwoGroup.querySelector('[aria-pressed="true"]')?.textContent).toContain('停用 AI');
    expect(screen.getByText(/共 2 位买家/)).toBeTruthy();
  });

  test('点击开关即保存并同步高亮状态', /* saveOverrideCase 验证开关保存与列表同步。 */ async () => {
    render(<BuyerAIList />);
    await screen.findByText('买家甲');
    // enableButton 是买家甲开关组里的“启用 AI”按钮。
    const enableButton = screen.getByLabelText('买家甲 的 AI 客服开关').querySelectorAll('button')[1];
    fireEvent.click(enableButton);
    await waitFor(/* updateWait 等待保存请求发出。 */ () => {
      expect(buyerAIListMocks.updateBuyerAISettings).toHaveBeenCalledWith('account-1', 'buyer-1', { cookie_id: 'account-1', buyer_id: 'buyer-1', ai_override: 'enabled' });
    });
    await waitFor(/* pressedWait 等待高亮同步到新状态。 */ () => {
      // buyerOneGroup 是保存后重新渲染的买家甲开关组。
      const buyerOneGroup = screen.getByLabelText('买家甲 的 AI 客服开关');
      expect(buyerOneGroup.querySelector('[aria-pressed="true"]')?.textContent).toContain('启用 AI');
    });
  });

  test('切换账号后重新读取对应买家列表', /* switchAccountCase 验证账号切换刷新。 */ async () => {
    render(<BuyerAIList />);
    await screen.findByText('买家甲');
    fireEvent.change(screen.getByLabelText('选择要查看买家的账号'), { target: { value: 'account-2' } });
    await waitFor(/* emptyWait 等待账号二的空列表渲染。 */ () => {
      expect(screen.getByText('该账号下暂无可见会话的买家')).toBeTruthy();
    });
    expect(buyerAIListMocks.getBuyers).toHaveBeenCalledWith('account-2');
  });

  test('读取失败时展示错误提示且不渲染旧列表', /* loadFailureCase 验证失败提示。 */ async () => {
    buyerAIListMocks.getBuyers.mockRejectedValue(new Error('买家列表加载失败'));
    render(<BuyerAIList />);
    expect(await screen.findByRole('alert')).toBeTruthy();
    expect(screen.queryByText('买家甲')).toBeNull();
  });

  test('过期响应不得覆盖较新账号的列表', /* staleResponseCase 验证代次守卫。 */ async () => {
    // deferred 是账号一故意挂起的读取承诺，用于模拟迟到的旧响应。
    let resolveStale: (buyers: BuyerAIListItem[]) => void = () => undefined;
    // stalePromise 是账号一的挂起读取，切换账号后再解析。
    const stalePromise = new Promise<BuyerAIListItem[]>(/* staleResolver 保存迟到旧响应的解析函数。 */ (resolve) => { resolveStale = resolve; });
    buyerAIListMocks.getBuyers.mockImplementation(/* getBuyersStaleMock 账号一挂起、账号二立即返回。 */ async (cookieId: string) => cookieId === 'account-1' ? stalePromise : [{ cookie_id: 'account-2', buyer_id: 'buyer-9', buyer_name: '买家壬', buyer_avatar_url: '', last_message_at: 1000, ai_override: 'enabled' }]);
    render(<BuyerAIList />);
    // accountSelect 是账号切换下拉框。
    const accountSelect = await screen.findByLabelText('选择要查看买家的账号');
    fireEvent.change(accountSelect, { target: { value: 'account-2' } });
    expect(await screen.findByText('买家壬')).toBeTruthy();
    resolveStale(buyerList);
    // staleResolve 是迟到的旧响应解析动作，随后等待一轮微任务。
    await Promise.resolve();
    await waitFor(/* staleGuardWait 等待旧响应被丢弃的断言窗口。 */ () => {
      expect(screen.queryByText('买家甲')).toBeNull();
    });
    expect(screen.getByText('买家壬')).toBeTruthy();
  });
});
