package db

import (
	"context"
	"database/sql"
	"errors"
)

// BatchMessages 持有账号级任务文档，版本更新保证跨进程最多领取一次。
type BatchMessages struct {
	// DB 是已有连接池；仓储不创建后台连接。
	DB *sql.DB
}

// Load 返回账号文档和版本；不存在表示首次创建。
func (s *BatchMessages) Load(ctx context.Context, account string) (string, int64, error) {
	// raw 和 version 分别保存 JSON 快照和 CAS 版本。
	var raw string
	// version 是单调递增版本，首次创建为一。
	var version int64
	// err 是数据库读取结果。
	err := s.DB.QueryRowContext(ctx, `SELECT document,revision FROM batch_messages WHERE account_id=?`, account).Scan(&raw, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return raw, version, err
}

// Save 原子比较版本；零版本用唯一主键抢占首次创建。
func (s *BatchMessages) Save(ctx context.Context, user int64, account string, version int64, raw string) (bool, error) {
	if version == 0 {
		// result 和 err 保存条件插入结果，账号被删除或归属改变时不创建。
		result, err := s.DB.ExecContext(ctx, `INSERT INTO batch_messages(account_id,user_id,revision,document) SELECT id,?,1,? FROM cookies WHERE id=? AND user_id=?`, user, raw, account, user)
		if err != nil {
			return false, err
		}
		// count 是实际插入的行数。
		count, err := result.RowsAffected()
		return count == 1, err
	}
	// result 和 err 保存带归属条件的原子版本更新结果。
	result, err := s.DB.ExecContext(ctx, `UPDATE batch_messages SET document=?,revision=revision+1 WHERE account_id=? AND revision=? AND user_id=? AND EXISTS(SELECT 1 FROM cookies WHERE id=? AND user_id=?)`, raw, account, version, user, account, user)
	if err != nil {
		return false, err
	}
	// count 为零表示版本或归属发生变化。
	count, err := result.RowsAffected()
	return count == 1, err
}

// Accounts 读取本地任务原操作者，发送前仍需重新核对归属。
func (s *BatchMessages) Accounts(ctx context.Context) (map[string]int64, error) {
	// rows 和 err 保存扫描结果，错误时本轮不发送。
	rows, err := s.DB.QueryContext(ctx, `SELECT account_id,user_id FROM batch_messages`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// result 仅包含非敏感账号标识与用户主键。
	result := map[string]int64{}
	for rows.Next() {
		// account 和 user 保存当前文档的账号和原操作者。
		var account string
		// user 是任务创建者的管理用户主键。
		var user int64
		if err = rows.Scan(&account, &user); err != nil {
			return nil, err
		}
		result[account] = user
	}
	return result, rows.Err()
}
