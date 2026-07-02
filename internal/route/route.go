package route

import (
	"github.com/google/wire"

	"fdi_vehicle_info_etl/internal/conf"
	"fdi_vehicle_info_etl/internal/service"
)

var ProviderSet = wire.NewSet(RegisterHttpService)

func RegisterHttpService(
	cd *conf.Data,
	vehicleService *service.GreeterApiService,
	wsService *service.WsService,
	viService *service.VehicleInfoApiService,
) []GroupUrl {

	var routes []GroupUrl
	routes = append(routes, RegisterGreeterService(vehicleService, cd))
	routes = append(routes, RegisterWebsocketService(wsService, cd))
	routes = append(routes, RegisterVehicleInfoService(viService, cd))

	return routes
}
