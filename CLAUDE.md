# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Momenta FDI 云平台的车辆信息 ETL 微服务，基于 Kratos v2 框架，提供 gRPC、HTTP、Gin、WebSocket 四种传输协议。Go 1.18，模块名 `fdi_vehicle_info_etl`。

## Build & Development Commands

```bash
# 初始化环境（安装 protoc 插件、wire 等工具，拉取 IDL 子模块）
make init

# 从 proto 文件生成 API 代码（pb.go、gRPC、HTTP、OpenAPI）
make api

# 生成内部 proto 配置文件
make config

# 生成 Swagger 文档（Gin）
make swagger

# 运行 Wire 依赖注入代码生成
make generate

# 一键执行 api + config + swagger + generate
make all

# 编译到 bin/ 目录
make build

# 运行服务（需要先配置环境变量或使用 dev 配置）
./bin/fdi_vehicle_info_etl -conf ./configs/config-dev.yaml
```

### 测试

```bash
# 运行所有测试
go test ./...

# 运行单个包的测试
go test ./utils/strings/...

# 运行指定测试函数
go test ./utils/slice/ -run TestContains
```

### Docker

```bash
docker build -t fdi-vehicle-info-etl .
docker run --rm -p 8000:8000 -p 9000:9000 -p 8080:8080 -e RUN_MODE=dev <image>
```

## Architecture

采用 Kratos 标准三层架构 + Wire 依赖注入：

```
Transport (server/)  →  Service (service/)  →  Biz (biz/)  →  Data (data/)
```

- **server/** — 四种 Server：gRPC(:9000)、Kratos HTTP(:8000, gRPC 网关)、Gin(:8080, Web API + Swagger)、Simple(无状态服务)
- **service/** — API 处理层。`greeter_rpc.go` 处理 gRPC，`greeter_api.go` 处理 Gin HTTP，`websocket.go` 处理 WS
- **biz/** — 业务逻辑层，定义 Repo 接口（如 `GreeterRepo`）和 Usecase（如 `GreeterUsecase`）
- **data/** — 数据持久化层，实现 biz 中定义的 Repo 接口。管理 MySQL(GORM)、Redis Cluster、ClickHouse、gRPC 客户端连接
- **route/** — Gin 路由注册和中间件（Keycloak 认证、用户权限等）
- **conf/** — `conf.proto` 定义配置结构，通过 protobuf 生成 Go 代码
- **api/** + **idl/** — Proto 定义。`idl/` 是 cloud-idl 子模块（`make submodule` 拉取）
- **utils/** — 工具包（日志、字符串、切片、自定义 transport）

### Wire 依赖注入

入口在 `cmd/fdi_vehicle_info_etl/wire.go`，注入链：

```
server.ProviderSet → data.ProviderSet → route.ProviderSet → biz.ProviderSet → service.ProviderSet → newApp
```

修改依赖后需运行 `make generate` 重新生成 `wire_gen.go`。

### Proto 工作流

1. API proto 放在 `api/` 或 `idl/`（子模块）
2. 内部配置 proto 放在 `internal/conf/`
3. `make api` 生成 gRPC stub、HTTP handler、OpenAPI spec
4. `make config` 生成配置结构体
5. 生成后会自动注入 struct tag 并移除 `omitempty`

### 配置

YAML 配置文件在 `configs/`，支持 `${ENV_VAR:default}` 语法引用环境变量。关键环境变量：
- `RUN_MODE` — 运行环境（dev/prd），决定加载哪个配置文件
- `MYSQL_USERNAME`, `MYSQL_PASSWORD`, `MYSQL_ADDR`
- `REDIS_ADDRS`, `REDIS_PASSWORD`
- `KEYCLOAK_URL`, `KEYCLOAK_REALM`
- `UM_ENDPOINT` — 用户管理服务 gRPC 地址
- `KAFKA_BROKERS`, `FIS_PROBE_ON`
- `CLICKHOUSE_ON` — ClickHouse 开关
- `FUNC_SCOPE` — 功能域范围

## Key Dependencies

- **框架**: Kratos v2.7.2, Gin v1.9.1
- **数据**: GORM (MySQL + ClickHouse), go-redis v9 (Cluster), Sarama (Kafka)
- **认证**: gin-keycloak (SSO), OAuth2
- **通信**: gRPC, gorilla/websocket
- **内部库**: `gerr.git`（错误码处理）, `gotools.git`（通用工具）
- **代码生成**: Wire, protoc + protoc-gen-go/go-grpc/go-http/openapi, swag

## Conventions

- ORM 模型在 `internal/data/orm/`，模型名以 `Do` 后缀（如 `GreeterDo`）
- Repo 接口定义在 biz 层，实现在 data 层
- Gin 路由在 `route/` 中注册，不在 server 中直接定义
- 错误处理使用 `gerr` 库的错误码机制
- Swagger 注解写在 `internal/service/` 和 `internal/server/gin.go` 中
