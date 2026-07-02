//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"fdi_vehicle_info_etl/internal/biz"
	"fdi_vehicle_info_etl/internal/conf"
	"fdi_vehicle_info_etl/internal/data"
	"fdi_vehicle_info_etl/internal/route"
	"fdi_vehicle_info_etl/internal/server"
	"fdi_vehicle_info_etl/internal/service"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(*conf.Server, *conf.Data, log.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, route.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
