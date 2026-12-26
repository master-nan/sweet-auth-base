# Sweet Admin

Sweet Admin 是一个通用后台底座，包含权限、菜单、配置、字典、审计日志、文件上传和低代码 CRUD 能力。后端使用 Go/Gin/Gorm，前端使用 Vue 3 + Quasar，默认数据库为 PostgreSQL，缓存为 Redis。

本地与 CI 的前端 Node.js 版本以仓库根 `.nvmrc` 为唯一真值。发布前使用带真实 PostgreSQL 16 DSN 的 `make release-check` 运行完整测试；部署、Migration Ledger、TLS、备份恢复和优雅关闭规则见平台部署运维指南。

常用入口：

- 文档总导航：[docs/README.md](docs/README.md)
- 工程扩展步骤：[平台扩展开发指南](docs/engineering/ExtensionDevelopmentGuide.md)
- 运行、测试、Docker、数据库和发布说明：[平台部署运维指南](docs/operations/PlatformOperationsGuide.md)
- 低代码发布、字段、按钮和权限排查：[低代码配置手册](docs/user-guide/LowCodeManual.md)
- 字段输入类型：[字段类型指南](docs/user-guide/FieldTypeGuide.md)
- 字段联动配置：[联动配置说明](docs/user-guide/LinkageConfig.md)
- 数据权限使用：[管理员手册](docs/user-guide/DataPermissionUserGuide.md)

## 开发检查

本地推送前，在仓库根目录用 `.nvmrc` 指定的 Node 版本运行 `make release-check-local`。它使用 Docker 启动独立的 PostgreSQL 16（随机本机端口），按锁文件安装前端依赖并调用同一个 `make release-check`，退出后清理临时容器。不需要启动开发环境。普通 `go test ./...` 在未设置测试库地址时会跳过 PostgreSQL 专项测试。

Pull Request 会运行 `make ci-check`：检查敏感信息和文档，测试 Node 运维脚本，使用真实 PostgreSQL 运行一次后端测试，并执行前端 test、lint、typecheck 和 build。

代码推送到 `main` 或 `master` 后会运行 `make release-check`。它先完成上述日常检查，再增加后端 `count=3` 重复测试和全仓 Go race 检查。任意一步失败，GitHub Actions 都会失败。当前不另设 Nightly；如果以后出现仅靠多次重复运行才能稳定发现的问题，再增加定时检查。

## 快速启动

启动完整 Docker 本地环境：

```bash
make docker-up
```

默认访问：

- 前端：http://localhost:8008/sweet_admin
- 后端 API 前缀：http://localhost:9009/sweet_admin
- 后端健康检查：http://localhost:9009/healthz、http://localhost:9009/readyz
- Swagger：http://localhost:9009/swagger/index.html
- PostgreSQL：localhost:15432
- Redis：localhost:16380

如果本机已有服务占用默认端口，可以临时覆盖：

```bash
SWEET_ADMIN_FRONTEND_PORT=18008 \
SWEET_ADMIN_BACKEND_PORT=19009 \
SWEET_ADMIN_POSTGRES_PORT=15433 \
SWEET_ADMIN_REDIS_PORT=16381 \
make docker-up
```

默认账号：

```text
账号：admin
密码：admin123
```

`admin123` 只用于本地初始化。连接已有数据库、预发或生产环境时，必须通过 `APP_BOOTSTRAP_ADMIN_PASSWORD` 设置强密码，并在首次登录后立即修改管理员密码。

## 本地开发

后端：

```bash
cd backend
go mod tidy
go run main.go
```

前端：

```bash
cd frontend
nvm use "$(cat ../.nvmrc)"
yarn
quasar dev
```

前端本地开发默认读取 [frontend/.env.development](frontend/.env.development)，后端本地开发默认读取 [backend/config-dev.yaml](backend/config-dev.yaml)。

本机 Go 后端要复用 Docker 的数据库和 Redis，需设置 `APP_DBS_PRIMARY_PORT=15432` 和 `APP_REDIS_PORT=16380`。若还要共用登录账号，两端的 `conf.salt` 也须一致。可用项目根目录的私有 `.env` 为本地 Docker 设置 `SWEET_ADMIN_LOCAL_AUTH_SALT`，无需切换 `APP_ENV`。详见[本地开发启动](docs/operations/PlatformOperationsGuide.md#3-本地开发启动)。

## 文档

- [文档总导航](docs/README.md)
- [系统使用手册](docs/user-guide/PlatformUserGuide.md)
- [项目结构说明](docs/engineering/ProjectStructureGuide.md)
- [平台部署运维指南](docs/operations/PlatformOperationsGuide.md)
