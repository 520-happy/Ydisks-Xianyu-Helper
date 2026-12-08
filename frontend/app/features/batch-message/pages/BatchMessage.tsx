import { Loader2, Megaphone, RefreshCw, Send, Users } from 'lucide-react';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import type { BatchMessageAccount, BatchMessageCreateInput, BatchMessageDetail, BatchMessageItem, BatchMessageMode, BatchMessagePreview, BatchMessageReceiptFilter, BatchMessageRecipient, BatchMessageStatus, BatchMessageSummary } from '../api';
import { cancelBatchMessage, createBatchMessage, getBatchMessage, getBatchMessageAccounts, getBatchMessageBuyers, getBatchMessageItems, listBatchMessages, previewBatchMessage } from '../api';

// BATCH_MESSAGE_MAX_RUNES 是批量消息内容的最大字符数，与服务端 2000 字上限一致。
const BATCH_MESSAGE_MAX_RUNES = 2000;
// BATCH_MESSAGE_POLL_INTERVAL_MS 是发送中批次详情的轮询间隔毫秒数。
const BATCH_MESSAGE_POLL_INTERVAL_MS = 2000;
// BatchMessageModeOption 是收件人选择模式选项（值、展示文案与说明）。
interface BatchMessageModeOption {
  // value 是模式值：item、manual 或 receipt。
  value: BatchMessageMode;
  // label 是模式展示名称。
  label: string;
  // description 是模式说明文案。
  description: string;
}
// BATCH_MESSAGE_MODE_OPTIONS 按商品、手动、收货顺序提供三种收件人选择模式。
const BATCH_MESSAGE_MODE_OPTIONS: readonly BatchMessageModeOption[] = [
  { value: 'item', label: '按商品买家', description: '买过某个商品的全部买家（已取消与退款中的订单除外）' },
  { value: 'manual', label: '自由选择买家', description: '从买家列表里手动勾选' },
  { value: 'receipt', label: '按收货状态', description: '已收货或未收货的买家，可再按商品过滤' },
];

// BATCH_MESSAGE_STATUS_LABELS 是批次状态的中文展示文案。
const BATCH_MESSAGE_STATUS_LABELS: Readonly<Record<BatchMessageStatus, string>> = {
  pending: '待发送',
  running: '发送中',
  completed: '已完成',
  completed_with_failures: '完成（有失败）',
  failed: '失败',
  cancelled: '已取消',
  interrupted: '已中断',
};

// BATCH_MESSAGE_RECIPIENT_STATUS_LABELS 是收件人状态的中文展示文案。
const BATCH_MESSAGE_RECIPIENT_STATUS_LABELS: Readonly<Record<string, string>> = {
  pending: '待发送',
  sent: '已发送',
  failed: '失败',
  skipped: '已跳过',
  cancelled: '已取消',
  uncertain: '结果不确定',
};

// isBatchMessageTerminal 判断批次是否已到达终态（不再轮询）。
const isBatchMessageTerminal = (status: BatchMessageStatus): boolean =>
  status === 'completed' || status === 'completed_with_failures' || status === 'failed' || status === 'cancelled' || status === 'interrupted';

// BatchMessage 提供批量给买家发消息：三种选人方式、预览确认、后台发送进度与结果。
export const BatchMessage: React.FC = () => {
  // [accounts, setAccounts] 保存账号选择器可用的全部账号摘要。
  const [accounts, setAccounts] = useState<BatchMessageAccount[]>([]);
  // [selectedAccount, setSelectedAccount] 保存当前选中的账号标识。
  const [selectedAccount, setSelectedAccount] = useState<string>('');
  // [mode, setMode] 保存当前收件人选择模式。
  const [mode, setMode] = useState<BatchMessageMode>('item');
  // [items, setItems] 保存当前账号的商品列表（按商品与按收货模式共用）。
  const [items, setItems] = useState<BatchMessageItem[]>([]);
  // [selectedItem, setSelectedItem] 保存按商品模式选中的商品 ID；按收货模式为空表示不过滤商品。
  const [selectedItem, setSelectedItem] = useState<string>('');
  // [receiptFilter, setReceiptFilter] 保存按收货模式的筛选：已收货 / 未收货。
  const [receiptFilter, setReceiptFilter] = useState<BatchMessageReceiptFilter>('not_received');
  // [buyers, setBuyers] 保存当前账号可手动选择的买家列表。
  const [buyers, setBuyers] = useState<BatchMessageRecipient[]>([]);
  // [selectedBuyerIds, setSelectedBuyerIds] 保存手动模式已勾选的买家 ID 集合。
  const [selectedBuyerIds, setSelectedBuyerIds] = useState<ReadonlySet<string>>(new Set());
  // [buyerSearch, setBuyerSearch] 保存手动选择买家列表的搜索关键字。
  const [buyerSearch, setBuyerSearch] = useState<string>('');
  // [message, setMessage] 保存待群发的消息内容。
  const [message, setMessage] = useState<string>('');
  // [delaySeconds, setDelaySeconds] 保存相邻两次发送之间的间隔秒数。
  const [delaySeconds, setDelaySeconds] = useState<number>(5);
  // [preview, setPreview] 保存最近一次收件人预览结果；空表示尚未预览。
  const [preview, setPreview] = useState<BatchMessagePreview | null>(null);
  // [previewing, setPreviewing] 表示收件人预览是否正在请求。
  const [previewing, setPreviewing] = useState(false);
  // [sending, setSending] 表示创建批次是否正在请求。
  const [sending, setSending] = useState(false);
  // [activeBatch, setActiveBatch] 保存当前正在查看的批次详情；空表示未选中批次。
  const [activeBatch, setActiveBatch] = useState<BatchMessageDetail | null>(null);
  // [recentBatches, setRecentBatches] 保存当前账号最近的批次摘要。
  const [recentBatches, setRecentBatches] = useState<BatchMessageSummary[]>([]);
  // [loading, setLoading] 表示买家或商品列表是否正在读取。
  const [loading, setLoading] = useState(false);
  // [errorMessage, setErrorMessage] 保存当前加载、预览或发送失败的用户可见说明。
  const [errorMessage, setErrorMessage] = useState('');
  // [cancelling, setCancelling] 表示取消批次是否正在请求。
  const [cancelling, setCancelling] = useState(false);
  // accountsRequestGeneration 标识账号列表最新一次读取，旧响应不得覆盖较新的结果。
  const accountsRequestGeneration = useRef(0);
  // pickersRequestGeneration 标识商品与买家列表最新一次读取，旧响应不得覆盖较新的结果。
  const pickersRequestGeneration = useRef(0);
  // previewRequestGeneration 标识收件人预览最新一次读取，旧响应不得覆盖较新的结果。
  const previewRequestGeneration = useRef(0);

  // loadAccounts 读取账号摘要并默认选中第一个账号。
  const loadAccounts = useCallback(/* loadAccountsCallback 读取账号列表并初始化选中账号。 */ async () => {
    // requestGeneration 是本次账号读取请求的单调递增代次。
    const requestGeneration = ++accountsRequestGeneration.current;
    try {
      // accountList 是服务端返回的账号摘要集合。
      const accountList = await getBatchMessageAccounts();
      if (requestGeneration !== accountsRequestGeneration.current) return;
      setAccounts(accountList);
      setSelectedAccount(/* previousSelected 是切换账号前保留的选中值，已失效时回退首个账号。 */ previousSelected => previousSelected || accountList[0]?.id || '');
    } catch (error /* error 是账号列表读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      if (requestGeneration !== accountsRequestGeneration.current) return;
      setErrorMessage(error instanceof Error ? error.message : '账号列表加载失败');
    }
  }, []);

  // loadPickers 读取当前选中账号的商品与买家列表（按模式分别使用）。
  const loadPickers = useCallback(/* loadPickersCallback 按当前选中账号刷新商品与买家列表。 */ async (cookieId: string) => {
    if (!cookieId) {
      setItems([]);
      setBuyers([]);
      return;
    }
    // requestGeneration 是本次商品与买家读取请求的单调递增代次。
    const requestGeneration = ++pickersRequestGeneration.current;
    setLoading(true);
    setErrorMessage('');
    try {
      // itemList、buyerList 是服务端返回的商品与买家列表。
      const [itemList, buyerList] = await Promise.all([getBatchMessageItems(cookieId), getBatchMessageBuyers(cookieId)]);
      if (requestGeneration !== pickersRequestGeneration.current) return;
      setItems(itemList);
      setBuyers(buyerList);
    } catch (error /* error 是商品或买家列表读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      if (requestGeneration !== pickersRequestGeneration.current) return;
      setErrorMessage(error instanceof Error ? error.message : '商品或买家列表加载失败');
    } finally {
      if (requestGeneration === pickersRequestGeneration.current) setLoading(false);
    }
  }, []);

  // loadRecentBatches 读取当前选中账号最近的批次摘要。
  const loadRecentBatches = useCallback(/* loadRecentBatchesCallback 按当前选中账号刷新最近批次。 */ async (cookieId: string) => {
    if (!cookieId) {
      setRecentBatches([]);
      return;
    }
    try {
      // batchList 是服务端返回的最近批次摘要。
      const batchList = await listBatchMessages(cookieId);
      setRecentBatches(batchList);
    } catch (error /* error 是最近批次读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      setErrorMessage(error instanceof Error ? error.message : '最近批次加载失败');
    }
  }, []);

  useEffect(/* accountsLoadEffect 在页面打开时读取一次账号摘要。 */ () => {
    void loadAccounts();
  }, [loadAccounts]);

  useEffect(/* pickersLoadEffect 在选中账号变化时读取一次商品、买家与最近批次。 */ () => {
    setPreview(null);
    setActiveBatch(null);
    setSelectedItem('');
    setSelectedBuyerIds(new Set());
    void loadPickers(selectedAccount);
    void loadRecentBatches(selectedAccount);
  }, [selectedAccount, loadPickers, loadRecentBatches]);

  // buildCreateInput 按当前模式与表单拼装创建输入；手动模式用勾选的买家 ID。
  const buildCreateInput = useCallback(/* buildCreateInputCallback 按当前模式拼装创建输入。 */ (): BatchMessageCreateInput => {
    // base 是三种模式共用的创建输入。
    const base: BatchMessageCreateInput = { mode, message, delay_seconds: delaySeconds };
    if (mode === 'item') {
      base.item_id = selectedItem;
    } else if (mode === 'manual') {
      base.buyer_ids = [...selectedBuyerIds];
    } else {
      base.receipt_filter = receiptFilter;
      if (selectedItem) base.item_id = selectedItem;
    }
    return base;
  }, [mode, message, delaySeconds, selectedItem, receiptFilter, selectedBuyerIds]);

  // handlePreview 解析收件人并展示确认面板；不发送任何消息。
  const handlePreview = async (): Promise<void> => {
    if (!selectedAccount || previewing) return;
    // requestGeneration 是本次预览请求的单调递增代次。
    const requestGeneration = ++previewRequestGeneration.current;
    setPreviewing(true);
    setErrorMessage('');
    try {
      // result 是服务端解析出的收件人预览结果。
      const result = await previewBatchMessage(selectedAccount, buildCreateInput());
      if (requestGeneration !== previewRequestGeneration.current) return;
      setPreview(result);
    } catch (error /* error 是收件人预览失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      if (requestGeneration !== previewRequestGeneration.current) return;
      setErrorMessage(error instanceof Error ? error.message : '预览失败，请重试');
    } finally {
      if (requestGeneration === previewRequestGeneration.current) setPreviewing(false);
    }
  };

  // handleSend 在用户确认收件人数后创建批次并启动后台发送，随后开始轮询进度。
  const handleSend = async (): Promise<void> => {
    if (!selectedAccount || !preview || preview.recipients.length === 0 || sending) return;
    setSending(true);
    setErrorMessage('');
    try {
      // created 是服务端创建后返回的批次摘要。
      const created = await createBatchMessage(selectedAccount, buildCreateInput());
      // detail 是创建后立即读取的批次详情（用于展示进度面板）。
      const detail = await getBatchMessage(selectedAccount, created.id);
      setActiveBatch(detail);
      setPreview(null);
      void loadRecentBatches(selectedAccount);
    } catch (error /* error 是创建批次失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      setErrorMessage(error instanceof Error ? error.message : '发送失败，请重试');
    } finally {
      setSending(false);
    }
  };

  // handleCancel 取消当前正在发送的批次。
  const handleCancel = async (): Promise<void> => {
    if (!selectedAccount || !activeBatch || cancelling) return;
    setCancelling(true);
    setErrorMessage('');
    try {
      // cancelled 是服务端取消后返回的批次详情。
      const cancelled = await cancelBatchMessage(selectedAccount, activeBatch.id);
      setActiveBatch(cancelled);
      void loadRecentBatches(selectedAccount);
    } catch (error /* error 是取消批次失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      setErrorMessage(error instanceof Error ? error.message : '取消失败，请重试');
    } finally {
      setCancelling(false);
    }
  };

  // handleViewBatch 读取指定批次的详情并展示在进度面板。
  const handleViewBatch = async (batchId: string): Promise<void> => {
    if (!selectedAccount) return;
    setErrorMessage('');
    try {
      // detail 是服务端返回的批次详情。
      const detail = await getBatchMessage(selectedAccount, batchId);
      setActiveBatch(detail);
    } catch (error /* error 是批次详情读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      setErrorMessage(error instanceof Error ? error.message : '批次详情加载失败');
    }
  };

  useEffect(/* activeBatchPollEffect 在有未终态批次时每 2 秒轮询一次详情，终态或切换批次后停止。 */ () => {
    if (!activeBatch || !selectedAccount || isBatchMessageTerminal(activeBatch.status)) return undefined;
    // timer 是批次详情轮询定时器。
    const timer = setInterval(/* pollTimerCallback 是批次详情轮询回调，每 2 秒读取一次详情。 */ () => {
      void (/* pollRequestCallback 是单次轮询请求回调，读取最新批次详情。 */ async () => {
        try {
          // detail 是轮询到的最新批次详情。
          const detail = await getBatchMessage(selectedAccount, activeBatch.id);
          setActiveBatch(detail);
        } catch (error /* error 是轮询失败原因，忽略单次失败等待下一次轮询。 */) {
          // 轮询失败不打断进度展示，下一次继续。
        }
      })();
    }, BATCH_MESSAGE_POLL_INTERVAL_MS);
    return /* pollCleanupCallback 是轮询清理回调，批次终态或卸载时停止定时器。 */ () => clearInterval(timer);
  }, [activeBatch, selectedAccount]);

  // filteredBuyers 是手动模式按搜索关键字过滤后的买家列表。
  const filteredBuyers = buyers.filter(/* buyer 是当前待匹配搜索关键字的买家。 */ buyer => {
    // keyword 是去除空白后的小写搜索关键字。
    const keyword = buyerSearch.trim().toLowerCase();
    if (!keyword) return true;
    return buyer.buyer_name.toLowerCase().includes(keyword) || buyer.buyer_id.toLowerCase().includes(keyword);
  });
  // noSessionPreviewCount 是预览中无会话将被跳过的收件人数。
  const noSessionPreviewCount = preview?.recipients.filter(/* recipient 是当前待统计的预览收件人。 */ recipient => !recipient.has_session).length ?? 0;
  // messageRunes 是消息内容的当前字符数。
  const messageRunes = [...message].length;
  // canPreview 表示当前表单是否满足预览条件。
  const canPreview = Boolean(selectedAccount) && message.trim().length > 0 && messageRunes <= BATCH_MESSAGE_MAX_RUNES
    && (mode !== 'item' || selectedItem !== '') && (mode !== 'manual' || selectedBuyerIds.size > 0);
  // activeBatchIsRunning 表示当前批次是否仍在发送中（展示取消按钮）。
  const activeBatchIsRunning = activeBatch !== null && (activeBatch.status === 'pending' || activeBatch.status === 'running');

  return (
    <div className="space-y-6">
      <PageHeader
        title="批量发消息"
        description="一次给多位买家发同一条消息：按商品买家、自由勾选买家，或按已收货 / 未收货筛选；发送间隔默认 5 秒，每批最多 100 人。"
      />
      {errorMessage ? (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">{errorMessage}</div>
      ) : null}

      <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm" aria-label="账号与收件人选择">
        <label className="mb-1 block text-sm font-semibold text-slate-700" htmlFor="batch-message-account">账号</label>
        <select
          id="batch-message-account"
          className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          value={selectedAccount}
          onChange={/* accountChangeHandler 是账号选择变化回调，切换后重新读取商品与买家。 */ (event /* event 是账号选择变化事件。 */) => setSelectedAccount(event.target.value)}
        >
          <option value="">请选择账号</option>
          {accounts.map(/* account 是当前账号选择器中的账号摘要。 */ account => (
            <option key={account.id} value={account.id}>{account.nickname || account.username || account.id}</option>
          ))}
        </select>

        <fieldset className="mt-4">
          <legend className="mb-2 text-sm font-semibold text-slate-700">收件人选择方式</legend>
          <div className="grid gap-2 md:grid-cols-3">
            {BATCH_MESSAGE_MODE_OPTIONS.map(/* option 是当前可选的收件人选择模式。 */ option => (
              <label key={option.value} className={`cursor-pointer rounded-lg border p-3 text-sm ${mode === option.value ? 'border-sky-500 bg-sky-50' : 'border-slate-200'}`}>
                <input
                  type="radio"
                  name="batch-message-mode"
                  className="mr-2"
                  checked={mode === option.value}
                  onChange={/* modeChangeHandler 是收件人模式切换回调，切换后清空上一次预览。 */ () => { setMode(option.value); setPreview(null); }}
                />
                <span className="font-semibold">{option.label}</span>
                <span className="mt-1 block text-xs text-slate-500">{option.description}</span>
              </label>
            ))}
          </div>
        </fieldset>

        {mode === 'item' ? (
          <div className="mt-4">
            <label className="mb-1 block text-sm font-semibold text-slate-700" htmlFor="batch-message-item">商品</label>
            <select
              id="batch-message-item"
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              value={selectedItem}
              onChange={/* itemChangeHandler 是商品选择变化回调，切换后清空上一次预览。 */ (event /* event 是商品选择变化事件。 */) => { setSelectedItem(event.target.value); setPreview(null); }}
              disabled={loading}
            >
              <option value="">请选择商品</option>
              {items.map(/* item 是当前商品选择器中的商品。 */ item => (
                <option key={item.item_id} value={item.item_id}>{item.item_title || item.item_id}</option>
              ))}
            </select>
            <p className="mt-1 text-xs text-slate-500">只发给买过该商品的买家；已取消与退款中的订单不算。</p>
          </div>
        ) : null}

        {mode === 'receipt' ? (
          <div className="mt-4 space-y-3">
            <fieldset>
              <legend className="mb-2 text-sm font-semibold text-slate-700">收货状态</legend>
              <div className="flex gap-4 text-sm">
                <label className="flex items-center gap-1">
                  <input type="radio" name="batch-message-receipt" checked={receiptFilter === 'not_received'} onChange={/* receiptNotReceivedHandler 是未收货筛选回调，切换后清空上一次预览。 */ () => { setReceiptFilter('not_received'); setPreview(null); }} />
                  未收货（有进行中订单）
                </label>
                <label className="flex items-center gap-1">
                  <input type="radio" name="batch-message-receipt" checked={receiptFilter === 'received'} onChange={/* receiptReceivedHandler 是已收货筛选回调，切换后清空上一次预览。 */ () => { setReceiptFilter('received'); setPreview(null); }} />
                  已收货（已完成且无进行中订单）
                </label>
              </div>
            </fieldset>
            <div>
              <label className="mb-1 block text-sm font-semibold text-slate-700" htmlFor="batch-message-receipt-item">商品（可选，不过滤则按全部商品）</label>
              <select
                id="batch-message-receipt-item"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                value={selectedItem}
                onChange={/* receiptItemChangeHandler 是收货模式商品过滤变化回调，切换后清空上一次预览。 */ (event /* event 是收货模式商品过滤变化事件。 */) => { setSelectedItem(event.target.value); setPreview(null); }}
                disabled={loading}
              >
                <option value="">全部商品</option>
                {items.map(/* item 是当前商品选择器中的商品。 */ item => (
                  <option key={item.item_id} value={item.item_id}>{item.item_title || item.item_id}</option>
                ))}
              </select>
            </div>
          </div>
        ) : null}

        {mode === 'manual' ? (
          <div className="mt-4">
            <label className="mb-1 block text-sm font-semibold text-slate-700" htmlFor="batch-message-buyer-search">买家（已选 {selectedBuyerIds.size} 人）</label>
            <input
              id="batch-message-buyer-search"
              className="mb-2 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              placeholder="搜索买家昵称或 ID"
              value={buyerSearch}
              onChange={/* buyerSearchHandler 是买家搜索输入回调，按关键字过滤手动选择列表。 */ (event /* event 是买家搜索输入变化事件。 */) => setBuyerSearch(event.target.value)}
            />
            <div className="mb-2 flex gap-2 text-xs">
              <button
                type="button"
                className="rounded border border-slate-300 px-2 py-1"
                onClick={/* selectAllBuyersHandler 是全选当前列表回调，勾选当前过滤出的全部买家。 */ () => setSelectedBuyerIds(new Set(filteredBuyers.map(/* buyer 是当前过滤后的买家。 */ buyer => buyer.buyer_id)))}
              >
                全选当前列表
              </button>
              <button type="button" className="rounded border border-slate-300 px-2 py-1" onClick={/* clearBuyersHandler 是清空选择回调，取消全部已勾选买家。 */ () => setSelectedBuyerIds(new Set())}>
                清空选择
              </button>
            </div>
            {loading ? (
              <p className="flex items-center gap-2 text-sm text-slate-500"><Loader2 className="h-4 w-4 animate-spin" />买家列表加载中…</p>
            ) : (
              <ul className="max-h-64 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2">
                {filteredBuyers.map(/* buyer 是当前待展示的买家。 */ buyer => (
                  <li key={buyer.buyer_id}>
                    <label className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-sm hover:bg-slate-50">
                      <input
                        type="checkbox"
                        checked={selectedBuyerIds.has(buyer.buyer_id)}
                        onChange={/* buyerToggleHandler 是买家勾选变化回调，更新已选买家并清空上一次预览。 */ (event /* event 是买家勾选变化事件。 */) => {
                          setSelectedBuyerIds(/* previousSelected 是勾选前保留的买家 ID 集合。 */ previousSelected => {
                            // nextSelected 是勾选变化后的买家 ID 集合。
                            const nextSelected = new Set(previousSelected);
                            if (event.target.checked) nextSelected.add(buyer.buyer_id);
                            else nextSelected.delete(buyer.buyer_id);
                            return nextSelected;
                          });
                          setPreview(null);
                        }}
                      />
                      <span className="flex-1 truncate">{buyer.buyer_name || buyer.buyer_id}</span>
                      {!buyer.has_session ? <span className="rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-700">无会话</span> : null}
                    </label>
                  </li>
                ))}
                {filteredBuyers.length === 0 ? <li className="px-2 py-3 text-center text-sm text-slate-400">没有匹配的买家</li> : null}
              </ul>
            )}
          </div>
        ) : null}
      </section>

      <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm" aria-label="消息编辑">
        <label className="mb-1 block text-sm font-semibold text-slate-700" htmlFor="batch-message-text">消息内容（{messageRunes}/{BATCH_MESSAGE_MAX_RUNES} 字）</label>
        <textarea
          id="batch-message-text"
          className="min-h-24 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          placeholder="输入要群发给买家的消息，例如：第 12 集更新了，拍下后自动发货"
          value={message}
          onChange={/* messageChangeHandler 是消息内容输入回调，更新待群发的消息。 */ (event /* event 是消息内容输入变化事件。 */) => setMessage(event.target.value)}
        />
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm text-slate-700" htmlFor="batch-message-delay">
            发送间隔
            <select
              id="batch-message-delay"
              className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
              value={delaySeconds}
              onChange={/* delayChangeHandler 是发送间隔选择回调，更新相邻两次发送的间隔秒数。 */ (event /* event 是发送间隔选择变化事件。 */) => setDelaySeconds(Number(event.target.value))}
            >
              {[2, 3, 5, 8, 10, 15, 30].map(/* seconds 是可选的发送间隔秒数。 */ seconds => (
                <option key={seconds} value={seconds}>{seconds} 秒</option>
              ))}
            </select>
          </label>
          <button
            type="button"
            className="inline-flex items-center gap-2 rounded-lg bg-slate-800 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"
            disabled={!canPreview || previewing}
            onClick={/* previewHandler 是预览收件人回调，只解析收件人不发送。 */ () => void handlePreview()}
          >
            {previewing ? <Loader2 className="h-4 w-4 animate-spin" /> : <Users className="h-4 w-4" />}
            预览收件人
          </button>
        </div>
        {messageRunes > BATCH_MESSAGE_MAX_RUNES ? <p className="mt-2 text-sm text-red-600">消息不能超过 {BATCH_MESSAGE_MAX_RUNES} 字</p> : null}
      </section>

      {preview ? (
        <section className="rounded-xl border border-sky-200 bg-sky-50 p-4 shadow-sm" aria-label="发送确认">
          <h2 className="flex items-center gap-2 text-base font-bold text-slate-800"><Megaphone className="h-5 w-5" />确认发送</h2>
          <p className="mt-2 text-sm text-slate-700">
            将发送给 <strong>{preview.total_count}</strong> 位买家
            {preview.capped ? '（已超过单批 100 人上限，仅发送前 100 人，请分批发送）' : ''}
            {noSessionPreviewCount > 0 ? `，其中 ${noSessionPreviewCount} 人无会话将被跳过` : ''}。
          </p>
          <ul className="mt-3 max-h-48 space-y-1 overflow-y-auto rounded-lg border border-sky-100 bg-white p-2 text-sm">
            {preview.recipients.map(/* recipient 是当前预览列表中的收件人。 */ recipient => (
              <li key={recipient.buyer_id} className="flex items-center gap-2 px-2 py-1">
                <span className="flex-1 truncate">{recipient.buyer_name || recipient.buyer_id}</span>
                {recipient.order_count > 0 ? <span className="text-xs text-slate-400">{recipient.order_count} 单</span> : null}
                {!recipient.has_session ? <span className="rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-700">无会话，将跳过</span> : null}
              </li>
            ))}
          </ul>
          <div className="mt-3 flex gap-2">
            <button
              type="button"
              className="inline-flex items-center gap-2 rounded-lg bg-sky-600 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"
              disabled={preview.recipients.length === 0 || sending}
              onClick={/* sendHandler 是确认发送回调，创建批次并启动后台发送。 */ () => void handleSend()}
            >
              {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
              确认发送给 {preview.recipients.length} 人
            </button>
            <button type="button" className="rounded-lg border border-slate-300 px-4 py-2 text-sm" onClick={/* dismissPreviewHandler 是取消确认回调，关闭预览面板不发送。 */ () => setPreview(null)}>
              取消
            </button>
          </div>
        </section>
      ) : null}

      {activeBatch ? (
        <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm" aria-label="发送进度与结果">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-base font-bold text-slate-800">发送进度 · {BATCH_MESSAGE_STATUS_LABELS[activeBatch.status]}</h2>
            {activeBatchIsRunning ? (
              <button
                type="button"
                className="rounded-lg border border-red-300 px-3 py-1.5 text-sm text-red-600 disabled:opacity-50"
                disabled={cancelling}
                onClick={/* cancelBatchHandler 是取消发送回调，停止正在发送的批次。 */ () => void handleCancel()}
              >
                {cancelling ? '取消中…' : '取消发送'}
              </button>
            ) : (
              <button
                type="button"
                className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                onClick={/* refreshBatchHandler 是刷新批次回调，重新读取当前批次详情。 */ () => void handleViewBatch(activeBatch.id)}
              >
                <RefreshCw className="h-4 w-4" />刷新
              </button>
            )}
          </div>
          <p className="mt-2 text-sm text-slate-600">
            共 {activeBatch.total_count} 人 · 已发送 {activeBatch.sent_count} 人 · 失败 {activeBatch.failed_count} 人 · 跳过 {activeBatch.skipped_count} 人
            {activeBatch.error_message ? ` · ${activeBatch.error_message}` : ''}
          </p>
          <p className="mt-1 text-xs text-slate-400">批次 {activeBatch.id} · 创建于 {formatLocalDateTime(activeBatch.created_at)}</p>
          <ul className="mt-3 max-h-64 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2 text-sm">
            {activeBatch.recipients.map(/* recipient 是当前批次的收件人发送结果。 */ recipient => (
              <li key={recipient.buyer_id} className="flex items-center gap-2 px-2 py-1">
                <span className="flex-1 truncate">{recipient.buyer_name || recipient.buyer_id}</span>
                <span className="text-xs text-slate-500">{BATCH_MESSAGE_RECIPIENT_STATUS_LABELS[recipient.status] ?? recipient.status}</span>
                {recipient.error_message ? <span className="max-w-64 truncate text-xs text-red-500" title={recipient.error_message}>{recipient.error_message}</span> : null}
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm" aria-label="最近批次">
        <h2 className="text-base font-bold text-slate-800">最近批次</h2>
        {recentBatches.length === 0 ? (
          <p className="mt-2 text-sm text-slate-400">暂无批次</p>
        ) : (
          <ul className="mt-3 space-y-1 text-sm">
            {recentBatches.map(/* batch 是当前最近批次列表中的批次摘要。 */ batch => (
              <li key={batch.id}>
                <button type="button" className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left hover:bg-slate-50" onClick={/* viewBatchHandler 是查看批次回调，读取指定批次的详情。 */ () => void handleViewBatch(batch.id)}>
                  <span className="flex-1 truncate">{batch.message}</span>
                  <span className="text-xs text-slate-500">{BATCH_MESSAGE_STATUS_LABELS[batch.status]} · {batch.sent_count}/{batch.total_count}</span>
                  <span className="text-xs text-slate-400">{formatLocalDateTime(batch.created_at)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
};
