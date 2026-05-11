# API 合同草案（v0.1-v0.2）

## 1. 约定

* Base URL：`/api/v1`
* 鉴权：
  * 管理端：`X-API-Key: <api_key>`（仅在服务端配置 `ADMIN_API_KEY` 后启用）
  * Agent：`X-Node-Token: <node_token>`
* 响应格式：

```json
{
  "code": 0,
  "message": "ok",
  "data": {}
}
```

## 2. 管理端 API

## 2.1 创建节点

* `POST /nodes`
* 请求体：

```json
{
  "name": "hk-01",
  "mode": "snippet"
}
```

* 返回：节点ID、安装命令、初始 token

## 2.2 查询节点列表

* `GET /nodes`
* 参数：`status`、`keyword`、`page`、`size`
* 返回：节点状态、IP、最近心跳、最近配置版本

## 2.3 下发配置

* `POST /nodes/{node_id}/configs/publish`
* 请求体：

```json
{
  "protocol": "vless",
  "transport": "ws",
  "enable_tls": false
}
```

* 返回：`config_version_id`、`dispatch_task_id`、`signature`、`operation_id`

## 2.4 获取订阅

* `GET /subscriptions/{format}`
* `format`：`clash`、`v2ray`、`json`
* 返回：订阅内容与版本号

## 2.5 域名绑定

* `POST /domains/bind`
* 请求体：

```json
{
  "domain": "example.com",
  "node_id": "node_xxx"
}
```

## 3. Agent API

## 3.1 节点注册

* `POST /agent/register`
* 请求体：

```json
{
  "hostname": "vps-1",
  "ip": "1.2.3.4",
  "capabilities": {
    "nginx": true,
    "bt_api": true
  }
}
```

* 返回：`node_id`、`node_token`、`poll_interval_sec`

## 3.2 拉取配置

* `GET /agent/configs/latest`
* 返回：配置版本、签名、执行策略

## 3.3 上报执行结果

* `POST /agent/tasks/{task_id}/report`
* 请求体：

```json
{
  "result": "success",
  "message": "",
  "signature": "sha256-hex"
}
```

## 3.4 心跳上报

* `POST /agent/heartbeat`
* 请求体：

```json
{
  "status": "online",
  "ip": "1.2.3.4",
  "agent_version": "0.1.0"
}
```

## 4. 错误码建议

| code | 含义 |
| --- | --- |
| 0 | 成功 |
| 1001 | 鉴权失败 |
| 1002 | 参数非法 |
| 2001 | 节点不存在 |
| 2002 | 配置签名错误 |
| 3001 | 服务端内部错误 |
| 3002 | Nginx 校验失败并已回滚 |
| 4001 | 集成服务调用失败（宝塔/Cloudflare） |

## 5. 版本兼容策略

* 管理端 API 采用路径版本号管理（`/v1`）
* Agent 最低支持版本由控制端配置，下发时返回兼容提示
* 增量字段遵循向后兼容，不移除既有字段
