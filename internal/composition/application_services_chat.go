package composition

import (
	"fmt"

	chatapp "xianyu-go/internal/application/chat"
)

// buildBuyerAISettings 构造买家级 AI 配置应用服务；失败时返回带业务上下文的组合错误。
func buildBuyerAISettings(dependencies Dependencies) (*chatapp.BuyerAISettingsService, error) {
	// service、serviceErr 是买家级 AI 配置应用服务及其构造错误。
	service, serviceErr := chatapp.NewBuyerAISettingsService(dependencies.ChatDependencies.NewBuyerAISettingsRepository())
	if serviceErr != nil {
		return nil, fmt.Errorf("构造买家 AI 配置服务失败: %w", serviceErr)
	}
	return service, nil
}
