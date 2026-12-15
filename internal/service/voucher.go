package service

import (
	"context"
	"strconv"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"hm-dianping/internal/constants"
	"hm-dianping/internal/model"
)

type VoucherService struct {
	db  *gorm.DB
	rdb *redis.Client
}

func NewVoucherService(db *gorm.DB, rdb *redis.Client) *VoucherService {
	return &VoucherService{db: db, rdb: rdb}
}

// QueryOfShop 查询商铺所有的券
func (s *VoucherService) QueryOfShop(ctx context.Context, shopID uint64) ([]model.Voucher, error) {
	var vouchers []model.Voucher
	// 查询商铺已上架的券，普通券没有匹配的秒杀记录时仍保留。
	// SELECT v.*, sv.stock, sv.begin_time, sv.end_time
	// FROM tb_voucher AS v LEFT JOIN tb_seckill_voucher AS sv ON v.id = sv.voucher_id
	// WHERE v.shop_id = ? AND v.status = 1;
	err := s.db.WithContext(ctx).Table("tb_voucher AS v").
		Select("v.*, sv.stock, sv.begin_time, sv.end_time").
		Joins("LEFT JOIN tb_seckill_voucher AS sv ON v.id = sv.voucher_id").
		Where("v.shop_id = ? AND v.status = 1", shopID).
		Scan(&vouchers).Error //这条查询的每一块都是手写的,没有绑定model,所以用Scan写进model而不是Find
	return vouchers, err
}

// Add 添加普通券
func (s *VoucherService) Add(ctx context.Context, voucher *model.Voucher) error {
	// BEGIN; GORM 默认开启写事务。
	// 写入普通券。若指定非零主键，列和值末尾追加 id 和对应占位符。
	// INSERT INTO tb_voucher
	//   (shop_id, title, sub_title, rules, pay_value, actual_value, type, status, create_time, update_time)
	// VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	// COMMIT; 写入成功时提交。
	// ROLLBACK; 写入失败时回滚。
	return s.db.WithContext(ctx).Create(voucher).Error
}

// AddSeckill 添加秒杀券
func (s *VoucherService) AddSeckill(ctx context.Context, voucher *model.Voucher) error {
	// BEGIN; 开启事务。
	// COMMIT; 回调返回 nil 时提交。
	// ROLLBACK; 回调返回错误时回滚。
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 写入券的基本信息。若指定非零主键，列和值末尾追加 id 和对应占位符。
		// INSERT INTO tb_voucher
		//   (shop_id, title, sub_title, rules, pay_value, actual_value, type, status, create_time, update_time)
		// VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
		if err := tx.Create(voucher).Error; err != nil {
			return err
		}
		stock := 0
		if voucher.Stock != nil {
			stock = *voucher.Stock
		}
		seckill := model.SeckillVoucher{VoucherID: voucher.ID, Stock: stock}
		if voucher.BeginTime != nil {
			seckill.BeginTime = *voucher.BeginTime
		}
		if voucher.EndTime != nil {
			seckill.EndTime = *voucher.EndTime
		}
		// 写入秒杀库存和有效期。起止时间各自为零值时，省略对应列和值，使用数据库默认值。
		// INSERT INTO tb_seckill_voucher (stock, create_time, update_time, begin_time, end_time, voucher_id)
		// VALUES (?, ?, ?, ?, ?, ?);
		if err := tx.Create(&seckill).Error; err != nil {
			return err
		}
		return s.rdb.Set(ctx, constants.SeckillStock+strconv.FormatUint(voucher.ID, 10), stock, 0).Err() //ttl=0->永久(当下架时才删key)
	})
}
