package chat

import (
	"context"
	"errors"
	"strings"
)

const (
	// BuyerAIOverrideInherit 表示买家沿用商品级与账号级 AI 启停状态。
	BuyerAIOverrideInherit = "inherit"
	// BuyerAIOverrideEnabled 表示买家强制启用 AI 回复。
	BuyerAIOverrideEnabled = "enabled"
	// BuyerAIOverrideDisabled 表示买家强制停用 AI 回复。
	BuyerAIOverrideDisabled = "disabled"
)

var (
	// ErrBuyerAISettingsForbidden 表示当前用户无权访问指定账号。
	ErrBuyerAISettingsForbidden = errors.New("无权限操作该账号")
	// ErrBuyerAISettingsBuyerNotFound 表示账号下不存在该买家的可见会话。
	ErrBuyerAISettingsBuyerNotFound = errors.New("买家不存在")
	// ErrBuyerAISettingsInvalidOverride 表示覆盖值不属于三态契约。
	ErrBuyerAISettingsInvalidOverride = errors.New("买家 AI 覆盖值无效")
)

// BuyerAISettings 是应用层使用的买家级 AI 配置模型。
type BuyerAISettings struct {
	// CookieID 是买家所属账号标识。
	CookieID string
	// BuyerID 是账号范围内的买家平台标识。
	BuyerID string
	// BuyerName 是买家最近一次会话里的展示昵称，列表接口填充。
	BuyerName string
	// BuyerAvatar 是买家最近一次会话里的头像地址，列表接口填充。
	BuyerAvatar string
	// LastMessageAt 是买家最近一次会话的最后消息毫秒时间戳，列表接口填充。
	LastMessageAt int64
	// Override 是 inherit、enabled 或 disabled 三态覆盖值。
	Override string
}

// BuyerAISettingsRepository 定义买家级 AI 配置用例所需的最小归属与持久化能力。
type BuyerAISettingsRepository interface {
	// AccountOwned 判断账号是否属于指定用户，不读取账号凭证。
	AccountOwned(context.Context, int64, string) (bool, error)
	// BuyerExists 判断账号下指定买家是否至少存在一条可见会话。
	BuyerExists(context.Context, string, string) (bool, error)
	// List 按最近消息倒序列出账号下全部可见会话的买家及其 AI 覆盖值。
	List(context.Context, string) ([]BuyerAISettings, error)
	// Get 读取独立配置；无记录时返回默认继承配置。
	Get(context.Context, string, string) (BuyerAISettings, error)
	// Upsert 创建或更新独立配置。
	Upsert(context.Context, BuyerAISettings) error
	// Delete 删除独立配置并恢复继承语义。
	Delete(context.Context, string, string) error
}

// BuyerAISettingsService 编排买家级 AI 配置的授权、校验和持久化。
type BuyerAISettingsService struct {
	// repository 保存买家归属和 AI 配置持久化端口。
	repository BuyerAISettingsRepository
}

// NewBuyerAISettingsService 创建买家级 AI 配置服务并校验必需端口。
func NewBuyerAISettingsService(repository BuyerAISettingsRepository) (*BuyerAISettingsService, error) {
	if repository == nil {
		return nil, errors.New("买家 AI 配置仓储端口不能为空")
	}
	return &BuyerAISettingsService{repository: repository}, nil
}

// List 校验 userID 对 cookieID 的访问权后返回买家列表及其 AI 覆盖值。
func (service *BuyerAISettingsService) List(ctx context.Context, userID int64, cookieID string) ([]BuyerAISettings, error) {
	// normalizedCookieID 是去除边界空白后的稳定业务标识。
	normalizedCookieID := strings.TrimSpace(cookieID)
	if service == nil || service.repository == nil {
		return nil, errors.New("买家 AI 配置服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return nil, ErrBuyerAISettingsForbidden
	}
	// accountOwned 和 accountErr 保存不读取凭证的账号归属检查结果。
	accountOwned, accountErr := service.repository.AccountOwned(ctx, userID, normalizedCookieID)
	if accountErr != nil {
		return nil, accountErr
	}
	if !accountOwned {
		return nil, ErrBuyerAISettingsForbidden
	}
	return service.repository.List(ctx, normalizedCookieID)
}

// Get 校验 userID 对 cookieID 和 buyerID 的访问权后返回买家级 AI 配置。
func (service *BuyerAISettingsService) Get(ctx context.Context, userID int64, cookieID, buyerID string) (BuyerAISettings, error) {
	// normalizedCookieID 和 normalizedBuyerID 是去除边界空白后的稳定业务标识。
	normalizedCookieID, normalizedBuyerID := strings.TrimSpace(cookieID), strings.TrimSpace(buyerID)
	if service == nil || service.repository == nil {
		return BuyerAISettings{}, errors.New("买家 AI 配置服务未初始化")
	}
	if userID <= 0 || normalizedCookieID == "" {
		return BuyerAISettings{}, ErrBuyerAISettingsForbidden
	}
	if normalizedBuyerID == "" {
		return BuyerAISettings{}, ErrBuyerAISettingsBuyerNotFound
	}
	// accessErr 保存账号和买家归属校验结果。
	if accessErr := service.authorize(ctx, userID, normalizedCookieID, normalizedBuyerID); accessErr != nil {
		return BuyerAISettings{}, accessErr
	}
	return service.repository.Get(ctx, normalizedCookieID, normalizedBuyerID)
}

// Save 校验授权和输入后保存配置；inherit 时删除独立记录。
func (service *BuyerAISettingsService) Save(ctx context.Context, userID int64, settings BuyerAISettings) error {
	if service == nil || service.repository == nil {
		return errors.New("买家 AI 配置服务未初始化")
	}
	// normalized 保存规范化业务标识后的配置。
	normalized := settings
	normalized.CookieID = strings.TrimSpace(settings.CookieID)
	normalized.BuyerID = strings.TrimSpace(settings.BuyerID)
	normalized.Override = strings.TrimSpace(settings.Override)
	if userID <= 0 || normalized.CookieID == "" {
		return ErrBuyerAISettingsForbidden
	}
	if normalized.BuyerID == "" {
		return ErrBuyerAISettingsBuyerNotFound
	}
	if !validBuyerAISettingsOverride(normalized.Override) {
		return ErrBuyerAISettingsInvalidOverride
	}
	// accessErr 保存账号和买家归属校验结果。
	if accessErr := service.authorize(ctx, userID, normalized.CookieID, normalized.BuyerID); accessErr != nil {
		return accessErr
	}
	if normalized.Override == BuyerAIOverrideInherit {
		return service.repository.Delete(ctx, normalized.CookieID, normalized.BuyerID)
	}
	return service.repository.Upsert(ctx, normalized)
}

// authorize 依次校验账号归属和当前买家存在性，基础设施错误保持原样返回。
func (service *BuyerAISettingsService) authorize(ctx context.Context, userID int64, cookieID, buyerID string) error {
	// accountOwned 和 accountErr 保存不读取凭证的账号归属检查结果。
	accountOwned, accountErr := service.repository.AccountOwned(ctx, userID, cookieID)
	if accountErr != nil {
		return accountErr
	}
	if !accountOwned {
		return ErrBuyerAISettingsForbidden
	}
	// buyerExists 和 buyerErr 保存当前买家存在性检查结果。
	buyerExists, buyerErr := service.repository.BuyerExists(ctx, cookieID, buyerID)
	if buyerErr != nil {
		return buyerErr
	}
	if !buyerExists {
		return ErrBuyerAISettingsBuyerNotFound
	}
	return nil
}

// validBuyerAISettingsOverride 判断覆盖值是否属于应用契约允许的三态集合。
func validBuyerAISettingsOverride(override string) bool {
	return override == BuyerAIOverrideInherit || override == BuyerAIOverrideEnabled || override == BuyerAIOverrideDisabled
}
