package chat

import (
	"context"
	"errors"
	"testing"
)

// buyerAISettingsRepositoryFake 是买家级 AI 应用服务测试使用的仓储替身。
type buyerAISettingsRepositoryFake struct {
	// owned 是预设的账号归属结果。
	owned bool
	// exists 是预设的买家存在性结果。
	exists bool
	// list 是预设的买家列表。
	list []BuyerAISettings
	// settings 是预设的单个买家配置。
	settings BuyerAISettings
	// saved 是最后一次保存的买家配置。
	saved BuyerAISettings
	// deleted 记录默认配置删除动作是否发生。
	deleted bool
	// err 是预设的基础设施错误。
	err error
}

// AccountOwned 返回预设账号归属结果。
func (repository *buyerAISettingsRepositoryFake) AccountOwned(context.Context, int64, string) (bool, error) {
	return repository.owned, repository.err
}

// BuyerExists 返回预设买家存在性结果。
func (repository *buyerAISettingsRepositoryFake) BuyerExists(context.Context, string, string) (bool, error) {
	return repository.exists, repository.err
}

// List 返回预设买家列表。
func (repository *buyerAISettingsRepositoryFake) List(context.Context, string) ([]BuyerAISettings, error) {
	return repository.list, repository.err
}

// Get 返回预设买家配置。
func (repository *buyerAISettingsRepositoryFake) Get(context.Context, string, string) (BuyerAISettings, error) {
	return repository.settings, repository.err
}

// Upsert 记录最后一次保存配置。
func (repository *buyerAISettingsRepositoryFake) Upsert(_ context.Context, settings BuyerAISettings) error {
	repository.saved = settings
	return repository.err
}

// Delete 记录默认配置删除动作。
func (repository *buyerAISettingsRepositoryFake) Delete(context.Context, string, string) error {
	repository.deleted = true
	return repository.err
}

// TestBuyerAISettingsServiceValidation 验证归属、买家存在性、三态和列表读取边界。
func TestBuyerAISettingsServiceValidation(t *testing.T) {
	// repository 和 service 是默认允许访问的应用服务测试依赖。
	repository := &buyerAISettingsRepositoryFake{owned: true, exists: true, settings: BuyerAISettings{CookieID: "account", BuyerID: "buyer", Override: BuyerAIOverrideInherit}}
	// service 和 serviceErr 是待测应用服务及其构造错误。
	service, serviceErr := NewBuyerAISettingsService(repository)
	if serviceErr != nil {
		t.Fatal(serviceErr)
	}
	if // saveErr 是规范化保存配置时的错误。
	saveErr := service.Save(context.Background(), 1, BuyerAISettings{CookieID: " account ", BuyerID: " buyer ", Override: BuyerAIOverrideEnabled}); saveErr != nil {
		t.Fatal(saveErr)
	}
	if repository.saved.CookieID != "account" || repository.saved.BuyerID != "buyer" || repository.saved.Override != BuyerAIOverrideEnabled {
		t.Fatalf("规范化保存异常: %+v", repository.saved)
	}
	if // resetErr 是默认配置重置操作的错误。
	resetErr := service.Save(context.Background(), 1, BuyerAISettings{CookieID: "account", BuyerID: "buyer", Override: BuyerAIOverrideInherit}); resetErr != nil || !repository.deleted {
		t.Fatalf("默认配置重置异常: deleted=%v err=%v", repository.deleted, resetErr)
	}
	if // invalidErr 是非法覆盖值保存错误。
	invalidErr := service.Save(context.Background(), 1, BuyerAISettings{CookieID: "account", BuyerID: "buyer", Override: "invalid"}); !errors.Is(invalidErr, ErrBuyerAISettingsInvalidOverride) {
		t.Fatalf("非法覆盖值错误异常: %v", invalidErr)
	}
	repository.owned = false
	if // forbiddenErr 是跨用户读取配置错误。
	_, forbiddenErr := service.Get(context.Background(), 1, "account", "buyer"); !errors.Is(forbiddenErr, ErrBuyerAISettingsForbidden) {
		t.Fatalf("跨用户访问错误异常: %v", forbiddenErr)
	}
	repository.owned, repository.exists = true, false
	if // notFoundErr 是不存在买家的读取错误。
	_, notFoundErr := service.Get(context.Background(), 1, "account", "buyer-ghost"); !errors.Is(notFoundErr, ErrBuyerAISettingsBuyerNotFound) {
		t.Fatalf("不存在买家错误异常: %v", notFoundErr)
	}
	if // emptyErr 是空买家标识的读取错误。
	_, emptyErr := service.Get(context.Background(), 1, "account", "  "); !errors.Is(emptyErr, ErrBuyerAISettingsBuyerNotFound) {
		t.Fatalf("空买家标识错误异常: %v", emptyErr)
	}
	repository.exists = true
	repository.list = []BuyerAISettings{{CookieID: "account", BuyerID: "buyer", Override: BuyerAIOverrideDisabled}}
	// listed、listErr 是授权后读取的买家列表及其错误。
	listed, listErr := service.List(context.Background(), 1, " account ")
	if listErr != nil || len(listed) != 1 || listed[0].BuyerID != "buyer" {
		t.Fatalf("买家列表读取异常: listed=%+v err=%v", listed, listErr)
	}
	if // listForbiddenErr 是跨用户读取列表错误。
	_, listForbiddenErr := service.List(context.Background(), 0, "account"); !errors.Is(listForbiddenErr, ErrBuyerAISettingsForbidden) {
		t.Fatalf("跨用户列表错误异常: %v", listForbiddenErr)
	}
}

// TestBuyerAISettingsServiceRequiresRepository 验证缺少仓储端口时构造服务直接失败。
func TestBuyerAISettingsServiceRequiresRepository(t *testing.T) {
	// err 保存缺少仓储端口时构造服务返回的错误，随后断言它是否符合该场景的预期。
	if _, err := NewBuyerAISettingsService(nil); err == nil {
		t.Fatal("缺少仓储端口时构造服务必须返回错误")
	}
}
