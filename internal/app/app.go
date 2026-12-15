package app

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"hm-dianping/internal/config"
	"hm-dianping/internal/router"
	"hm-dianping/internal/service"
)

type App struct {
	Router         *gin.Engine
	db             *sql.DB
	rdb            *redis.Client
	writer         *kafka.Writer
	reader         *kafka.Reader
	cancelConsumer context.CancelFunc
}

// 组装整个应用 (创建并组装各个依赖 ,依赖注入)
func New(cfg *config.Config) (*App, error) {
	gin.SetMode(cfg.Server.Mode) //设置Gin运行模式:debug模式

	// === 1. GORM ===
	// MySQL 驱动初始化时查询服务器版本。
	// SELECT VERSION();
	gormDB, err := gorm.Open(mysql.Open(cfg.MySQL.DSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		return nil, err
	}
	db, err := gormDB.DB()
	if err != nil {
		return nil, err
	}
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetConnMaxLifetime(time.Hour)

	// === 2. Redis ===
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}

	// === 3. Kafka（可选） ===
	var writer *kafka.Writer
	var reader *kafka.Reader
	var cancelConsumer context.CancelFunc

	if cfg.Kafka.Enabled {
		writer = &kafka.Writer{
			Addr:     kafka.TCP(cfg.Kafka.Brokers...),
			Topic:    cfg.Kafka.Topic,
			Balancer: &kafka.Hash{}, //Hash 按 msg.Key 的内容挑分区，同一 userID 必落同一分区
		}
		reader = kafka.NewReader(kafka.ReaderConfig{
			Brokers: cfg.Kafka.Brokers,
			Topic:   cfg.Kafka.Topic,
			GroupID: cfg.Kafka.GroupID,
		})
	}

	// === 4. Service 层（独立构造，无 Container） ===
	userSvc := service.NewUserService(gormDB, rdb) //在服务层new
	shopSvc := service.NewShopService(gormDB, rdb)
	shopTypeSvc := service.NewShopTypeService(gormDB, rdb)
	followSvc := service.NewFollowService(gormDB, rdb, userSvc)
	blogSvc := service.NewBlogService(gormDB, rdb, userSvc)
	voucherSvc := service.NewVoucherService(gormDB, rdb)
	voucherOrderSvc := service.NewVoucherOrderService(gormDB, rdb, writer)
	uploadSvc := service.NewUploadService(cfg)

	// === 5. Kafka 消费者 ===
	if reader != nil {
		consumerCtx, cancel := context.WithCancel(context.Background())
		cancelConsumer = cancel
		voucherOrderSvc.StartConsumer(consumerCtx, reader)
	}

	// === 6. Router（直接传 Service，无 Handler Container） ===
	engine := router.New(cfg, rdb, userSvc, shopSvc, shopTypeSvc, blogSvc, followSvc, voucherSvc, voucherOrderSvc, uploadSvc)

	return &App{
		Router:         engine, //字段大写-对外可见
		db:             db,
		rdb:            rdb,
		writer:         writer,
		reader:         reader,
		cancelConsumer: cancelConsumer,
	}, nil
}

func (a *App) Close() {
	if a.cancelConsumer != nil {
		a.cancelConsumer()
	}
	if a.reader != nil {
		if err := a.reader.Close(); err != nil {
			log.Printf("close kafka reader: %v", err)
		}
	}
	if a.writer != nil {
		if err := a.writer.Close(); err != nil {
			log.Printf("close kafka writer: %v", err)
		}
	}
	if a.rdb != nil {
		if err := a.rdb.Close(); err != nil {
			log.Printf("close redis: %v", err)
		}
	}
	if a.db != nil {
		if err := a.db.Close(); err != nil {
			log.Printf("close db: %v", err)
		}
	}
}
