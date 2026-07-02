package route

import (
	"fdi_vehicle_info_etl/internal/conf"
	"fdi_vehicle_info_etl/internal/service"
)

func RegisterVehicleInfoService(s *service.VehicleInfoApiService, cd *conf.Data) GroupUrl {
	return GroupUrl{
		GroupAddr: "/mass_vehicle/v1",
		Urls: []Url{
			{
				JsonHandlerFunc: s.GetVehicleInfo,
				Path:            "/info",
				Method:          GET,
				Middleware:      nil,
			},
			{
				JsonHandlerFunc: s.ListVehicleInfo,
				Path:            "/list",
				Method:          GET,
				Middleware:      nil,
			},
			{
				JsonHandlerFunc: s.PropertyValueList,
				Path:            "/property_value_list",
				Method:          GET,
				Middleware:      nil,
			},
			{
				EmptyHandlerFunc: s.DownloadByFilter,
				Path:             "/download/filter",
				Method:           GET,
				Middleware:       nil,
			},
		},
		Middleware: nil,
	}
}
