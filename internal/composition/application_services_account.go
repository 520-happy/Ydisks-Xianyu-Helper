package composition

import (
	"fmt"

	accountapp "xianyu-go/internal/application/account"
)

// buildAccountSettingsServices 构造账号设置与账号摘要应用服务；失败时返回带业务上下文的组合错误。
func buildAccountSettingsServices(dependencies Dependencies) (*accountapp.SettingsService, *accountapp.SummaryService, error) {
	// settingsRuntime 将运行时启停绑定到协调器 Context，避免把请求 Context 错误当成账号实例生命周期。
	settingsRuntime := accountapp.SettingsRuntime(settingsRuntimeTransport{manager: dependencies.Manager, lifecycleContext: dependencies.LifecycleContext})
	// settings、settingsErr 保存账号设置应用服务及其装配错误。
	settings, settingsErr := accountapp.NewSettingsService(dependencies.AccountDependencies.NewAccountSettingsRepository(), settingsRuntime)
	if settingsErr != nil {
		return nil, nil, fmt.Errorf("构造账号设置服务失败: %w", settingsErr)
	}
	// summaryRepository 保存普通用户与管理员共用的摘要查询适配器。
	summaryRepository := dependencies.AccountDependencies.NewAccountSummaryRepository()
	// summaries、summariesErr 保存账号摘要应用服务及其装配错误。
	summaries, summariesErr := accountapp.NewSummaryService(summaryRepository, summaryRepository)
	if summariesErr != nil {
		return nil, nil, fmt.Errorf("构造账号摘要服务失败: %w", summariesErr)
	}
	return settings, summaries, nil
}
