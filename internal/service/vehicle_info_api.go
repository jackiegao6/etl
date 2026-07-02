package service

import (
	"encoding/csv"
	"strconv"
	"time"

	"fdi_vehicle_info_etl/api"
	"fdi_vehicle_info_etl/internal/biz"

	"devops.momenta.works/Momenta/FDI/_git/gerr.git/gcode"
	"github.com/gin-gonic/gin"
)

// VehicleInfoApiService 车辆信息查询 HTTP 接口
type VehicleInfoApiService struct {
	repo biz.VehicleInfoRepo
}

func NewVehicleInfoApiService(repo biz.VehicleInfoRepo) *VehicleInfoApiService {
	return &VehicleInfoApiService{repo: repo}
}

// vehicleInfoDTO — API 层响应数据，与领域模型解耦，swag 可直接解析
type vehicleInfoDTO struct {
	AnonymousID    string `json:"anonymous_id"`
	Project        string `json:"project"`
	SwVersion      string `json:"sw_version"`
	CarType        string `json:"car_type"`
	SubCarType     string `json:"sub_car_type"`
	BodyParams     string `json:"body_params"`
	CameraParams   string `json:"camera_params"`
	ImuParams      string `json:"imu_params"`
	LidarParams    string `json:"lidar_params"`
	NpShadowSwitch int32  `json:"np_shadow_switch"`
	SourceTar      string `json:"source_tar"`
	CreateTime     string `json:"create_time"`
	UpdateTime     string `json:"update_time"`
}

type vehicleInfoResp struct {
	Code    int32           `json:"code"`
	Message string          `json:"message"`
	Data    *vehicleInfoDTO `json:"data"`
}

func (v *vehicleInfoResp) GetCode() int32     { return v.Code }
func (v *vehicleInfoResp) GetMessage() string { return v.Message }

func toVehicleInfoDTO(info *biz.VehicleInfo) *vehicleInfoDTO {
	if info == nil {
		return nil
	}
	return &vehicleInfoDTO{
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
		CreateTime:     info.CreateTime.Format("2006-01-02 15:04:05"),
		UpdateTime:     info.UpdateTime.Format("2006-01-02 15:04:05"),
	}
}

// GetVehicleInfo godoc
//
//	@Summary		查询车辆信息
//	@Description	根据 anonymous_id 查询车辆信息
//	@Tags			VehicleInfo
//	@Produce		json
//	@Param			anonymous_id	query		string	true	"车辆匿名ID"
//	@Success		200				{object}	vehicleInfoResp
//	@Router			/v1/vehicle_info [get]
func (s *VehicleInfoApiService) GetVehicleInfo(ctx *gin.Context) (api.HttpResponse, error) {
	anonymousID := ctx.Query("anonymous_id")
	info, err := s.repo.GetByAnonymousID(ctx, anonymousID)
	if err != nil {
		return &vehicleInfoResp{
			Code:    int32(gcode.CodeNotFound.Code()),
			Message: err.Error(),
		}, nil
	}
	return &vehicleInfoResp{
		Code:    int32(gcode.CodeOK.Code()),
		Message: gcode.CodeOK.Message(),
		Data:    toVehicleInfoDTO(info),
	}, nil
}

// vehicleInfoListItemDTO — 列表接口单条响应 DTO，不含大文本字段
type vehicleInfoListItemDTO struct {
	AnonymousID    string `json:"anonymous_id"`
	Project        string `json:"project"`
	SwVersion      string `json:"sw_version"`
	CarType        string `json:"car_type"`
	SubCarType     string `json:"sub_car_type"`
	NpShadowSwitch int32  `json:"np_shadow_switch"`
	CreateTime     string `json:"create_time"`
	UpdateTime     string `json:"update_time"`
}

type pageInfo struct {
	PageSize  int   `json:"page_size"`
	PageIndex int   `json:"page_index"`
	Total     int64 `json:"total"`
}

type vehicleInfoListResp struct {
	Code    int32                     `json:"code"`
	Message string                    `json:"message"`
	Page    *pageInfo                 `json:"page"`
	Data    []*vehicleInfoListItemDTO `json:"data"`
}

func (v *vehicleInfoListResp) GetCode() int32     { return v.Code }
func (v *vehicleInfoListResp) GetMessage() string { return v.Message }

func toVehicleInfoListItemDTO(info *biz.VehicleInfo) *vehicleInfoListItemDTO {
	return &vehicleInfoListItemDTO{
		AnonymousID:    info.AnonymousID,
		Project:        info.Project,
		SwVersion:      info.SwVersion,
		CarType:        info.CarType,
		SubCarType:     info.SubCarType,
		NpShadowSwitch: info.NpShadowSwitch,
		CreateTime:     info.CreateTime.Format("2006-01-02 15:04:05"),
		UpdateTime:     info.UpdateTime.Format("2006-01-02 15:04:05"),
	}
}

func listErrResp(code gcode.Code, msg string) *vehicleInfoListResp {
	return &vehicleInfoListResp{
		Code:    int32(code.Code()),
		Message: msg,
	}
}

// ListVehicleInfo godoc
//
//	@Summary		量产车辆信息列表
//	@Description	分页查询车辆标定信息，默认按 anonymous_id 正序展示，支持按多个字段过滤
//	@Tags			VehicleInfo
//	@Produce		json
//	@Param			page_size		query		int		true	"每页数量"
//	@Param			page_index		query		int		true	"页码（从1开始）"
//	@Param			anonymous_id	query		string	false	"车辆匿名ID"
//	@Param			project			query		string	false	"项目名"
//	@Param			sw_version		query		string	false	"软件版本"
//	@Param			car_type		query		string	false	"车型"
//	@Param			sub_car_type	query		string	false	"子车型"
//	@Param			np_shadow_switch query		int		false	"影子模式开关（0/1/2，不传则不过滤）"
//	@Param			start_create_time	query		int		false	"创建时间起始，Unix 时间戳（秒）"
//	@Param			end_create_time		query		int		false	"创建时间截止，Unix 时间戳（秒）"
//	@Success		200				{object}	vehicleInfoListResp
//	@Router			/v1/list [get]
func (s *VehicleInfoApiService) ListVehicleInfo(ctx *gin.Context) (api.HttpResponse, error) {
	pageSize, _ := strconv.Atoi(ctx.DefaultQuery("page_size", "10"))
	pageIndex, _ := strconv.Atoi(ctx.DefaultQuery("page_index", "1"))
	if pageSize <= 0 || pageSize > 200 {
		return listErrResp(gcode.CodeInvalidRequest, "page_size must be between 1 and 200"), nil
	}
	if pageIndex <= 0 {
		return listErrResp(gcode.CodeInvalidRequest, "page_index must be >= 1"), nil
	}

	query := &biz.VehicleInfoQuery{
		AnonymousID:    ctx.Query("anonymous_id"),
		Project:        ctx.Query("project"),
		SwVersion:      ctx.Query("sw_version"),
		CarType:        ctx.Query("car_type"),
		SubCarType:     ctx.Query("sub_car_type"),
		NpShadowSwitch: -1,
		PageSize:       pageSize,
		PageIndex:      pageIndex,
	}

	if npStr := ctx.Query("np_shadow_switch"); npStr != "" {
		npVal, err := strconv.Atoi(npStr)
		if err != nil {
			return listErrResp(gcode.CodeInvalidRequest, "np_shadow_switch must be an integer"), nil
		}
		query.NpShadowSwitch = int32(npVal)
	}

	if s := ctx.Query("start_create_time"); s != "" {
		ts, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return listErrResp(gcode.CodeInvalidRequest, "invalid start_create_time, expected unix timestamp"), nil
		}
		query.StartTime = time.Unix(ts, 0)
	}
	if s := ctx.Query("end_create_time"); s != "" {
		ts, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return listErrResp(gcode.CodeInvalidRequest, "invalid end_create_time, expected unix timestamp"), nil
		}
		query.EndTime = time.Unix(ts, 0)
	}

	infos, total, err := s.repo.List(ctx, query)
	if err != nil {
		return listErrResp(gcode.CodeInternalError, err.Error()), nil
	}

	items := make([]*vehicleInfoListItemDTO, len(infos))
	for i, info := range infos {
		items[i] = toVehicleInfoListItemDTO(info)
	}
	return &vehicleInfoListResp{
		Code:    int32(gcode.CodeOK.Code()),
		Message: gcode.CodeOK.Message(),
		Page:    &pageInfo{PageSize: pageSize, PageIndex: pageIndex, Total: total},
		Data:    items,
	}, nil
}

type propertyValueListResp struct {
	Code    int32    `json:"code"`
	Message string   `json:"message"`
	Data    []string `json:"data"`
}

func (v *propertyValueListResp) GetCode() int32     { return v.Code }
func (v *propertyValueListResp) GetMessage() string { return v.Message }

// PropertyValueList godoc
//
//	@Summary		字段值下拉提示
//	@Description	根据 property_code 和前缀关键字，返回去重的字段值列表，用于前端 autocomplete
//	@Tags			VehicleInfo
//	@Produce		json
//	@Param			property_code	query		string	true	"字段名：anonymous_id / project / sw_version / car_type / sub_car_type"
//	@Param			property_value	query		string	false	"前缀关键字，不传则返回所有"
//	@Success		200				{object}	propertyValueListResp
//	@Router			/v1/property_value_list [get]
func (s *VehicleInfoApiService) PropertyValueList(ctx *gin.Context) (api.HttpResponse, error) {
	propertyCode := ctx.Query("property_code")
	propertyValue := ctx.Query("property_value")

	values, err := s.repo.PropertyValueList(ctx, propertyCode, propertyValue)
	if err != nil {
		return &propertyValueListResp{
			Code:    int32(gcode.CodeInvalidRequest.Code()),
			Message: err.Error(),
		}, nil
	}
	return &propertyValueListResp{
		Code:    int32(gcode.CodeOK.Code()),
		Message: gcode.CodeOK.Message(),
		Data:    values,
	}, nil
}

// DownloadByFilter godoc
//
//	@Summary		按筛选条件全量下载车辆信息
//	@Description	参数同列表接口，至少需要传 anonymous_id、project、car_type 之一，游标分批流式写出 CSV
//	@Tags			VehicleInfo
//	@Produce		text/csv
//	@Param			anonymous_id		query	string	false	"车辆匿名ID"
//	@Param			project				query	string	false	"项目名"
//	@Param			sw_version			query	string	false	"软件版本"
//	@Param			car_type			query	string	false	"车型"
//	@Param			sub_car_type		query	string	false	"子车型"
//	@Param			np_shadow_switch	query	int		false	"影子模式开关（0/1/2，不传则不过滤）"
//	@Param			start_create_time	query	int		false	"创建时间起始，Unix 时间戳（秒）"
//	@Param			end_create_time		query	int		false	"创建时间截止，Unix 时间戳（秒）"
//	@Router			/v1/download/filter [get]
func (s *VehicleInfoApiService) DownloadByFilter(ctx *gin.Context) {
	query := &biz.VehicleInfoQuery{
		AnonymousID:    ctx.Query("anonymous_id"),
		Project:        ctx.Query("project"),
		SwVersion:      ctx.Query("sw_version"),
		CarType:        ctx.Query("car_type"),
		SubCarType:     ctx.Query("sub_car_type"),
		NpShadowSwitch: -1,
	}

	if npStr := ctx.Query("np_shadow_switch"); npStr != "" {
		npVal, err := strconv.Atoi(npStr)
		if err != nil {
			ctx.JSON(200, listErrResp(gcode.CodeInvalidRequest, "np_shadow_switch must be an integer"))
			return
		}
		query.NpShadowSwitch = int32(npVal)
	}

	if s := ctx.Query("start_create_time"); s != "" {
		ts, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			ctx.JSON(200, listErrResp(gcode.CodeInvalidRequest, "invalid start_create_time, expected unix timestamp"))
			return
		}
		query.StartTime = time.Unix(ts, 0)
	}

	if s := ctx.Query("end_create_time"); s != "" {
		ts, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			ctx.JSON(200, listErrResp(gcode.CodeInvalidRequest, "invalid end_create_time, expected unix timestamp"))
			return
		}
		query.EndTime = time.Unix(ts, 0)
	}

	ctx.Header("Content-Disposition", "attachment; filename=vehicle_info_export.csv")
	ctx.Header("Content-Type", "text/csv; charset=utf-8")
	ctx.Writer.Write([]byte{0xEF, 0xBB, 0xBF}) //nolint:errcheck

	w := csv.NewWriter(ctx.Writer)
	w.Write([]string{ //nolint:errcheck
		"anonymous_id", "project", "sw_version", "car_type", "sub_car_type",
		"np_shadow_switch", "create_time", "update_time",
	})
	w.Flush()
	ctx.Writer.Flush()

	const batchSize = 1000
	lastID := ""
	for {
		infos, err := s.repo.ListAllByFilter(ctx, query, lastID, batchSize)
		if err != nil || len(infos) == 0 {
			break
		}
		for _, info := range infos {
			w.Write([]string{ //nolint:errcheck
				info.AnonymousID,
				info.Project,
				info.SwVersion,
				info.CarType,
				info.SubCarType,
				strconv.Itoa(int(info.NpShadowSwitch)),
				info.CreateTime.Format("2006-01-02 15:04:05"),
				info.UpdateTime.Format("2006-01-02 15:04:05"),
			})
		}
		w.Flush()
		ctx.Writer.Flush()
		lastID = infos[len(infos)-1].AnonymousID
		if len(infos) < batchSize {
			break
		}
	}
}
