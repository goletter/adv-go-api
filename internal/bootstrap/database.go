package bootstrap

import (
	"adv/internal/config"
	"adv/internal/database"
	"adv/internal/global"
)

func (s *Services) setupDatabase(cfg config.MySQLConfig) error {
	db, closeDB, err := database.OpenMySQL(cfg)
	if err != nil {
		return err
	}
	global.DB = db
	s.onClose("关闭数据库异常", func() error {
		global.DB = nil
		return closeDB()
	})
	return nil
}
