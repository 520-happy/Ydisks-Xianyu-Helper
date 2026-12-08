package db

import (
	"context"
	"testing"
)

// TestBatchMessageCAS 验证真实 SQLite 的版本冲突、归属撤销和持久化读取。
func TestBatchMessageCAS(t *testing.T) {
	// store 和 cleanup 是独立迁移后的 SQLite 数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 用于本地数据库测试，不涉及平台。
	ctx := context.Background()
	// user 和 err 保存测试用户创建结果。
	_, err := store.Users.Create(ctx, "batch-test", "batch@example.com", "password")
	if err != nil {
		t.Fatal(err)
	}
	// owner 是新建用户的非敏感主键查询结果。
	owner, err := store.Users.GetByUsername(ctx, "batch-test")
	if err != nil {
		t.Fatal(err)
	}
	// user 是任务持久化所需的管理用户主键。
	user := owner.ID
	if err = store.Cookies.Save(ctx, "batch-account", "unb=fabricated", user); err != nil {
		t.Fatal(err)
	}
	// repo 是真实任务文档仓储。
	repo := &BatchMessages{DB: store.DB}
	// raw、v 和 e 验证文档内容和 CAS 版本在读取后保持一致。
	if raw, v, e := repo.Load(ctx, "batch-account"); e != nil || raw != "" || v != 0 {
		t.Fatal("缺失文档语义错误")
	}
	// ok 和 e 验证唯一主键保护的首次持久化结果。
	if ok, e := repo.Save(ctx, user, "batch-account", 0, `{"tasks":[]}`); e != nil || !ok {
		t.Fatal("首次持久化失败", e)
	}
	// ok 和 e 验证正确版本可以原子提交任务更新。
	if ok, e := repo.Save(ctx, user, "batch-account", 1, `{"tasks":[1]}`); e != nil || !ok {
		t.Fatal("版本更新失败", e)
	}
	// ok 和 e 验证过期版本无法覆盖新任务。
	if ok, e := repo.Save(ctx, user, "batch-account", 1, `bad`); e != nil || ok {
		t.Fatal("旧版本覆盖了新文档")
	}
	// ok 和 e 验证另一用户无法利用已知版本覆盖任务。
	if ok, e := repo.Save(ctx, user+1, "batch-account", 2, `bad`); e != nil || ok {
		t.Fatal("越权覆盖了文档")
	}
	// raw、v 和 e 验证文档内容和 CAS 版本在读取后保持一致。
	if raw, v, e := repo.Load(ctx, "batch-account"); e != nil || raw != `{"tasks":[1]}` || v != 2 {
		t.Fatal("持久化快照错误")
	}
	// accounts 和 e 验证扫描恢复原操作者而非当前请求用户。
	if accounts, e := repo.Accounts(ctx); e != nil || accounts["batch-account"] != user {
		t.Fatal("任务账号扫描失败")
	}
}
