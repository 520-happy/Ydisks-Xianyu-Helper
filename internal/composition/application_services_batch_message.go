package composition

import (
	"fmt"

	chatapp "xianyu-go/internal/application/chat"
)

// attachBatchMessage 在 Services 字面量构造完成后挂载批量消息服务；发送复用同一聊天服务实例。
func attachBatchMessage(services *Services, dependencies Dependencies) error {
	// service、serviceErr 是批量消息应用服务及其构造错误。
	service, serviceErr := buildBatchMessage(dependencies, services.chat)
	if serviceErr != nil {
		return serviceErr
	}
	services.batchMessage = service
	return nil
}

// buildBatchMessage 构造批量消息应用服务；失败时返回带业务上下文的组合错误。
// 发送端口复用已构造的聊天应用服务（同一 Service 实例），避免重复构造发送器。
func buildBatchMessage(dependencies Dependencies, sender chatapp.BatchMessageSender) (*chatapp.BatchMessageService, error) {
	// service、serviceErr 是批量消息应用服务及其构造错误。
	service, serviceErr := chatapp.NewBatchMessageService(
		dependencies.ChatDependencies.NewBatchMessageRepository(), sender, dependencies.LifecycleContext())
	if serviceErr != nil {
		return nil, fmt.Errorf("构造批量消息服务失败: %w", serviceErr)
	}
	return service, nil
}
