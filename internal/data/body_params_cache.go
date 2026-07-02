package data

import (
	"context"
	"fmt"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

const bodyParamsTTL = 30 * time.Minute

func bodyParamsCacheKey(env, project, carType, subCarType string) string {
	prefix := "dev"
	if env == "prd" {
		prefix = "prd"
	}
	return fmt.Sprintf("%s_fdi_vehicle_body_params:%s:%s:%s", prefix, project, carType, subCarType)
}

// 获取缓存中车身参数
func (r *vehicleInfoRepo) GetCachedBodyParams(ctx context.Context, project, carType, subCarType string) (string, bool) {
	key := bodyParamsCacheKey(r.data.env, project, carType, subCarType)
	value, err := r.data.rDB.Get(ctx, key).Result()
	if err != nil {
		return value, false
	}
	return value, true
}

// 设置缓存中车身参数
func (r *vehicleInfoRepo) SetCachedBodyParams(ctx context.Context, project, carType, subCarType, value string) {
	key := bodyParamsCacheKey(r.data.env, project, carType, subCarType)
	if err := r.data.rDB.Set(ctx, key, value, bodyParamsTTL).Err(); err != nil {
		log.Warnf("redis set body params failed, key=%s: %v", key, err)
	}
}
