// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { BatchMessageAccount, BatchMessageDetail, BatchMessageItem, BatchMessageRecipient } from '../models';

// batchMessageMocks 保存批量消息页面测试使用的 API 替身。
const batchMessageMocks = vi.hoisted(/* batchMessageMockFactory 创建批量消息页面共享替身。 */ () => ({
  getBatchMessageAccounts: vi.fn(),
  getBatchMessageItems: vi.fn(),
  getBatchMessageBuyers: vi.fn(),
  previewBatchMessage: vi.fn(),
  createBatchMessage: vi.fn(),
  getBatchMessage: vi.fn(),
  listBatchMessages: vi.fn(),
  cancelBatchMessage: vi.fn(),
}));

vi.mock('../api', /* batchMessageApiMockFactory 提供批量消息页面 API 替身。 */ () => ({
  getBatchMessageAccounts: batchMessageMocks.getBatchMessageAccounts,
  getBatchMessageItems: batchMessageMocks.getBatchMessageItems,
  getBatchMessageBuyers: batchMessageMocks.getBatchMessageBuyers,
  previewBatchMessage: batchMessageMocks.previewBatchMessage,
  createBatchMessage: batchMessageMocks.createBatchMessage,
  getBatchMessage: batchMessageMocks.getBatchMessage,
  listBatchMessages: batchMessageMocks.listBatchMessages,
  cancelBatchMessage: batchMessageMocks.cancelBatchMessage,
}));

import { BatchMessage } from './BatchMessage';

// batchAccounts 是批量消息页面测试使用的两个账号摘要。
const batchAccounts: BatchMessageAccount[] = [
  { id: 'account-1', nickname: '主账号' },
  { id: 'account-2', nickname: '小号' },
];

// batchItems 是账号一的商品列表。
const batchItems: BatchMessageItem[] = [
  { item_id: 'item-1', item_title: '商品甲' },
  { item_id: 'item-2', item_title: '商品乙' },
];

// batchBuyers 是账号一的买家列表：一位有会话、一位无会话。
const batchBuyers: BatchMessageRecipient[] = [
  { buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', order_count: 2, has_session: true },
  { buyer_id: 'buyer-2', chat_id: '', buyer_name: '买家乙', order_count: 1, has_session: false },
];

// batchDetail 是轮询到的终态批次详情。
const batchDetail: BatchMessageDetail = {
  id: 'bm_1', cookie_id: 'account-1', mode: 'item', item_id: 'item-1', receipt_filter: '', message: '第 12 集更新了',
  delay_seconds: 5, status: 'completed', total_count: 2, sent_count: 1, failed_count: 0, skipped_count: 1,
  error_message: '', created_at: 1000, updated_at: 1000, started_at: 1000, finished_at: 2000,
  recipients: [
    { buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', status: 'sent', error_message: '', sent_at: 1500 },
    { buyer_id: 'buyer-2', chat_id: '', buyer_name: '买家乙', status: 'skipped', error_message: '该买家没有可发送的会话', sent_at: 0 },
  ],
};

describe('批量发消息页面', /* batchMessageSuite 验证模式切换、预览确认、发送进度与取消。 */ () => {
  beforeEach(/* batchMessageMockReset 重置每个用例的 API 替身与默认数据。 */ () => {
    vi.clearAllMocks();
    batchMessageMocks.getBatchMessageAccounts.mockResolvedValue(batchAccounts);
    batchMessageMocks.getBatchMessageItems.mockImplementation(/* getItemsMock 按账号返回固定商品列表。 */ async (cookieId: string) => cookieId === 'account-1' ? batchItems : []);
    batchMessageMocks.getBatchMessageBuyers.mockImplementation(/* getBuyersMock 按账号返回固定买家列表。 */ async (cookieId: string) => cookieId === 'account-1' ? batchBuyers : []);
    batchMessageMocks.listBatchMessages.mockResolvedValue([]);
    batchMessageMocks.previewBatchMessage.mockResolvedValue({ recipients: batchBuyers, total_count: 2, capped: false });
    batchMessageMocks.createBatchMessage.mockResolvedValue({ ...batchDetail, status: 'running', sent_count: 0, skipped_count: 0, recipients: undefined });
    batchMessageMocks.getBatchMessage.mockResolvedValue(batchDetail);
    batchMessageMocks.cancelBatchMessage.mockResolvedValue({ ...batchDetail, status: 'cancelled' });
  });

  afterEach(/* batchMessageCleanup 卸载每个用例渲染的页面。 */ () => {
    cleanup();
  });

  test('成功时展示三种选人模式与账号选择器', /* renderModesCase 验证模式与账号渲染。 */ async () => {
    render(<BatchMessage />);
    expect(await screen.findByText('按商品买家')).toBeTruthy();
    expect(screen.getByText('自由选择买家')).toBeTruthy();
    expect(screen.getByText('按收货状态')).toBeTruthy();
    expect(screen.getByLabelText('账号')).toBeTruthy();
    expect(screen.getByText('暂无批次')).toBeTruthy();
  });

  test('按商品预览后确认发送并展示终态进度', /* itemPreviewSendCase 验证预览确认与发送进度。 */ async () => {
    render(<BatchMessage />);
    await screen.findByText('商品甲');
    // itemSelect 是按商品模式的商品选择器。
    const itemSelect = screen.getByLabelText('商品');
    fireEvent.change(itemSelect, { target: { value: 'item-1' } });
    // messageInput 是消息内容输入框。
    const messageInput = screen.getByLabelText(/消息内容/);
    fireEvent.change(messageInput, { target: { value: '第 12 集更新了' } });
    fireEvent.click(screen.getByText('预览收件人'));
    await waitFor(/* previewWait 等待预览请求发出。 */ () => {
      expect(batchMessageMocks.previewBatchMessage).toHaveBeenCalledWith('account-1', expect.objectContaining({ mode: 'item', item_id: 'item-1', message: '第 12 集更新了' }));
    });
    // previewSentence 是预览确认句的段落（收件人数以粗体嵌套，需按完整文本匹配）。
    const previewSentence = await screen.findByText(/* previewSentenceMatcher 按完整文本匹配预览确认句段落。 */ (_, element) => element?.tagName === 'P' && (element.textContent ?? '').includes('将发送给 2 位买家'));
    expect(previewSentence).toBeTruthy();
    fireEvent.click(screen.getByText('确认发送给 2 人'));
    await waitFor(/* createWait 等待创建请求发出。 */ () => {
      expect(batchMessageMocks.createBatchMessage).toHaveBeenCalledWith('account-1', expect.objectContaining({ mode: 'item', item_id: 'item-1' }));
    });
    expect(await screen.findByText(/发送进度 · 已完成/)).toBeTruthy();
    expect(screen.getByText(/共 2 人 · 已发送 1 人 · 失败 0 人 · 跳过 1 人/)).toBeTruthy();
    expect(screen.getByText('该买家没有可发送的会话')).toBeTruthy();
  });

  test('手动模式勾选买家后才能预览', /* manualSelectCase 验证手动勾选与预览门禁。 */ async () => {
    render(<BatchMessage />);
    await screen.findByText('按商品买家');
    fireEvent.click(screen.getByText('自由选择买家'));
    expect(await screen.findByPlaceholderText('搜索买家昵称或 ID')).toBeTruthy();
    expect(screen.getByText('买家甲')).toBeTruthy();
    expect(screen.getByText('无会话')).toBeTruthy();
    // previewButton 是预览收件人按钮；未勾选或未输入消息时应禁用。
    const previewButton = screen.getByText('预览收件人');
    expect((previewButton as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(/消息内容/), { target: { value: '您好' } });
    fireEvent.click(screen.getByLabelText(/买家甲/));
    await waitFor(/* enabledWait 等待勾选后预览按钮可用。 */ () => {
      expect((screen.getByText('预览收件人') as HTMLButtonElement).disabled).toBe(false);
    });
    fireEvent.click(screen.getByText('预览收件人'));
    await waitFor(/* manualPreviewWait 等待手动模式预览请求发出。 */ () => {
      expect(batchMessageMocks.previewBatchMessage).toHaveBeenCalledWith('account-1', expect.objectContaining({ mode: 'manual', buyer_ids: ['buyer-1'] }));
    });
  });

  test('按收货模式预览时提交收货筛选', /* receiptPreviewCase 验证收货筛选提交。 */ async () => {
    render(<BatchMessage />);
    await screen.findByText('按商品买家');
    fireEvent.click(screen.getByText('按收货状态'));
    // messageInput 是消息内容输入框。
    const messageInput = screen.getByLabelText(/消息内容/);
    fireEvent.change(messageInput, { target: { value: '记得确认收货' } });
    fireEvent.click(screen.getByText('预览收件人'));
    await waitFor(/* receiptPreviewWait 等待收货模式预览请求发出。 */ () => {
      expect(batchMessageMocks.previewBatchMessage).toHaveBeenCalledWith('account-1', expect.objectContaining({ mode: 'receipt', receipt_filter: 'not_received', message: '记得确认收货' }));
    });
  });

  test('预览失败时展示错误信息且不进入确认', /* previewErrorCase 验证预览失败处理。 */ async () => {
    batchMessageMocks.previewBatchMessage.mockRejectedValue(new Error('没有可发送的买家'));
    render(<BatchMessage />);
    await screen.findByText('商品甲');
    fireEvent.change(screen.getByLabelText('商品'), { target: { value: 'item-1' } });
    fireEvent.change(screen.getByLabelText(/消息内容/), { target: { value: '您好' } });
    fireEvent.click(screen.getByText('预览收件人'));
    expect(await screen.findByText('没有可发送的买家')).toBeTruthy();
    expect(screen.queryByText(/确认发送给/)).toBeNull();
  });

  test('发送中取消批次后展示已取消状态', /* cancelCase 验证发送中取消。 */ async () => {
    // runningDetail 是发送中的批次详情（首次读取未终态，用于触发取消按钮）。
    const runningDetail: BatchMessageDetail = { ...batchDetail, status: 'running', sent_count: 0, skipped_count: 0, recipients: [{ buyer_id: 'buyer-1', chat_id: 'chat-1', buyer_name: '买家甲', status: 'pending', error_message: '', sent_at: 0 }] };
    batchMessageMocks.getBatchMessage.mockResolvedValueOnce(runningDetail);
    render(<BatchMessage />);
    await screen.findByText('商品甲');
    fireEvent.change(screen.getByLabelText('商品'), { target: { value: 'item-1' } });
    fireEvent.change(screen.getByLabelText(/消息内容/), { target: { value: '第 12 集更新了' } });
    fireEvent.click(screen.getByText('预览收件人'));
    await screen.findByText(/* previewSentenceMatcher 按完整文本匹配预览确认句段落。 */ (_, element) => element?.tagName === 'P' && (element.textContent ?? '').includes('将发送给 2 位买家'));
    fireEvent.click(screen.getByText('确认发送给 2 人'));
    expect(await screen.findByText('取消发送')).toBeTruthy();
    fireEvent.click(screen.getByText('取消发送'));
    await waitFor(/* cancelWait 等待取消请求发出。 */ () => {
      expect(batchMessageMocks.cancelBatchMessage).toHaveBeenCalledWith('account-1', 'bm_1');
    });
    expect(await screen.findByText(/发送进度 · 已取消/)).toBeTruthy();
  });

  test('切换账号后重新读取对应商品与买家', /* switchAccountCase 验证账号切换刷新。 */ async () => {
    render(<BatchMessage />);
    await screen.findByText('按商品买家');
    fireEvent.click(screen.getByText('自由选择买家'));
    await screen.findByText('买家甲');
    fireEvent.change(screen.getByLabelText('账号'), { target: { value: 'account-2' } });
    await waitFor(/* emptyWait 等待账号二的空买家列表渲染。 */ () => {
      expect(screen.queryByText('买家甲')).toBeNull();
    });
    expect(batchMessageMocks.getBatchMessageItems).toHaveBeenCalledWith('account-2');
  });
});
