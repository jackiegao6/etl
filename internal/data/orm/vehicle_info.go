package orm

import "time"

// VehicleInfo — 对应 MySQL 表 vehicle_info_forever_log
type VehicleInfo struct {
	AnonymousID    string    `json:"anonymous_id"      gorm:"column:anonymous_id;type:varchar(64);primaryKey"`
	Project        string    `json:"project"           gorm:"column:project;type:varchar(64);index"`
	SwVersion      string    `json:"sw_version"        gorm:"column:sw_version;type:varchar(128)"`
	CarType        string    `json:"car_type"          gorm:"column:car_type;type:varchar(64);index"`
	SubCarType     string    `json:"sub_car_type"      gorm:"column:sub_car_type;type:varchar(64)"`
	BodyParams     string    `json:"body_params"       gorm:"column:body_params;type:mediumtext"`
	CameraParams   string    `json:"camera_params"     gorm:"column:camera_params;type:mediumtext"`
	ImuParams      string    `json:"imu_params"        gorm:"column:imu_params;type:mediumtext"`
	LidarParams    string    `json:"lidar_params"      gorm:"column:lidar_params;type:mediumtext"`
	NpShadowSwitch int32     `json:"np_shadow_switch"  gorm:"column:np_shadow_switch;type:tinyint;default:2"`
	SourceTar      string    `json:"source_tar"        gorm:"column:source_tar;type:varchar(512)"`
	CreateTime     time.Time `json:"create_time"       gorm:"column:create_time;index"`
	UpdateTime     time.Time `json:"update_time"       gorm:"column:update_time"`
}

func (VehicleInfo) TableName() string {
	return "vehicle_info_forever_log"
}
