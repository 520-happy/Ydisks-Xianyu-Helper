// BatchMessageMode 是批量消息收件人选择模式：按商品 / 手动选择 / 按收货状态。
export type BatchMessageMode = 'item' | 'manual' | 'receipt';

// BatchMessageReceiptFilter 是按收货模式的筛选：已收货 / 未收货。
export type BatchMessageReceiptFilter = 'received' | 'not_received';

// BatchMessageStatus 是批量消息批次的状态。
export type BatchMessageStatus = 'pending' | 'running' | 'completed' | 'completed_with_failures' | 'failed' | 'cancelled' | 'interrupted';

// BatchMessageRecipientStatus 是批量消息单个收件人的状态。
export type BatchMessageRecipientStatus = 'pending' | 'sent' | 'failed' | 'skipped' | 'cancelled' | 'uncertain';

/** BatchMessageAccount 是批量消息账号选择器使用的非敏感账号摘要。 */
export interface BatchMessageAccount {
  /** id 是账号标识。 */
  id: string;
  /** nickname 是账号昵称。 */
  nickname?: string;
  /** username 是账号用户名。 */
  username?: string;
}

/** BatchMessageItem 是批量消息商品选择器使用的最小商品模型。 */
export interface BatchMessageItem {
  /** item_id 是平台商品标识。 */
  item_id: string;
  /** item_title 是商品标题。 */
  item_title?: string;
}

/** BatchMessageRecipient 是批量消息的收件人候选。 */
export interface BatchMessageRecipient {
  /** buyer_id 是买家平台标识。 */
  buyer_id: string;
  /** chat_id 是可发送的会话 ID；为空表示该买家当前无可见会话，发送时跳过。 */
  chat_id: string;
  /** buyer_name 是买家展示昵称。 */
  buyer_name: string;
  /** order_count 是该买家符合筛选条件的订单数；手动模式为 0。 */
  order_count: number;
  /** has_session 表示该买家是否有可发送的会话。 */
  has_session: boolean;
}

/** BatchMessagePreview 是收件人预览结果。 */
export interface BatchMessagePreview {
  /** recipients 是解析出的收件人（不超过单批次上限 100）。 */
  recipients: BatchMessageRecipient[];
  /** total_count 是解析出的收件人总数（含被上限截掉的部分）。 */
  total_count: number;
  /** capped 表示收件人总数超过单批次上限，列表已被截断。 */
  capped: boolean;
}

/** BatchMessageRecipientResult 是单个收件人的发送结果。 */
export interface BatchMessageRecipientResult {
  /** buyer_id 是收件买家 ID。 */
  buyer_id: string;
  /** chat_id 是发送目标会话 ID；为空表示发送时无会话而跳过。 */
  chat_id: string;
  /** buyer_name 是收件买家昵称快照。 */
  buyer_name: string;
  /** status 是收件人状态。 */
  status: BatchMessageRecipientStatus;
  /** error_message 是该收件人的失败或跳过原因。 */
  error_message: string;
  /** sent_at 是发送成功时的毫秒时间戳，0 表示未发送。 */
  sent_at: number;
}

/** BatchMessageSummary 是批量消息批次摘要（不含收件人明细）。 */
export interface BatchMessageSummary {
  /** id 是批次主键。 */
  id: string;
  /** cookie_id 是批次所属账号。 */
  cookie_id: string;
  /** mode 是收件人选择模式。 */
  mode: BatchMessageMode;
  /** item_id 是按商品模式的商品 ID（可选收货筛选也用它）。 */
  item_id: string;
  /** receipt_filter 是按收货模式的筛选。 */
  receipt_filter: string;
  /** message 是群发的文本内容。 */
  message: string;
  /** delay_seconds 是相邻两次发送之间的间隔秒数。 */
  delay_seconds: number;
  /** status 是批次状态。 */
  status: BatchMessageStatus;
  /** total_count 是收件人总数。 */
  total_count: number;
  /** sent_count 是已发送成功的收件人数。 */
  sent_count: number;
  /** failed_count 是发送失败的收件人数。 */
  failed_count: number;
  /** skipped_count 是被跳过的收件人数。 */
  skipped_count: number;
  /** error_message 是批次级失败原因。 */
  error_message: string;
  /** created_at 是批次创建毫秒时间戳。 */
  created_at: number;
  /** updated_at 是批次更新毫秒时间戳。 */
  updated_at: number;
  /** started_at 是批次开始发送毫秒时间戳，0 表示未开始。 */
  started_at: number;
  /** finished_at 是批次结束毫秒时间戳，0 表示未结束。 */
  finished_at: number;
}

/** BatchMessageDetail 是批量消息批次详情（含收件人发送结果）。 */
export interface BatchMessageDetail extends BatchMessageSummary {
  /** recipients 是批次的收件人发送结果。 */
  recipients: BatchMessageRecipientResult[];
}

/** BatchMessageCreateInput 是创建与预览批量消息的输入。 */
export interface BatchMessageCreateInput {
  /** mode 是收件人选择模式。 */
  mode: BatchMessageMode;
  /** item_id 是按商品模式的商品 ID；按收货模式为可选商品过滤。 */
  item_id?: string;
  /** receipt_filter 是按收货模式的筛选。 */
  receipt_filter?: BatchMessageReceiptFilter;
  /** message 是群发的文本内容。 */
  message: string;
  /** delay_seconds 是发送间隔秒数；省略时服务端用默认值 5。 */
  delay_seconds?: number;
  /** buyer_ids 是手动模式勾选的买家 ID 列表。 */
  buyer_ids?: string[];
}
