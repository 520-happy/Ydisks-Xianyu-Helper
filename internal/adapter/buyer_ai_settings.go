package adapter

import (
	"context"
	"errors"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// BuyerAISettingsRepository 将买家级 AI 配置应用端口适配到数据库仓储。
type BuyerAISettingsRepository struct {
	// store 提供非敏感归属查询和买家 AI 配置持久化能力。
	store *db.Store
}

// NewBuyerAISettingsRepository 从聊天专用依赖创建配置适配器，避免组合层接触通用 Store。
func NewBuyerAISettingsRepository(dependencies *ChatDependencies) *BuyerAISettingsRepository {
	if dependencies == nil {
		return &BuyerAISettingsRepository{}
	}
	return &BuyerAISettingsRepository{store: dependencies.store}
}

// AccountOwned 判断账号是否属于指定用户，查询过程不读取或解密 Cookie。
func (repository *BuyerAISettingsRepository) AccountOwned(ctx context.Context, userID int64, cookieID string) (bool, error) {
	if repository == nil || repository.store == nil || repository.store.Cookies == nil {
		return false, errors.New("买家 AI 配置账号仓储未初始化")
	}
	return repository.store.Cookies.ExistsOwned(ctx, userID, cookieID)
}

// BuyerExists 判断账号下指定买家是否至少存在一条可见会话。
func (repository *BuyerAISettingsRepository) BuyerExists(ctx context.Context, cookieID, buyerID string) (bool, error) {
	if repository == nil || repository.store == nil || repository.store.BuyerAISettings == nil {
		return false, errors.New("买家 AI 配置存储未初始化")
	}
	return repository.store.BuyerAISettings.BuyerExists(ctx, cookieID, buyerID)
}

// List 读取买家列表及其 AI 配置并转换为应用模型。
func (repository *BuyerAISettingsRepository) List(ctx context.Context, cookieID string) ([]chatapp.BuyerAISettings, error) {
	if repository == nil || repository.store == nil || repository.store.BuyerAISettings == nil {
		return nil, errors.New("买家 AI 配置存储未初始化")
	}
	// rows 和 readErr 保存数据库买家列表及读取错误。
	rows, readErr := repository.store.BuyerAISettings.List(ctx, cookieID)
	if readErr != nil {
		return nil, readErr
	}
	// result 保存转换后的应用模型列表。
	result := make([]chatapp.BuyerAISettings, 0, len(rows))
	// row 是当前待转换的数据库买家配置行。
	for _, row := range rows {
		result = append(result, chatapp.BuyerAISettings{
			CookieID: row.CookieID, BuyerID: row.BuyerID, BuyerName: row.BuyerName,
			BuyerAvatar: row.BuyerAvatar, LastMessageAt: row.LastMessageAt, Override: row.Override,
		})
	}
	return result, nil
}

// Get 读取买家级 AI 配置并转换为应用模型。
func (repository *BuyerAISettingsRepository) Get(ctx context.Context, cookieID, buyerID string) (chatapp.BuyerAISettings, error) {
	if repository == nil || repository.store == nil || repository.store.BuyerAISettings == nil {
		return chatapp.BuyerAISettings{}, errors.New("买家 AI 配置存储未初始化")
	}
	// row 和 readErr 保存数据库配置行及读取错误。
	row, readErr := repository.store.BuyerAISettings.Get(ctx, cookieID, buyerID)
	if readErr != nil {
		return chatapp.BuyerAISettings{}, readErr
	}
	return chatapp.BuyerAISettings{CookieID: row.CookieID, BuyerID: row.BuyerID, Override: row.Override}, nil
}

// Upsert 将应用配置转换为数据库行并持久化。
func (repository *BuyerAISettingsRepository) Upsert(ctx context.Context, settings chatapp.BuyerAISettings) error {
	if repository == nil || repository.store == nil || repository.store.BuyerAISettings == nil {
		return errors.New("买家 AI 配置存储未初始化")
	}
	return repository.store.BuyerAISettings.Upsert(ctx, db.BuyerAISettingsRow{
		CookieID: settings.CookieID,
		BuyerID:  settings.BuyerID,
		Override: settings.Override,
	})
}

// Delete 删除买家独立配置并恢复默认继承语义。
func (repository *BuyerAISettingsRepository) Delete(ctx context.Context, cookieID, buyerID string) error {
	if repository == nil || repository.store == nil || repository.store.BuyerAISettings == nil {
		return errors.New("买家 AI 配置存储未初始化")
	}
	return repository.store.BuyerAISettings.Delete(ctx, cookieID, buyerID)
}

var _ chatapp.BuyerAISettingsRepository = (*BuyerAISettingsRepository)(nil)
