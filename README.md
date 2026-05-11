# AutoNode

一个轻量的多节点代理自动化管理平台：
- 一键部署控制端
- 一条命令接入节点
- 自动下发配置与订阅输出
- 支持 Cloudflare / 宝塔集成（可 mock / real 切换）

> 说明：本项目由 AI 协助生成并持续迭代，建议在测试环境验证后再用于生产。

## 适用场景

- 你有多台 Linux VPS，需要统一管理节点配置
- 你使用 Nginx（含宝塔场景），希望低侵入自动化
- 你希望通过订阅统一分发节点给客户端

## 核心特性

- 控制端：Go + SQLite，单二进制运行，部署简单
- 节点端：脚本安装，自动注册、心跳、拉配置、上报状态
- 调度机制：失败重试、运行超时重排、节点离线降级
- 安全机制：管理端 `X-API-Key`（可选）、节点 `X-Node-Token`、配置签名校验
- 集成能力：Cloudflare DNS、宝塔 Nginx，支持 mock/real
- 可观测性：审计日志、运行指标、上线前检查

## 架构概览

- `backend/` 控制端 API 服务（Go + SQLite）
- `frontend/` 管理台（React + Vite）
- `scripts/` 安装、卸载、检查与基准脚本
- `docs/` 设计与开发技术文档

## 快速开始（推荐 Linux）

### 1) 安装依赖

- Go 1.22+
- Node.js 18+
- Yarn 1.x
- curl
- systemd（用于服务托管）

### 2) 启动控制端（开发模式）

```bash
cd backend
go run .
```

默认地址：`http://localhost:8080`

### 3) 启动前端（开发模式）

```bash
cd frontend
yarn install
yarn dev --host 0.0.0.0 --port 5173
```

默认地址：`http://localhost:5173`

### 4) 节点接入

在控制端创建节点后，复制安装命令并在节点执行：

```bash
bash scripts/install_node.sh http://<控制端IP>:8080
```

## 生产部署（Linux）

### 1) 控制端安装

```bash
bash scripts/install.sh
```

安装脚本会：
- 编译后端
- 写入 systemd 服务 `autonode-backend`
- 启动服务并进行健康检查

### 2) 关键环境变量

控制端读取 `/etc/autonode/backend.env`：

- `ADMIN_API_KEY`：管理端鉴权密钥
- `CONTROL_PUBLIC_URL`：控制端外部访问地址（用于生成节点安装命令）
- `INSTALL_NODE_SCRIPT_URL`：节点安装脚本公网地址
- `MOCK_CLOUDFLARE`：`1` mock / `0` real
- `MOCK_BT`：`1` mock / `0` real
- `SERVER_TLS_CERT_FILE`：TLS 证书路径（可选）
- `SERVER_TLS_KEY_FILE`：TLS 私钥路径（可选）
- `CLOUDFLARE_API_BASE`：Cloudflare API 基地址（可选，默认官方）

## 使用流程（用户视角）

### 第一次使用

1. 部署控制端
2. 打开管理台创建节点
3. 复制节点安装命令到 VPS 执行
4. 为节点发布配置
5. 在“订阅输出”复制 JSON/V2Ray/Clash 内容给客户端

### 日常操作

- 节点管理：查看在线状态、IP、延迟、心跳时间
- 任务管理：查看任务状态、失败任务一键重试
- 域名管理：新增域名、绑定节点与路径
- 集成管理：保存 Cloudflare / 宝塔配置并执行动作
- 运维总览：查看指标、审计日志、上线前检查

## 集成说明

### Cloudflare

- 保存 `api_token` 和 `zone_id`
- 执行 DNS 同步接口
- real 模式下自动进行记录创建/更新

### 宝塔

- 保存 `panel_url` 和 `panel_key`
- 支持 `dry_run`
- real 模式下调用宝塔接口应用 Nginx 片段

## 安全建议

- 生产环境务必设置 `ADMIN_API_KEY`
- 使用 HTTPS（配置 `SERVER_TLS_CERT_FILE` / `SERVER_TLS_KEY_FILE`）
- 节点 Token 不要泄露
- 定期检查审计日志：`/api/v1/audit-logs`

## 常用脚本

- `scripts/install.sh`：Linux 控制端安装
- `scripts/install_node.sh`：Linux 节点安装
- `scripts/uninstall_node.sh`：Linux 节点卸载
- `scripts/linux_check.sh`：Linux 最小检查
- `scripts/nfr_benchmark.sh`：NFR 快速基准

## API 概览

主要接口前缀：`/api/v1`

- 健康：`/health`
- 节点：`/nodes`、`/nodes/{id}/detail`、`/nodes/{id}/install-command`
- 任务：`/tasks`、`/tasks/{id}/retry`
- 订阅：`/subscriptions/json|v2ray|clash`
- 域名：`/domains`、`/domains/bind`
- 集成：`/integrations/cloudflare/*`、`/integrations/bt/*`、`/integrations/jobs`
- 运维：`/audit-logs`、`/metrics/summary`、`/ops/bootstrap-check`

## 注意事项

- 目前项目可用于测试/灰度，生产前请先完成你自己的安全加固与压测
- Cloudflare/宝塔真实联调前，先用 mock 模式验证流程
- Windows 本地开发建议使用 `scripts/dev.ps1`

## 技术文档

开发与实现细节已迁移到：

- `docs/开发技术说明.md`
- `docs/01-需求追踪矩阵.md`
- `docs/06-开发进度与收口报告.md`

## 许可证

当前仓库未附带正式开源许可证文件。若你计划公开开源，建议补充 `LICENSE`（如 MIT）。
