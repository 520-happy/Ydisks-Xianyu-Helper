# Batch Messaging Guide

[中文](批量发消息.zh-CN) | English

Batch messaging sends one text message to many buyers. Pick the recipients first, preview them, then confirm before anything is sent. Nothing is sent automatically: a batch only runs when you confirm it on this page.

## 1. Open the page

Sidebar → **批量发消息** (`/app/batch-message`). Pick an account, then pick one of the three recipient modes.

## 2. Recipient modes

- **By item** (`item`): every buyer who purchased a specific item. Orders that were cancelled or are being refunded do not count.
- **Manual selection** (`manual`): tick individual buyers from the buyer list. Search by buyer name or ID; “全选当前列表” selects the filtered list. Buyers without a chat session are shown with a “无会话” tag and are skipped when sending.
- **By receipt status** (`receipt`): buyers filtered by whether they have confirmed receipt. Optionally narrow to one item; leave the item blank to cover all items.

### Receipt status mapping

Order status is stored raw in `orders.order_status` (numeric codes and aliases), so the filter expands each side to its raw values:

- **Received** (`received`): the buyer has at least one completed order and no active orders (for the selected item when an item filter is given). Completed expands to raw values `completed`, `4`, `11`.
- **Not received** (`not_received`): the buyer has at least one active (paid but not completed) order. Active expands to raw values `pending_ship`, `paid`, `2`, `pending_delivery`, `shipped`, `3`.
- Unpaid orders (`processing`, code `1`) are deliberately excluded: “not received” means paid orders that have not been completed yet.
- Cancelled (`cancelled`, `6`, `8`, `10`, `12`) and refunding (`refunding`, `5`, `7`, `9`) orders never count as buyers for either side.

## 3. Compose, preview, confirm

1. Write the message (at most 2000 characters).
2. Choose the delay between sends: 2–30 seconds, default 5 seconds. The delay plus the existing per-account pacing (≥ 2 seconds per account) keeps sends well below Xianyu’s spam/rate-limit flags.
3. Click **预览收件人**: the page resolves the recipients without sending anything and shows the count. When the resolved list exceeds the 100-recipient cap, only the first 100 are kept — send the rest in a second batch.
4. Click **确认发送给 N 人**: the batch is created and sending starts in the background. You can leave the page; the batch record keeps the results.

## 4. Progress, results, cancel

- While a batch is running the page polls its status every 2 seconds and shows sent / failed / skipped counts plus a per-buyer result list (sent, failed with reason, skipped, cancelled, uncertain).
- **取消发送** stops the batch: recipients not yet sent become `cancelled`. A finished batch cannot be cancelled.
- **最近批次** lists recent batches for the account; click one to review its message, filters, and per-buyer results.
- Typical use: notifying buyers of one item about an update (for example a new episode) — pick the item, preview the buyers, confirm.

## 5. Safety rules

- Sends reuse the existing chat send path (`chat.Service.SendText`); no new send mechanism was introduced.
- Sending stops immediately on a risk-verification response, on an uncertain send result (never retried), or on an offline/unavailable account. After 3 consecutive failures the batch stops early instead of hammering the platform.
- A batch is capped at **100 recipients** and a **2–30 second** delay between sends (default 5 seconds).
- The batch, its message, mode, filters, and every recipient’s status are persisted (`batch_messages`, `batch_message_recipients`, migration `00073_batch_messages`), so what was sent can always be reviewed afterwards. AI reply logic and all existing automation are untouched.

## 6. API

All routes are under `/api/v1` and require the account to belong to the current user.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/batch-messages/{cookie_id}/buyers` | Buyers available for manual selection |
| `POST` | `/api/v1/batch-messages/{cookie_id}/preview` | Resolve recipients without sending; returns the list, `total_count`, and `capped` |
| `POST` | `/api/v1/batch-messages/{cookie_id}` | Create a batch and start sending; returns the batch summary |
| `GET` | `/api/v1/batch-messages/{cookie_id}/{batch_id}` | Batch detail with per-recipient results |
| `GET` | `/api/v1/batch-messages/{cookie_id}` | Recent batches (`limit`, default 20, 1–100) |
| `POST` | `/api/v1/batch-messages/{cookie_id}/{batch_id}/cancel` | Cancel a running batch |

A batch ends as `completed`, `completed_with_failures`, `failed`, `cancelled`, or `interrupted` (the last one only when the service shuts down mid-send).
