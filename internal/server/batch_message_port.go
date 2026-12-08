package server

import (
	"context"
	chatapp "xianyu-go/internal/application/chat"
)

// BatchMessagesPort 是通知面板所需的授权和任务控制能力。
type BatchMessagesPort interface {
	// Get 读取账号任务历史。
	Get(context.Context, int64, string) (chatapp.BatchState, error)
	// Preview 保存筛选后的冻结草稿，不发送消息。
	Preview(context.Context, int64, string, chatapp.BatchFilter) (chatapp.BatchState, error)
	// Control 显式确认、暂停、继续或取消指定任务。
	Control(context.Context, int64, string, string, string) (chatapp.BatchState, error)
}

// applicationServiceSet 返回构造期注入的不可变 Port 快照；零值 Server 不会隐式装配业务服务。
func (server *Server) applicationServiceSet() *ApplicationPorts {
	if server == nil || server.applications == nil {
		return emptyApplicationPorts
	}
	return server.applications
}
