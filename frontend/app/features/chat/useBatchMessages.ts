import { useEffect, useRef, useState } from 'react';
import { changeBatch, getBatch, type BatchInput, type BatchView } from './api';
/** useBatchMessages 拥有账号任务快照、请求互斥和卸载取消；晚到响应不能更新新页面。 */
export function useBatchMessages(account: string) {
 /** view 和 setView 保存服务端快照，不复用另一个账号的状态。 */
 const [view, setView] = useState<BatchView>({tasks: [], next_at: 0});
 /** error 和 setError 保存面向操作者的失败提示。 */
 const [error, setError] = useState('');
 /** busy 和 setBusy 防止重复提交任务动作。 */
 const [busy, setBusy] = useState(false);
 /** controller 由 effect 持有，账号切换和卸载取消所有请求。 */
 const controller = useRef<AbortController | null>(null);
 /** pending 串行化轮询和动作，避免旧轮询覆盖刚提交的结果。 */
 const pending = useRef(false);
 useEffect(/* 账号生命周期拥有控制器和轮询，退出时取消且清除计时器。 */ () => {
  /** current 是本轮账号请求取消器。 */
  const current = new AbortController(); controller.current = current; pending.current = false;
  setView({tasks: [], next_at: 0}); setError(''); setBusy(false);
  /** refresh 每三秒读取本地任务，不触发平台发送。 */
  const refresh = async () => {
   if (pending.current || !account) return;
   pending.current = true;
   try {
    /** result 是本次本地任务读取结果。 */
    const result = await getBatch(account, current.signal);
    if (!current.signal.aborted) setView(result);
   } catch (failure /* failure 是读取失败原因，卸载取消不展示。 */) {
    if (!current.signal.aborted) setError(failure instanceof Error ? failure.message : '任务读取失败');
   } finally { if (!current.signal.aborted) pending.current = false; }
  };
  void refresh();
  /** timer 只同步本地任务进度，卸载时清理。 */
  const timer = window.setInterval(refresh, 3000);
  return () => { current.abort(); window.clearInterval(timer); };
 }, [account]);
 /** act 仅由用户点击触发，结果不确定时保留服务端记录并刷新核对。 */
 const act = async (input: BatchInput) => {
  /** current 是当前账号生命周期控制器。 */
  const current = controller.current;
  if (!current || current.signal.aborted || pending.current) return;
  pending.current = true; setBusy(true); setError('');
  try {
   /** result 是本次任务动作返回的最新快照。 */
   const result = await changeBatch(account, input, current.signal);
   if (!current.signal.aborted) setView(result);
  } catch (failure /* failure 是用户动作失败原因，不自动重试确认。 */) {
   if (!current.signal.aborted) setError(failure instanceof Error ? failure.message : '任务操作失败，请刷新核对');
  } finally { if (!current.signal.aborted) { pending.current = false; setBusy(false); } }
 };
 return { view, error, busy, act };
}
