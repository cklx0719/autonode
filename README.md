# AutoNode 开发说明（MVP）

## 技术栈

* 后台：Go + SQLite
* 前端：React + Vite
* 包管理：yarn（不使用 npm）

## 目录结构

```text
backend/   Go 后台服务
frontend/  React 前端
docs/      需求与设计文档
```

## 国内网络环境建议

### 1) 前端依赖源检查（先检查再安装）

```powershell
yarn config set registry https://registry.npmmirror.com
yarn info react version
```

如果能快速返回版本号，说明镜像可用。

### 2) Go 依赖源检查

```powershell
go env GOPROXY
```

推荐值：

```text
https://goproxy.cn,direct
```

## 启动步骤（Windows PowerShell）

### 1) 启动后台

```powershell
cd f:\code\autonode\backend
$env:GOROOT='C:\Program Files\Go'
go run .
```

后台地址：`http://localhost:8080`

### 2) 启动前端

```powershell
cd f:\code\autonode\frontend
yarn dev --host 0.0.0.0 --port 5173
```

前端地址：`http://localhost:5173`

## 管理端鉴权（可选）

默认关闭。若要开启管理接口鉴权，启动后台前设置：

```powershell
$env:ADMIN_API_KEY='your-admin-key'
```

开启后，管理端接口需携带请求头：`X-API-Key: your-admin-key`。
（Agent 接口继续使用 `X-Node-Token`）

## 已实现 API（M1）

* `GET /api/v1/health`：健康检查
* `GET /api/v1/nodes`：节点列表
* `GET /api/v1/nodes/{node_id}/detail`：节点详情（含配置历史、任务历史）
* `POST /api/v1/nodes`：创建节点（字段：`name`、`mode`）
* `POST /api/v1/nodes/{node_id}/configs/publish`：发布配置并创建下发任务
* `GET /api/v1/tasks`：查看最近下发任务（支持 `status` 查询参数）
* `POST /api/v1/tasks/{task_id}/retry`：将失败任务重置为 `queued`
* `GET /api/v1/domains`：域名列表
* `POST /api/v1/domains`：创建域名
* `POST /api/v1/domains/bind`：绑定域名到节点与路径
* `GET /api/v1/integrations/cloudflare/config`：读取 Cloudflare 配置
* `POST /api/v1/integrations/cloudflare/config`：保存 Cloudflare 配置
* `POST /api/v1/integrations/cloudflare/dns/sync`：执行 Cloudflare DNS 同步（支持 mock/real）
* `GET /api/v1/integrations/bt/config`：读取宝塔配置
* `POST /api/v1/integrations/bt/config`：保存宝塔配置
* `POST /api/v1/integrations/bt/nginx/apply`：应用宝塔 Nginx 规则（支持 mock/real）
* `GET /api/v1/integrations/jobs`：查询最近集成任务记录（provider/action/status/message）
* `GET /api/v1/subscriptions/json`：订阅输出（仅包含 `online + applied` 节点）
* `GET /api/v1/subscriptions/v2ray`：输出 V2Ray 文本与 Base64（仅包含 `online + applied` 节点）
* `GET /api/v1/subscriptions/clash`：输出 Clash YAML（仅包含 `online + applied` 节点）
* `POST /api/v1/agent/register`：Agent 注册（自动创建或复用节点）
* `POST /api/v1/agent/heartbeat`：Agent 心跳上报（请求头需 `X-Node-Token`）
* `GET /api/v1/agent/configs/latest`：Agent 拉取最新配置（请求头需 `X-Node-Token`）
* `POST /api/v1/agent/tasks/{task_id}/report`：Agent 上报任务状态（`running/success/failed`，`success/failed` 需回传 `signature`）

## 任务与配置状态说明

* Agent 拉取 `latest` 时，若任务为 `queued`，服务端会自动置为 `running`
* Agent 上报 `success` 后：任务变为 `success`，配置变为 `applied`，响应中会给出是否存在下一条 `queued` 任务
* Agent 上报 `failed` 后：任务变为 `failed`（超过上限为 `failed_final`），配置变为 `failed`
* 订阅接口只输出当前 `online` 且存在 `applied` 配置的节点
* 运行中任务超过 90 秒会被调度器自动处理：未达上限则 `queued` 重试，达上限则 `failed_final`
* 配置发布时会生成 `signature`，Agent 回报时签名不匹配会被拒绝（错误码 `2002`）
* 节点心跳超过 90 秒未更新会自动从 `online` 降级为 `degraded`

## 当前已联调页面（React）

* 节点创建表单
* 节点列表展示
* 节点详情与历史查看（配置/任务）
* 节点详情显示下一待执行任务，并支持一键重试
* 域名管理（新增/绑定/列表）
* 集成配置管理（Cloudflare/宝塔）与执行按钮（支持 mock/real）
* 集成任务记录列表（provider/action/status/message/time）
* 全局发布参数（协议/传输/TLS）
* 节点行内发布按钮
* 下发任务列表
* 任务状态筛选
* 失败任务一键重试
* 订阅输出查看与复制（JSON / V2Ray Base64 / Clash YAML）
* 前端通过 Vite 代理转发 `/api` 到后台 `:8080`

## 注意事项

* 当前环境中检测到系统 `GOROOT` 变量可能指向无效目录，运行后台前请设置：

```powershell
$env:GOROOT='C:\Program Files\Go'
```

已提供 `scripts/dev.ps1`（Windows）：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/dev.ps1
```

可选参数：
* `-BackendOnly`
* `-FrontendOnly`

集成 mock 开关（默认都为 mock）：

```powershell
$env:MOCK_CLOUDFLARE='1'  # 1/true/on = mock；0/false/off = real
$env:MOCK_BT='1'          # 1/true/on = mock；0/false/off = real
```

若要启用真实调用，设置为 `0`（或 `false/off`）并确保已正确配置对应 provider 凭据。

发布前检查脚本（Windows）：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/release_check.ps1
```

开发进度收口报告：
* `docs/06-开发进度与收口报告.md`

## 控制端安装脚本（Linux）

```bash
bash scripts/install.sh
```

脚本会编译后台并以 `systemd` 启动 `autonode-backend` 服务。

## 错误码（当前）

* `0`：成功
* `1001`：鉴权失败（API Key 或 Node Token）
* `1002`：请求参数错误 / 方法不允许 / 路径不存在
* `2001`：业务对象不存在（节点/任务）
* `2002`：签名校验失败
* `3001`：服务端内部错误

## 打 v0.1 标签（当前目录若未初始化 Git）

```powershell
cd f:\code\autonode
git init
git add .
git commit -m "release: v0.1.0"
git tag -a v0.1.0 -m "v0.1.0"
```

## Agent 脚本雏形

已提供 `scripts/install_node.sh`（Linux）：

```bash
bash scripts/install_node.sh http://<控制端IP>:8080
```

当前能力：
* 注册节点
* 周期心跳
* 周期拉取配置并写日志
* 对拉到的任务执行最小上报闭环（`running -> success`，签名存在时）
* 优先使用 `systemd` 托管（`autonode-agent.service`），无 `systemd` 时回退 `nohup`

卸载脚本：

```bash
bash scripts/uninstall_node.sh
```
