import { useState } from 'react';
import { useBatchMessages } from '../useBatchMessages';
/** statusLabels 将服务端记录翻译为可核对的任务和投递状态。 */
const statusLabels: Record<string, string> = {draft: '待确认', running: '执行中', paused: '已暂停', cancelled: '已取消', completed: '已完成', needs_review: '异常停止，需人工核对', pending: '待发送', sending: '发送中或结果待核对', sent: '已发送'};
/** BatchMessagePanel 展示售后交易通知预览和逐项投递记录，账号切换通过 key 重置草稿。 */
export function BatchMessagePanel({account}: {/** account 是已选中的管理账号。 */ account: string}) {
 /** text 和 setText 保存尚未预览的通知正文。 */
 const [text, setText] = useState('');
 /** search 和 setSearch 保存昵称或买家标识筛选。 */
 const [search, setSearch] = useState('');
 /** item 和 setItem 保存商品筛选。 */
 const [item, setItem] = useState('');
 /** since 和 setSince 保存最近消息起始日期。 */
 const [since, setSince] = useState('');
 /** until 和 setUntil 保存最近消息截止日期。 */
 const [until, setUntil] = useState('');
 /** view、error、busy 和 act 由任务 Hook 管理请求生命周期。 */
 const {view, error, busy, act} = useBatchMessages(account);
 return <section className="rounded-2xl border border-gray-200 bg-white p-4 space-y-3" aria-label="买家批量通知">
  <h2 className="font-bold">买家批量售后 / 交易通知</h2>
  <p className="text-sm text-gray-500">从本地最近 500 条可见会话筛选已确认的买家，按买家去重，每次最多 100 人。每账号至少间隔 30 秒发送一条；关闭页面后继续执行。暂停和取消在当前发送结束后生效。</p>
  <div className="flex flex-wrap gap-2">
   <input className="ios-input" aria-label="通知买家筛选" placeholder="昵称或买家 ID" value={search} onChange={/* e 保存筛选输入。 */ e=>setSearch(e.target.value)}/>
   <input className="ios-input" aria-label="通知商品 ID" placeholder="商品 ID（可选）" value={item} onChange={/* e 保存商品筛选。 */ e=>setItem(e.target.value)}/>
   <label>最近消息从 <input type="date" aria-label="通知开始日期" value={since} onChange={/* e 保存起始日期。 */ e=>setSince(e.target.value)}/></label>
   <label>至 <input type="date" aria-label="通知结束日期" value={until} onChange={/* e 保存截止日期。 */ e=>setUntil(e.target.value)}/></label>
  </div>
  <textarea className="ios-input w-full" aria-label="批量通知正文" maxLength={1000} placeholder="填写售后或交易通知（最多 1000 字）" value={text} onChange={/* e 保存原始正文供预览冻结。 */ e=>setText(e.target.value)}/>
  <button className="ios-btn-primary px-4 py-2" disabled={busy || !text.trim()} onClick={/* 预览只创建草稿，不发送。 */ ()=>void act({action:'preview',text,search,item_id:item,since:since?new Date(since+'T00:00:00').getTime():0,until:until?new Date(until+'T23:59:59.999').getTime():0})}>生成接收人预览</button>
  {error && <p role="alert">{error}</p>}
  {view.tasks.slice().reverse().map(/* task 是冻结正文和目标的持久化快照。 */ task=><article key={task.id} className="border-t pt-3 space-y-2">
   <div className="font-bold">{statusLabels[task.status] || task.status} · {task.recipients.length} 位买家</div>
   <pre className="whitespace-pre-wrap text-sm">{task.text}</pre>
   {task.status==='draft' && <button disabled={busy} className="ios-btn-primary px-4 py-2" onClick={/* 确认绑定当前完整预览，不读取已编辑的草稿输入。 */ ()=>void act({action:'confirm',id:task.id})}>确认向以上 {task.recipients.length} 位买家发送</button>}
   {task.status==='running' && <button disabled={busy} onClick={/* 暂停只阻止后续领取。 */ ()=>void act({action:'pause',id:task.id})}>暂停任务</button>}
   {task.status==='paused' && <button disabled={busy} onClick={/* 继续只领取尚未发送项。 */ ()=>void act({action:'resume',id:task.id})}>继续任务</button>}
   {!['cancelled','completed'].includes(task.status) && <button disabled={busy} className="ml-4" onClick={/* 取消保留已有记录，不撤回已发消息。 */ ()=>void act({action:'cancel',id:task.id})}>取消任务</button>}
   <p className="text-xs text-gray-500">遇到异常即停止且不自动重试。若长期显示“发送中”，请先在聊天中核对结果，再取消任务；不要重复创建同一通知。</p>
   <details open={task.status==='draft'}><summary>接收人和状态记录</summary><ul>
    {task.recipients.map(/* recipient 是唯一买家的冻结目标与发送状态。 */ recipient=><li key={recipient.buyer_id} className="text-sm py-1">{recipient.name || recipient.buyer_id} · {recipient.buyer_id} · 商品 {recipient.item_id || '未知'} · {statusLabels[recipient.status] || recipient.status}{recipient.message_key && ` · 消息 ${recipient.message_key}`}</li>)}
   </ul></details>
  </article>)}
 </section>;
}
