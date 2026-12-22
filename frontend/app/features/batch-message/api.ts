import type {
BatchMessageAccount,
BatchMessageCreateInput,
BatchMessageDetail,
BatchMessageItem,
BatchMessagePreview,
BatchMessageRecipient,
BatchMessageSummary,
} from './models';
import { contractClient, runContractRequest } from '../../../shared/api-contract/client';
import type { RequestControlOptions } from '../../../shared/http/client';
import { collectionFrom } from '../../../shared/http/contract';

export type * from './models';

/** BatchMessageItemDTO 是商品列表接口返回的商品传输对象（仅批量消息选择器需要的字段）。 */
interface BatchMessageItemDTO {
  // item_id 是商品平台标识。
  item_id: string;
  // item_title 是商品标题，缺失时选择器回退到标识。
  item_title?: string;
}

/** BatchMessageSummaryDTO 是批次摘要接口返回的批次传输对象。 */
interface BatchMessageSummaryDTO {
  // id 是批次主键（bm_ 前缀）。
  id: string;
  // cookie_id 是批次所属账号标识。
  cookie_id: string;
  // mode 是收件人选择模式：item、manual 或 receipt。
  mode: BatchMessageSummary['mode'];
  // item_id 是按商品模式选中的商品标识；其他模式为空。
  item_id: string;
  // receipt_filter 是按收货模式的筛选：received、not_received 或空。
  receipt_filter: string;
  // message 是群发的消息内容。
  message: string;
  // delay_seconds 是相邻两次发送之间的间隔秒数。
  delay_seconds: number;
  // status 是批次状态：pending、running、completed、completed_with_failures、failed、cancelled 或 interrupted。
  status: BatchMessageSummary['status'];
  // total_count 是批次收件人总数。
  total_count: number;
  // sent_count 是已发送收件人数。
  sent_count: number;
  // failed_count 是发送失败收件人数。
  failed_count: number;
  // skipped_count 是跳过收件人数（无会话等）。
  skipped_count: number;
  // error_message 是批次级失败或中断原因；成功时为空。
  error_message: string;
  // created_at 是批次创建毫秒时间戳。
  created_at: number;
  // updated_at 是批次最后更新毫秒时间戳。
  updated_at: number;
  // started_at 是批次开始发送毫秒时间戳；未开始为 0。
  started_at: number;
  // finished_at 是批次结束毫秒时间戳；未结束为 0。
  finished_at: number;
}

/** getBatchMessageAccounts 读取批量消息账号选择器使用的非敏感账号摘要。 */
export const getBatchMessageAccounts = async (options?: RequestControlOptions): Promise<BatchMessageAccount[]> => {
  // response 是账号摘要 transport DTO 集合，转换后只向批量消息 UI 暴露非敏感字段。
  const response = await runContractRequest(/* signal 是本次批量消息账号摘要请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/accounts/details', { signal }), options);
  return response.map(/* item 是当前待转换的账号摘要 DTO。 */ item => ({
    id: item.id,
    nickname: item.nickname,
    username: item.username,
  }));
};

/** getBatchMessageItems 读取指定账号的商品列表（仅保留选择器需要的标识与标题）。 */
export const getBatchMessageItems = async (cookieId: string, options?: RequestControlOptions): Promise<BatchMessageItem[]> => {
  // res 是商品列表接口的原始响应，集合可能位于 items、data 或 results 键下。
  const res = await runContractRequest(/* signal 是本次批量消息商品列表请求的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/items', { params: { query: { cookie_id: cookieId } }, signal }), options) as unknown;
  // items 是归一化后的商品集合。
  const items = collectionFrom<BatchMessageItemDTO>(res, ['items', 'data', 'results']);
  return items.map(/* item 是当前待转换的商品 DTO。 */ item => ({
    item_id: item.item_id,
    item_title: item.item_title,
  }));
};

/** getBatchMessageBuyers 读取指定账号下可手动选择的买家列表。 */
export const getBatchMessageBuyers = async (cookieId: string, options?: RequestControlOptions): Promise<BatchMessageRecipient[]> => {
  // response 是生成契约约束的买家列表传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息买家列表读取的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/batch-messages/{cookie_id}/buyers', {
    params: { path: { cookie_id: cookieId } },
    signal,
  }), options);
  return response.buyers.map(/* buyer 是当前待转换的买家列表行 DTO。 */ buyer => ({
    buyer_id: buyer.buyer_id,
    chat_id: buyer.chat_id,
    buyer_name: buyer.buyer_name,
    order_count: buyer.order_count,
    has_session: buyer.has_session,
  }));
};

/** toBatchMessageCreateBody 把批量消息 UI 输入转换为契约请求体。 */
const toBatchMessageCreateBody = (input: BatchMessageCreateInput): Record<string, unknown> => ({
  mode: input.mode,
  item_id: input.item_id || '',
  receipt_filter: input.receipt_filter || '',
  message: input.message,
  delay_seconds: input.delay_seconds ?? 0,
  buyer_ids: input.buyer_ids ?? [],
});

/** previewBatchMessage 解析收件人但不发送；超过上限时只返回前 100 名并置 capped=true。 */
export const previewBatchMessage = async (cookieId: string, input: BatchMessageCreateInput, options?: RequestControlOptions): Promise<BatchMessagePreview> => {
  // response 是生成契约约束的收件人预览传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息收件人预览请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/batch-messages/{cookie_id}/preview', {
    params: { path: { cookie_id: cookieId } },
    body: toBatchMessageCreateBody(input) as never,
    signal,
  }), options);
  return {
    recipients: response.recipients.map(/* recipient 是当前待转换的收件人候选 DTO。 */ recipient => ({
      buyer_id: recipient.buyer_id,
      chat_id: recipient.chat_id,
      buyer_name: recipient.buyer_name,
      order_count: recipient.order_count,
      has_session: recipient.has_session,
    })),
    total_count: response.total_count,
    capped: response.capped,
  };
};

/** toBatchMessageSummary 把批次摘要传输对象转换为 UI 模型。 */
const toBatchMessageSummary = (summary: BatchMessageSummaryDTO): BatchMessageSummary => ({
  id: summary.id,
  cookie_id: summary.cookie_id,
  mode: summary.mode,
  item_id: summary.item_id,
  receipt_filter: summary.receipt_filter,
  message: summary.message,
  delay_seconds: summary.delay_seconds,
  status: summary.status,
  total_count: summary.total_count,
  sent_count: summary.sent_count,
  failed_count: summary.failed_count,
  skipped_count: summary.skipped_count,
  error_message: summary.error_message,
  created_at: summary.created_at,
  updated_at: summary.updated_at,
  started_at: summary.started_at,
  finished_at: summary.finished_at,
});

/** createBatchMessage 创建批次并启动后台发送；调用立即返回批次摘要，发送进度用查询接口轮询。 */
export const createBatchMessage = async (cookieId: string, input: BatchMessageCreateInput, options?: RequestControlOptions): Promise<BatchMessageSummary> => {
  // response 是生成契约约束的批次摘要传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息创建请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/batch-messages/{cookie_id}', {
    params: { path: { cookie_id: cookieId } },
    body: toBatchMessageCreateBody(input) as never,
    signal,
  }), options);
  return toBatchMessageSummary(response);
};

/** getBatchMessage 读取批次及其收件人发送结果。 */
export const getBatchMessage = async (cookieId: string, batchId: string, options?: RequestControlOptions): Promise<BatchMessageDetail> => {
  // response 是生成契约约束的批次详情传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息详情读取的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/batch-messages/{cookie_id}/{batch_id}', {
    params: { path: { cookie_id: cookieId, batch_id: batchId } },
    signal,
  }), options);
  return {
    ...toBatchMessageSummary(response),
    recipients: response.recipients.map(/* recipient 是当前待转换的收件人发送结果 DTO。 */ recipient => ({
      buyer_id: recipient.buyer_id,
      chat_id: recipient.chat_id,
      buyer_name: recipient.buyer_name,
      status: recipient.status,
      error_message: recipient.error_message,
      sent_at: recipient.sent_at,
    })),
  };
};

/** listBatchMessages 读取账号最近的批次（不含收件人明细）。 */
export const listBatchMessages = async (cookieId: string, options?: RequestControlOptions): Promise<BatchMessageSummary[]> => {
  // response 是生成契约约束的批次列表传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息列表读取的超时与取消控制信号。 */ signal => contractClient.GET('/api/v1/batch-messages/{cookie_id}', {
    params: { path: { cookie_id: cookieId } },
    signal,
  }), options);
  return response.batches.map(/* batch 是当前待转换的批次摘要 DTO。 */ batch => toBatchMessageSummary(batch));
};

/** cancelBatchMessage 取消指定批次并返回取消后的批次详情。 */
export const cancelBatchMessage = async (cookieId: string, batchId: string, options?: RequestControlOptions): Promise<BatchMessageDetail> => {
  // response 是生成契约约束的取消后批次详情传输对象。
  const response = await runContractRequest(/* signal 是本次批量消息取消请求的超时与取消控制信号。 */ signal => contractClient.POST('/api/v1/batch-messages/{cookie_id}/{batch_id}/cancel', {
    params: { path: { cookie_id: cookieId, batch_id: batchId } },
    signal,
  }), options);
  return {
    ...toBatchMessageSummary(response),
    recipients: response.recipients.map(/* recipient 是当前待转换的收件人发送结果 DTO。 */ recipient => ({
      buyer_id: recipient.buyer_id,
      chat_id: recipient.chat_id,
      buyer_name: recipient.buyer_name,
      status: recipient.status,
      error_message: recipient.error_message,
      sent_at: recipient.sent_at,
    })),
  };
};
