package server

import (
	"fdi_vehicle_info_etl/internal/biz"
	"fdi_vehicle_info_etl/utils/transport/simple"
)

// NewSimpleServer new a simple server.
func NewSimpleServer(bsGroup *biz.BackendServerGroup) *simple.Server {
	srv := simple.NewServer()
	srv.RegisterSimpleServer(bsGroup)
	return srv
}
