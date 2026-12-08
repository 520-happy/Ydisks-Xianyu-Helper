// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
/** mocks 只替换本地任务接口，测试不连接平台。 */
const mocks = vi.hoisted(/* 创建无外部副作用的任务 API 替身。 */ () => ({getBatch: vi.fn(), changeBatch: vi.fn()}));
vi.mock('../api', /* 替换任务 adapter 的读取与写入。 */ () => mocks);
import { BatchMessagePanel } from './BatchMessagePanel';
/** preview 是服务端冻结的正文和唯一买家，确认必须使用其 ID。 */
const preview = {next_at:0,tasks:[{id:'task-1',text:'冻结通知',status:'draft',created_at:1,recipients:[{buyer_id:'b',name:'模拟买家',chat_id:'c',item_id:'i',status:'pending',message_key:''}]}]};
beforeEach(/* 每个用例独立初始化任务接口。 */ () => {vi.clearAllMocks();mocks.getBatch.mockResolvedValue({tasks:[],next_at:0});mocks.changeBatch.mockResolvedValue(preview);});
afterEach(/* 卸载组件同时取消请求与轮询计时器。 */ () => cleanup());
test('预览不确认，确认绑定冻结快照，编辑输入不改变已预览内容', /* 覆盖成功预览、显式确认和记录展示。 */ async () => {
 render(<BatchMessagePanel account="a"/>);
 await waitFor(/* 等待初始化任务读取完成。 */ () => expect(mocks.getBatch).toHaveBeenCalled());
 fireEvent.change(screen.getByLabelText('批量通知正文'),{target:{value:'原始通知'}});
 fireEvent.click(screen.getByText('生成接收人预览'));
 await screen.findByText('冻结通知');
 expect(mocks.changeBatch.mock.calls[0][1].action).toBe('preview');
 fireEvent.change(screen.getByLabelText('批量通知正文'),{target:{value:'后来修改'}});
 fireEvent.click(screen.getByText('确认向以上 1 位买家发送'));
 await waitFor(/* 确认只提交服务端任务 ID，不提交新草稿正文。 */ () => expect(mocks.changeBatch).toHaveBeenLastCalledWith('a',{action:'confirm',id:'task-1'},expect.any(AbortSignal)));
});
test('错误可见且不会自动重试确认', /* 操作失败后保留人工刷新核对的入口。 */ async () => {
 mocks.changeBatch.mockRejectedValue(new Error('版本冲突'));
 render(<BatchMessagePanel account="a"/>);
 await act(/* 排空首次任务读取微任务。 */ async () => {});
 fireEvent.change(screen.getByLabelText('批量通知正文'),{target:{value:'通知'}});fireEvent.click(screen.getByText('生成接收人预览'));
 expect((await screen.findByRole('alert')).textContent).toContain('版本冲突');expect(mocks.changeBatch).toHaveBeenCalledTimes(1);
});
test('切换账号时取消旧读取，晚到旧响应不覆盖新账号', /* 模拟账号一旧请求在账号二之后完成。 */ async () => {
 /** resolveOld 保存旧请求的完成入口。 */
 let resolveOld: (value: typeof preview) => void = () => {};
 mocks.getBatch.mockImplementation(/* account 用于隔离两个账号的任务响应。 */ (account: string) => account==='a'?new Promise(/* resolve 保存旧响应回调。 */ resolve=>{resolveOld=resolve;}):Promise.resolve({tasks:[],next_at:0}));
 /** page 持有可切换账号的测试渲染器。 */
 const page=render(<BatchMessagePanel key="a" account="a"/>);
 page.rerender(<BatchMessagePanel key="b" account="b"/>);
 await act(/* 旧响应晚到时组件已经卸载。 */ async ()=>{resolveOld(preview);});
 expect(screen.queryByText('冻结通知')).toBeNull();expect(mocks.getBatch.mock.calls[0][1].aborted).toBe(true);
});
test('暂停、继续和取消均使用现有任务 ID', /* 控制按钮只写状态，不触发任何聊天发送接口。 */ async () => {
 mocks.getBatch.mockResolvedValue({...preview,tasks:[{...preview.tasks[0],status:'running'}]});
 mocks.changeBatch.mockResolvedValue({...preview,tasks:[{...preview.tasks[0],status:'paused'}]});
 render(<BatchMessagePanel account="a"/>);
 fireEvent.click(await screen.findByText('暂停任务'));await screen.findByText('继续任务');
 expect(mocks.changeBatch.mock.calls[0][1]).toEqual({action:'pause',id:'task-1'});
 fireEvent.click(screen.getByText('继续任务'));
 await waitFor(/* 等待继续请求完成并清除互斥标记。 */ ()=>expect(mocks.changeBatch).toHaveBeenCalledTimes(2));
 await act(/* 排空动作收口微任务。 */ async()=>{});
 fireEvent.click(screen.getByText('取消任务'));
 await waitFor(/* 校验取消仍定位同一个持久化任务。 */ ()=>expect(mocks.changeBatch).toHaveBeenLastCalledWith('a',{action:'cancel',id:'task-1'},expect.any(AbortSignal)));
});
