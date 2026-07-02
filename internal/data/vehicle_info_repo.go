package data

import (
	"context"
	"fmt"

	"github.com/go-kratos/kratos/v2/log"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"fdi_vehicle_info_etl/internal/biz"
	"fdi_vehicle_info_etl/internal/data/orm"
)

var _ biz.VehicleInfoRepo = (*vehicleInfoRepo)(nil)

type vehicleInfoRepo struct {
	data *Data
}

func NewVehicleInfoRepo(data *Data) biz.VehicleInfoRepo {
	return &vehicleInfoRepo{data: data}
}

// upsertColumns 定义 ON DUPLICATE KEY UPDATE 时需要更新的字段，不包含 create_time
var upsertColumns = []string{
	"project", "sw_version", "car_type", "sub_car_type",
	"body_params", "camera_params", "imu_params", "lidar_params",
	"np_shadow_switch", "source_tar", "update_time",
}

// upsertConflict 返回以 anonymous_id 为冲突键、只更新业务字段的 OnConflict clause
func upsertConflict() clause.OnConflict {
	return clause.OnConflict{
		Columns:   []clause.Column{{Name: "anonymous_id"}},
		DoUpdates: clause.AssignmentColumns(upsertColumns),
	}
}

// Upsert 写入单条车辆信息，MySQL ON DUPLICATE KEY UPDATE 实现 upsert。
func (r *vehicleInfoRepo) Upsert(ctx context.Context, info *biz.VehicleInfo) error {
	do := toORM(info)
	if err := r.data.mysqlDB.WithContext(ctx).
		Clauses(upsertConflict()).
		Create(&do).Error; err != nil {
		return fmt.Errorf("upsert vehicle info failed, anonymous_id=%s: %w", info.AnonymousID, err)
	}
	return nil
}

// BatchUpsert 批量写入车辆信息，MySQL ON DUPLICATE KEY UPDATE 实现批量 upsert。
func (r *vehicleInfoRepo) BatchUpsert(ctx context.Context, infos []*biz.VehicleInfo) error {
	if len(infos) == 0 {
		return nil
	}
	dos := make([]orm.VehicleInfo, len(infos))
	for i, info := range infos {
		dos[i] = toORM(info)
	}
	if err := r.data.mysqlDB.WithContext(ctx).
		// 每20条insert，跳过事务，降低锁粒度
		Session(&gorm.Session{SkipDefaultTransaction: true}).
		Clauses(upsertConflict()).
		CreateInBatches(dos, 20).Error; err != nil {
		return fmt.Errorf("batch upsert vehicle info failed: %w", err)
	}
	log.Infof("batch upsert: inserted %d records", len(infos))
	return nil
}

// GetByAnonymousID 通过 anonymous_id 从 MySQL 查询单条车辆信息
func (r *vehicleInfoRepo) GetByAnonymousID(ctx context.Context, anonymousID string) (*biz.VehicleInfo, error) {
	var do orm.VehicleInfo
	if err := r.data.mysqlDB.WithContext(ctx).
		Where("anonymous_id = ?", anonymousID).
		First(&do).Error; err != nil {
		return nil, fmt.Errorf("get vehicle info failed, anonymous_id=%s: %w", anonymousID, err)
	}
	return toBizVehicleInfo(&do), nil
}

const listColumns = "anonymous_id, project, sw_version, car_type, sub_car_type, np_shadow_switch, create_time, update_time"

var allowedPropertyColumns = map[string]bool{
	"anonymous_id": true,
	"project":      true,
	"sw_version":   true,
	"car_type":     true,
	"sub_car_type": true,
}

func (r *vehicleInfoRepo) buildListDB(ctx context.Context, query *biz.VehicleInfoQuery) *gorm.DB {
	db := r.data.mysqlDB.WithContext(ctx).Model(&orm.VehicleInfo{})
	if query.AnonymousID != "" {
		db = db.Where("anonymous_id = ?", query.AnonymousID)
	}
	if query.Project != "" {
		db = db.Where("project = ?", query.Project)
	}
	if query.SwVersion != "" {
		db = db.Where("sw_version = ?", query.SwVersion)
	}
	if query.CarType != "" {
		db = db.Where("car_type = ?", query.CarType)
	}
	if query.SubCarType != "" {
		db = db.Where("sub_car_type = ?", query.SubCarType)
	}
	if query.NpShadowSwitch != -1 {
		db = db.Where("np_shadow_switch = ?", query.NpShadowSwitch)
	}
	if !query.StartTime.IsZero() {
		db = db.Where("create_time >= ?", query.StartTime)
	}
	if !query.EndTime.IsZero() {
		db = db.Where("create_time <= ?", query.EndTime)
	}
	return db
}

// ListAllByFilter 游标分批查询，用于按筛选条件全量导出
func (r *vehicleInfoRepo) ListAllByFilter(ctx context.Context, query *biz.VehicleInfoQuery, lastID string, batchSize int) ([]*biz.VehicleInfo, error) {
	var dos []orm.VehicleInfo
	if err := r.buildListDB(ctx, query).
		Select(listColumns).
		Where("anonymous_id > ?", lastID).
		Order("anonymous_id ASC").
		Limit(batchSize).
		Find(&dos).Error; err != nil {
		return nil, fmt.Errorf("list all by filter failed: %w", err)
	}
	infos := make([]*biz.VehicleInfo, len(dos))
	for i := range dos {
		infos[i] = toBizVehicleInfo(&dos[i])
	}
	return infos, nil
}

// List 分页查询车辆信息列表
func (r *vehicleInfoRepo) List(ctx context.Context, query *biz.VehicleInfoQuery) ([]*biz.VehicleInfo, int64, error) {
	var total int64
	if err := r.buildListDB(ctx, query).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count vehicle info failed: %w", err)
	}

	// 分页查询，只 SELECT 非大文本列
	offset := (query.PageIndex - 1) * query.PageSize
	var dos []orm.VehicleInfo
	if err := r.buildListDB(ctx, query).
		Select(listColumns).
		Order("create_time DESC").
		Offset(offset).
		Limit(query.PageSize).
		Find(&dos).Error; err != nil {
		return nil, 0, fmt.Errorf("list vehicle info failed: %w", err)
	}

	infos := make([]*biz.VehicleInfo, len(dos))
	for i := range dos {
		infos[i] = toBizVehicleInfo(&dos[i])
	}
	return infos, total, nil
}

// PropertyValueList 查询指定字段的去重值列表，用于前端下拉提示
func (r *vehicleInfoRepo) PropertyValueList(ctx context.Context, column, prefix string) ([]string, error) {
	if !allowedPropertyColumns[column] {
		return nil, fmt.Errorf("unsupported property_code: %s", column)
	}
	var values []string
	if err := r.data.mysqlDB.WithContext(ctx).
		Model(&orm.VehicleInfo{}).
		Distinct(column).
		Where(column+" != '' AND "+column+" LIKE ?", prefix+"%").
		Order(column).
		Limit(100).
		Pluck(column, &values).Error; err != nil {
		return nil, fmt.Errorf("query property value list failed: %w", err)
	}
	return values, nil
}

// toBizVehicleInfo 将 ORM 模型转换为领域模型
func toBizVehicleInfo(do *orm.VehicleInfo) *biz.VehicleInfo {
	return &biz.VehicleInfo{
		AnonymousID:    do.AnonymousID,
		Project:        do.Project,
		SwVersion:      do.SwVersion,
		CarType:        do.CarType,
		SubCarType:     do.SubCarType,
		BodyParams:     do.BodyParams,
		CameraParams:   do.CameraParams,
		ImuParams:      do.ImuParams,
		LidarParams:    do.LidarParams,
		NpShadowSwitch: do.NpShadowSwitch,
		SourceTar:      do.SourceTar,
		CreateTime:     do.CreateTime,
		UpdateTime:     do.UpdateTime,
	}
}

// toORM 将领域模型转换为 ORM 模型
func toORM(info *biz.VehicleInfo) orm.VehicleInfo {
	return orm.VehicleInfo{
		AnonymousID:    info.AnonymousID,
		Project:        info.Project,
		SwVersion:      info.SwVersion,
		CarType:        info.CarType,
		SubCarType:     info.SubCarType,
		BodyParams:     info.BodyParams,
		CameraParams:   info.CameraParams,
		ImuParams:      info.ImuParams,
		LidarParams:    info.LidarParams,
		NpShadowSwitch: info.NpShadowSwitch,
		SourceTar:      info.SourceTar,
		CreateTime:     info.CreateTime,
		UpdateTime:     info.UpdateTime,
	}
}
