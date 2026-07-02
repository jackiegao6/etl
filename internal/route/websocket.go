package route

import (
	"fdi_vehicle_info_etl/internal/conf"
	"fdi_vehicle_info_etl/internal/service"
)

func RegisterWebsocketService(s *service.WsService, cd *conf.Data) GroupUrl {
	return GroupUrl{
		GroupAddr: "/",
		Urls: []Url{
			{
				EmptyHandlerFunc: s.ReceiveWs,
				Path:             "ws",
				Method:           WS,
				Middleware:       nil,
			},
		},
	}
}
