package biz

import (
	"context"
	"time"
)

// VehicleInfo 车辆信息领域模型
type VehicleInfo struct {
	AnonymousID    string    `json:"anonymous_id"`
	Project        string    `json:"project"`
	SwVersion      string    `json:"sw_version"`
	CarType        string    `json:"car_type"`
	SubCarType     string    `json:"sub_car_type"`
	BodyParams     string    `json:"body_params"`
	CameraParams   string    `json:"camera_params"`
	ImuParams      string    `json:"imu_params"`
	LidarParams    string    `json:"lidar_params"`
	NpShadowSwitch int32     `json:"np_shadow_switch"`
	SourceTar      string    `json:"source_tar"`
	CreateTime     time.Time `json:"create_time"`
	UpdateTime     time.Time `json:"update_time"`
}

// VehicleInfoQuery 列表查询条件
type VehicleInfoQuery struct {
	AnonymousID    string
	Project        string
	SwVersion      string
	CarType        string
	SubCarType     string
	NpShadowSwitch int32     // 0/1/2 精确过滤，-1 表示前端未传值不过滤
	StartTime      time.Time // 零值表示不过滤
	EndTime        time.Time // 零值表示不过滤
	PageSize       int
	PageIndex      int
}

// VehicleInfoRepo 车辆信息落库接口
type VehicleInfoRepo interface {
	Upsert(ctx context.Context, info *VehicleInfo) error
	BatchUpsert(ctx context.Context, infos []*VehicleInfo) error
	GetByAnonymousID(ctx context.Context, anonymousID string) (*VehicleInfo, error)
	ListAllByFilter(ctx context.Context, query *VehicleInfoQuery, lastID string, batchSize int) ([]*VehicleInfo, error)
	List(ctx context.Context, query *VehicleInfoQuery) ([]*VehicleInfo, int64, error)
	PropertyValueList(ctx context.Context, column, prefix string) ([]string, error)
	GetCachedBodyParams(ctx context.Context, project, carType, subCarType string) (string, bool)
	SetCachedBodyParams(ctx context.Context, project, carType, subCarType, value string)
}
