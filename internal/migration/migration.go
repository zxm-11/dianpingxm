package migration

import (
	"errors"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func Up(sourceURL, databaseURL string) error {
	// 初始化默认版本表。未指定库名时先执行 SELECT DATABASE();
	// SELECT GET_LOCK(?, 10);
	// SHOW TABLES LIKE 'schema_migrations';
	// 仅在表不存在时创建。
	// CREATE TABLE schema_migrations (version BIGINT NOT NULL PRIMARY KEY, dirty BOOLEAN NOT NULL);
	// SELECT RELEASE_LOCK(?);
	m, err := migrate.New(sourceURL, databaseURL)
	if err != nil {
		return err
	}
	defer m.Close()

	// 按版本升序执行待应用的 *.up.sql，脚本内容见 migrations 目录。
	// SELECT GET_LOCK(?, 10);
	// SELECT version, dirty FROM schema_migrations LIMIT 1;
	// 每个脚本执行前后分别记录 dirty = true 和 false，版本记录各用一个独立事务。
	// SET TRANSACTION ISOLATION LEVEL SERIALIZABLE;
	// BEGIN;
	// DELETE FROM schema_migrations LIMIT 1;
	// INSERT INTO schema_migrations (version, dirty) VALUES (?, ?);
	// COMMIT; 版本写入成功时提交。
	// ROLLBACK; 版本写入失败时回滚。
	// SELECT RELEASE_LOCK(?);
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

func Down(sourceURL, databaseURL string, steps int) error {
	// 初始化默认版本表。未指定库名时先执行 SELECT DATABASE();
	// SELECT GET_LOCK(?, 10);
	// SHOW TABLES LIKE 'schema_migrations';
	// 仅在表不存在时创建。
	// CREATE TABLE schema_migrations (version BIGINT NOT NULL PRIMARY KEY, dirty BOOLEAN NOT NULL);
	// SELECT RELEASE_LOCK(?);
	m, err := migrate.New(sourceURL, databaseURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if steps <= 0 {
		steps = 1
	}
	// 按版本降序执行指定步数的 *.down.sql，脚本内容见 migrations 目录。
	// 回退到无版本且 dirty = false 时只删除版本记录，跳过 INSERT。
	// SELECT GET_LOCK(?, 10);
	// SELECT version, dirty FROM schema_migrations LIMIT 1;
	// 每个脚本执行前后分别记录 dirty = true 和 false，版本记录各用一个独立事务。
	// SET TRANSACTION ISOLATION LEVEL SERIALIZABLE;
	// BEGIN;
	// DELETE FROM schema_migrations LIMIT 1;
	// INSERT INTO schema_migrations (version, dirty) VALUES (?, ?);
	// COMMIT; 版本写入成功时提交。
	// ROLLBACK; 版本写入失败时回滚。
	// SELECT RELEASE_LOCK(?);
	return m.Steps(-steps)
}
