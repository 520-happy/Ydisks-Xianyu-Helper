import { BatchMessagePanel } from '../components/BatchMessagePanel';
import { Bot,BotOff,Loader2,RefreshCw,User } from 'lucide-react';
import React,{ useCallback,useEffect,useRef,useState } from 'react';
import { formatLocalDateTime } from '../../../../dateTime';
import { PageHeader } from '../../../../shared/ui/PageHeader';
import type { AccountDetail,BuyerAIListItem,BuyerAIOverride } from '../api';
import { getAccountDetails,getBuyers,updateBuyerAISettings } from '../api';

// BuyerAIOverrideOption 描述三态控件中的单个可选策略。
interface BuyerAIOverrideOption {
  // value 是提交给服务端的买家级覆盖值。
  value: BuyerAIOverride;
  // label 是三态控件中的简短标题。
  label: string;
  // description 说明该策略与商品级、账号级 AI 开关的关系。
  description: string;
}

// BUYER_AI_OVERRIDE_OPTIONS 按继承、启用、停用顺序提供稳定的三态选项。
const BUYER_AI_OVERRIDE_OPTIONS: readonly BuyerAIOverrideOption[] = [
  { value: 'inherit', label: '跟随', description: '跟随商品与账号的 AI 客服开关' },
  { value: 'enabled', label: '启用 AI', description: '该买家始终允许 AI 客服参与回复' },
  { value: 'disabled', label: '停用 AI', description: '该买家跳过 AI，继续使用其他回复规则' },
];

// BuyerAIList 按账号列出全部买家及其 AI 客服开关，开关即改即存。
export const BuyerAIList: React.FC = () => {
  // [accounts, setAccounts] 保存账号选择器可用的全部账号摘要。
  const [accounts, setAccounts] = useState<AccountDetail[]>([]);
  // [selectedAccount, setSelectedAccount] 保存当前选中的账号标识。
  const [selectedAccount, setSelectedAccount] = useState<string>('');
  // [buyers, setBuyers] 保存当前账号的买家列表及其 AI 覆盖值。
  const [buyers, setBuyers] = useState<BuyerAIListItem[]>([]);
  // [loading, setLoading] 表示买家列表是否正在读取。
  const [loading, setLoading] = useState(false);
  // [errorMessage, setErrorMessage] 保存当前加载或保存失败的用户可见说明。
  const [errorMessage, setErrorMessage] = useState('');
  // [savingBuyerId, setSavingBuyerId] 保存正在保存开关的买家标识，同一时间只允许一个在途保存。
  const [savingBuyerId, setSavingBuyerId] = useState<string | null>(null);
  // accountsRequestGeneration 标识账号列表最新一次读取，旧响应不得覆盖较新的结果。
  const accountsRequestGeneration = useRef(0);
  // buyersRequestGeneration 标识买家列表最新一次读取，旧响应不得覆盖较新的刷新结果。
  const buyersRequestGeneration = useRef(0);

  // accountName 把账号标识转为选择器展示用的名称。
  const accountName = useCallback(/* accountNameCallback 按昵称或标识生成账号展示名称。 */ (cookieId: string): string => {
    // account 是当前待展示的账号摘要。
    const account = accounts.find(/* candidate 是当前待匹配的账号摘要。 */ candidate => candidate.id === cookieId);
    // name 是账号昵称或用户名，缺失时回退到截断后的账号标识。
    const name = account?.nickname || account?.username || '';
    return name ? `${name} · ${cookieId.slice(0, 6)}` : `账号 ${cookieId.slice(0, 8)}`;
  }, [accounts]);

  // loadAccounts 读取账号摘要并默认选中第一个账号。
  const loadAccounts = useCallback(/* loadAccountsCallback 读取账号列表并初始化选中账号。 */ async () => {
    // requestGeneration 是本次账号读取请求的单调递增代次。
    const requestGeneration = ++accountsRequestGeneration.current;
    try {
      // accountList 是服务端返回的账号摘要集合。
      const accountList = await getAccountDetails();
      if (requestGeneration !== accountsRequestGeneration.current) return;
      setAccounts(accountList);
      setSelectedAccount(/* previousSelected 是切换账号前保留的选中值，已失效时回退首个账号。 */ previousSelected => previousSelected || accountList[0]?.id || '');
    } catch (error /* error 是账号列表读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      if (requestGeneration !== accountsRequestGeneration.current) return;
      setErrorMessage(error instanceof Error ? error.message : '账号列表加载失败');
    }
  }, []);

  // loadBuyers 读取当前选中账号的买家列表。
  const loadBuyers = useCallback(/* loadBuyersCallback 按当前选中账号刷新买家列表。 */ async (cookieId: string) => {
    if (!cookieId) {
      setBuyers([]);
      return;
    }
    // requestGeneration 是本次买家列表读取请求的单调递增代次。
    const requestGeneration = ++buyersRequestGeneration.current;
    setLoading(true);
    setErrorMessage('');
    try {
      // buyerList 是服务端返回的买家列表及其 AI 覆盖值。
      const buyerList = await getBuyers(cookieId);
      if (requestGeneration !== buyersRequestGeneration.current) return;
      setBuyers(buyerList);
    } catch (error /* error 是买家列表读取失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      if (requestGeneration !== buyersRequestGeneration.current) return;
      setErrorMessage(error instanceof Error ? error.message : '买家列表加载失败');
    } finally {
      if (requestGeneration === buyersRequestGeneration.current) setLoading(false);
    }
  }, []);

  useEffect(/* accountsLoadEffect 在页面打开时读取一次账号摘要。 */ () => {
    void loadAccounts();
  }, [loadAccounts]);

  useEffect(/* buyersLoadEffect 在选中账号变化时读取一次买家列表。 */ () => {
    void loadBuyers(selectedAccount);
  }, [selectedAccount, loadBuyers]);

  // handleOverrideChange 保存单个买家的 AI 覆盖状态，成功后同步回列表。
  const handleOverrideChange = async (buyer: BuyerAIListItem, override: BuyerAIOverride): Promise<void> => {
    if (savingBuyerId !== null || buyer.ai_override === override) return;
    setSavingBuyerId(buyer.buyer_id);
    setErrorMessage('');
    try {
      // saved 是服务端保存后返回的规范化买家配置。
      const saved = await updateBuyerAISettings(selectedAccount, buyer.buyer_id, { cookie_id: selectedAccount, buyer_id: buyer.buyer_id, ai_override: override });
      setBuyers(/* previousBuyers 是保存前保留的买家列表，成功后只更新该买家一行。 */ previousBuyers => previousBuyers.map(/* candidate 是当前待比对的买家行。 */ candidate => candidate.buyer_id === buyer.buyer_id ? { ...candidate, ai_override: saved.ai_override } : candidate));
    } catch (error /* error 是买家开关保存失败原因，仅记录通用错误对象而不输出敏感会话内容。 */) {
      setErrorMessage(error instanceof Error ? error.message : '保存失败，请重试');
    } finally {
      setSavingBuyerId(null);
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="买家 AI 设置"
        description="按买家单独开关 AI 客服：停用后 AI 不再回复该买家，启用后即使账号或商品关了 AI 也会回复；默认跟随商品与账号。"
      >
        <button
          type="button"
          onClick={/* refreshHandler 是刷新按钮回调，重新读取当前账号的买家列表。 */ () => void loadBuyers(selectedAccount)}
          disabled={loading || !selectedAccount}
          className="ios-btn-primary flex items-center gap-2 rounded-xl px-4 py-2 text-sm font-bold disabled:opacity-50"
        >
          <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
          刷新
        </button>
      </PageHeader>

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <label htmlFor="buyer-ai-account" className="text-sm font-bold text-gray-700">账号</label>
        <div className="relative sm:w-80">
          <User className="pointer-events-none absolute left-4 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400" />
          <select
            id="buyer-ai-account"
            aria-label="选择要查看买家的账号"
            className="ios-input w-full rounded-xl py-3 pl-10 pr-9 text-sm"
            value={selectedAccount}
            onChange={/* changeHandler 是账号切换回调，切换后重新读取买家列表。 */ e => setSelectedAccount(e.target.value)}
          >
            <option value="">请选择账号</option>
            {accounts.map(/* account 是当前待渲染的账号选项。 */ account => (
              <option key={account.id} value={account.id}>{accountName(account.id)}</option>
            ))}
          </select>
        </div>
      </div>

      {selectedAccount && <BatchMessagePanel key={selectedAccount} account={selectedAccount} />}

      {errorMessage && (
        <div role="alert" className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm font-medium text-red-700">
          {errorMessage}
        </div>
      )}

      {loading ? (
        <div className="flex items-center justify-center gap-2 rounded-2xl bg-white py-16 text-sm font-medium text-gray-500" role="status" aria-label="正在加载买家列表">
          <Loader2 className="h-5 w-5 animate-spin" />
          正在加载买家列表…
        </div>
      ) : !selectedAccount ? (
        <div className="rounded-2xl bg-white py-16 text-center text-sm font-medium text-gray-500">请先选择账号</div>
      ) : buyers.length === 0 ? (
        <div className="rounded-2xl bg-white py-16 text-center text-sm font-medium text-gray-500">该账号下暂无可见会话的买家</div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-gray-100 bg-white shadow-sm">
          {buyers.map(/* buyer 是当前待渲染的买家行。 */ buyer => (
            <div key={buyer.buyer_id} className="flex flex-col gap-3 border-b border-gray-100 px-4 py-4 last:border-b-0 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex min-w-0 items-center gap-3">
                {buyer.buyer_avatar_url ? (
                  <img src={buyer.buyer_avatar_url} alt="" className="h-10 w-10 shrink-0 rounded-full object-cover" />
                ) : (
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-gray-100 text-sm font-bold text-gray-500" aria-hidden="true">
                    {(buyer.buyer_name || '?').slice(0, 1)}
                  </span>
                )}
                <div className="min-w-0">
                  <div className="truncate text-sm font-bold text-gray-900">{buyer.buyer_name || '未知买家'}</div>
                  <div className="truncate text-xs text-gray-400">
                    {buyer.buyer_id}
                    {buyer.last_message_at > 0 && ` · 最近消息 ${formatLocalDateTime(buyer.last_message_at)}`}
                  </div>
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-1 rounded-xl bg-gray-100 p-1" role="group" aria-label={`${buyer.buyer_name || buyer.buyer_id} 的 AI 客服开关`}>
                {BUYER_AI_OVERRIDE_OPTIONS.map(/* option 是当前待渲染的三态选项。 */ option => {
                  // active 表示该选项是否为买家当前生效的 AI 覆盖状态。
                  const active = buyer.ai_override === option.value;
                  // saving 表示该买家正在保存开关，此时禁用全部选项。
                  const saving = savingBuyerId === buyer.buyer_id;
                  return (
                    <button
                      key={option.value}
                      type="button"
                      title={option.description}
                      disabled={saving}
                      aria-pressed={active}
                      onClick={/* overrideHandler 是三态开关回调，保存该买家的 AI 覆盖状态。 */ () => void handleOverrideChange(buyer, option.value)}
                      className={`flex items-center gap-1 rounded-lg px-3 py-1.5 text-xs font-bold transition-colors disabled:opacity-50 ${active ? 'bg-white text-gray-900 shadow-sm' : 'text-gray-500 hover:text-gray-900'}`}
                    >
                      {option.value === 'enabled' && <Bot className="h-3.5 w-3.5" />}
                      {option.value === 'disabled' && <BotOff className="h-3.5 w-3.5" />}
                      {option.label}
                    </button>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      )}

      {buyers.length > 0 && (
        <p className="text-xs text-gray-400">
          共 {buyers.length} 位买家，其中{buyers.filter(/* buyer 是当前待统计的买家行。 */ buyer => buyer.ai_override === 'enabled').length} 位强制启用 AI、
          {buyers.filter(/* buyer 是当前待统计的买家行。 */ buyer => buyer.ai_override === 'disabled').length} 位强制停用 AI，
          其余跟随商品与账号设置。
        </p>
      )}
    </div>
  );
};
