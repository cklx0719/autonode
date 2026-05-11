import { useEffect, useState } from 'react'
import './App.css'

function App() {
  const [name, setName] = useState('')
  const [region, setRegion] = useState('')
  const [tags, setTags] = useState('')
  const [mode, setMode] = useState('snippet')
  const [nodes, setNodes] = useState([])
  const [loading, setLoading] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [tasks, setTasks] = useState([])
  const [publishingNodeId, setPublishingNodeId] = useState(null)
  const [publishProtocol, setPublishProtocol] = useState('vless')
  const [publishTransport, setPublishTransport] = useState('ws')
  const [publishTLS, setPublishTLS] = useState(false)
  const [taskStatusFilter, setTaskStatusFilter] = useState('')
  const [retryingTaskId, setRetryingTaskId] = useState(null)
  const [subscriptionType, setSubscriptionType] = useState('json')
  const [subscriptionText, setSubscriptionText] = useState('')
  const [loadingSubscription, setLoadingSubscription] = useState(false)
  const [selectedNodeId, setSelectedNodeId] = useState('')
  const [nodeDetail, setNodeDetail] = useState(null)
  const [loadingNodeDetail, setLoadingNodeDetail] = useState(false)
  const [retryingNextTask, setRetryingNextTask] = useState(false)
  const [domain, setDomain] = useState('')
  const [bindDomain, setBindDomain] = useState('')
  const [bindNodeId, setBindNodeId] = useState('')
  const [bindPath, setBindPath] = useState('')
  const [domains, setDomains] = useState([])
  const [submittingDomain, setSubmittingDomain] = useState(false)
  const [bindingDomain, setBindingDomain] = useState(false)
  const [cfToken, setCfToken] = useState('')
  const [cfZoneId, setCfZoneId] = useState('')
  const [btPanelUrl, setBtPanelUrl] = useState('')
  const [btPanelKey, setBtPanelKey] = useState('')
  const [integrationDomain, setIntegrationDomain] = useState('')
  const [integrationNodeId, setIntegrationNodeId] = useState('')
  const [integrationPath, setIntegrationPath] = useState('/demo')
  const [btDryRun, setBtDryRun] = useState(true)
  const [integrationResult, setIntegrationResult] = useState('')
  const [integrationJobs, setIntegrationJobs] = useState([])
  const [auditLogs, setAuditLogs] = useState([])
  const [loadingAuditLogs, setLoadingAuditLogs] = useState(false)
  const [installingNodeId, setInstallingNodeId] = useState(null)
  const [adminApiKey, setAdminApiKey] = useState('')
  const [metricsSummary, setMetricsSummary] = useState(null)
  const [bootstrapCheck, setBootstrapCheck] = useState(null)
  const [loadingOpsPanel, setLoadingOpsPanel] = useState(false)

  const apiFetch = (url, options = {}) => {
    const mergedHeaders = {
      ...(options.headers || {}),
    }
    if (adminApiKey.trim()) {
      mergedHeaders['X-API-Key'] = adminApiKey.trim()
    }
    return fetch(url, {
      ...options,
      headers: mergedHeaders,
    })
  }

  const loadNodes = async () => {
    setLoading(true)
    setError('')
    try {
      const res = await apiFetch('/api/v1/nodes')
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载节点失败')
      }
      setNodes(body.data || [])
    } catch (err) {
      setError(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadNodes()
    loadTasks()
    loadSubscription('json')
    loadDomains()
    loadIntegrationConfigs()
    loadIntegrationJobs()
    loadAuditLogs()
    loadOpsPanel()
  }, [])

  const loadTasks = async (status = taskStatusFilter) => {
    try {
      const query = status ? `?status=${encodeURIComponent(status)}` : ''
      const res = await apiFetch(`/api/v1/tasks${query}`)
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载任务失败')
      }
      setTasks(body.data || [])
    } catch (err) {
      setError(err.message || '加载任务失败')
    }
  }

  const loadSubscription = async (type = subscriptionType) => {
    setLoadingSubscription(true)
    setError('')
    try {
      let endpoint = '/api/v1/subscriptions/json'
      if (type === 'v2ray') {
        endpoint = '/api/v1/subscriptions/v2ray'
      } else if (type === 'clash') {
        endpoint = '/api/v1/subscriptions/clash'
      }
      const res = await apiFetch(endpoint)
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载订阅失败')
      }
      if (type === 'json') {
        setSubscriptionText(JSON.stringify(body.data || [], null, 2))
      } else if (type === 'v2ray') {
        setSubscriptionText(body.data?.base64 || '')
      } else {
        setSubscriptionText(body.data?.yaml || '')
      }
    } catch (err) {
      setError(err.message || '加载订阅失败')
      setSubscriptionText('')
    } finally {
      setLoadingSubscription(false)
    }
  }

  const loadDomains = async () => {
    try {
      const res = await apiFetch('/api/v1/domains')
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载域名失败')
      }
      setDomains(body.data || [])
    } catch (err) {
      setError(err.message || '加载域名失败')
    }
  }

  const loadIntegrationConfigs = async () => {
    try {
      const [cfRes, btRes] = await Promise.all([
        apiFetch('/api/v1/integrations/cloudflare/config'),
        apiFetch('/api/v1/integrations/bt/config'),
      ])
      const cfBody = await cfRes.json()
      const btBody = await btRes.json()
      if (cfBody.code === 0 && cfBody.data?.configured) {
        setCfZoneId(cfBody.data.zone_id || '')
      }
      if (btBody.code === 0 && btBody.data?.configured) {
        setBtPanelUrl(btBody.data.panel_url || '')
      }
    } catch {
      // 集成配置读取失败不阻断主流程
    }
  }

  const loadIntegrationJobs = async () => {
    try {
      const res = await apiFetch('/api/v1/integrations/jobs')
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载集成任务失败')
      }
      setIntegrationJobs(body.data || [])
    } catch (err) {
      setError(err.message || '加载集成任务失败')
    }
  }

  const loadAuditLogs = async () => {
    setLoadingAuditLogs(true)
    try {
      const res = await apiFetch('/api/v1/audit-logs')
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载审计日志失败')
      }
      setAuditLogs(body.data || [])
    } catch (err) {
      setError(err.message || '加载审计日志失败')
    } finally {
      setLoadingAuditLogs(false)
    }
  }

  const loadOpsPanel = async () => {
    setLoadingOpsPanel(true)
    try {
      const [mRes, bRes] = await Promise.all([
        apiFetch('/api/v1/metrics/summary'),
        apiFetch('/api/v1/ops/bootstrap-check'),
      ])
      const mBody = await mRes.json()
      const bBody = await bRes.json()
      if (mBody.code === 0) {
        setMetricsSummary(mBody.data || null)
      }
      if (bBody.code === 0) {
        setBootstrapCheck(bBody.data || null)
      }
      if (mBody.code !== 0 || bBody.code !== 0) {
        throw new Error(mBody.message || bBody.message || '加载运维总览失败')
      }
    } catch (err) {
      setError(err.message || '加载运维总览失败')
    } finally {
      setLoadingOpsPanel(false)
    }
  }

  const onSubmit = async (event) => {
    event.preventDefault()
    setSubmitting(true)
    setError('')
    try {
      const res = await apiFetch('/api/v1/nodes', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          name,
          region,
          tags,
          mode,
        }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '创建失败')
      }
      setName('')
      setRegion('')
      setTags('')
      await loadNodes()
    } catch (err) {
      setError(err.message || '提交失败')
    } finally {
      setSubmitting(false)
    }
  }

  const onPublish = async (nodeId) => {
    setPublishingNodeId(nodeId)
    setError('')
    try {
      const res = await apiFetch(`/api/v1/nodes/${nodeId}/configs/publish`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          protocol: publishProtocol,
          transport: publishTransport,
          enable_tls: publishTLS,
        }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '发布配置失败')
      }
      await loadTasks()
    } catch (err) {
      setError(err.message || '发布失败')
    } finally {
      setPublishingNodeId(null)
    }
  }

  const onCopyInstallCommand = async (nodeId) => {
    setInstallingNodeId(nodeId)
    setError('')
    try {
      const res = await apiFetch(`/api/v1/nodes/${nodeId}/install-command`)
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '获取安装命令失败')
      }
      const cmd = body.data?.install_command || ''
      if (!cmd) {
        throw new Error('安装命令为空')
      }
      await navigator.clipboard.writeText(cmd)
    } catch (err) {
      setError(err.message || '获取安装命令失败')
    } finally {
      setInstallingNodeId(null)
    }
  }

  const onRetryTask = async (taskId) => {
    setRetryingTaskId(taskId)
    setError('')
    try {
      const res = await apiFetch(`/api/v1/tasks/${taskId}/retry`, {
        method: 'POST',
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '重试失败')
      }
      await loadTasks()
    } catch (err) {
      setError(err.message || '重试失败')
    } finally {
      setRetryingTaskId(null)
    }
  }

  const onCopySubscription = async () => {
    try {
      await navigator.clipboard.writeText(subscriptionText)
    } catch (err) {
      setError('复制失败，请手动复制')
    }
  }

  const loadNodeDetail = async (nodeId) => {
    if (!nodeId) {
      setNodeDetail(null)
      return
    }
    setLoadingNodeDetail(true)
    setError('')
    try {
      const res = await apiFetch(`/api/v1/nodes/${nodeId}/detail`)
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '加载节点详情失败')
      }
      setNodeDetail(body.data)
    } catch (err) {
      setError(err.message || '加载节点详情失败')
      setNodeDetail(null)
    } finally {
      setLoadingNodeDetail(false)
    }
  }

  const onRetryNextTask = async () => {
    const taskId = nodeDetail?.next_queued_task?.task_id
    if (!taskId) return
    setRetryingNextTask(true)
    setError('')
    try {
      const res = await apiFetch(`/api/v1/tasks/${taskId}/retry`, {
        method: 'POST',
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '重试失败')
      }
      if (selectedNodeId) {
        await loadNodeDetail(Number(selectedNodeId))
      }
      await loadTasks()
    } catch (err) {
      setError(err.message || '重试失败')
    } finally {
      setRetryingNextTask(false)
    }
  }

  const onCreateDomain = async (event) => {
    event.preventDefault()
    setSubmittingDomain(true)
    setError('')
    try {
      const res = await apiFetch('/api/v1/domains', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '创建域名失败')
      }
      setDomain('')
      await loadDomains()
    } catch (err) {
      setError(err.message || '创建域名失败')
    } finally {
      setSubmittingDomain(false)
    }
  }

  const onBindDomain = async (event) => {
    event.preventDefault()
    setBindingDomain(true)
    setError('')
    try {
      const res = await apiFetch('/api/v1/domains/bind', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          domain: bindDomain,
          node_id: Number(bindNodeId),
          path: bindPath,
        }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '绑定失败')
      }
      setBindDomain('')
      setBindNodeId('')
      setBindPath('')
      await loadDomains()
    } catch (err) {
      setError(err.message || '绑定失败')
    } finally {
      setBindingDomain(false)
    }
  }

  const onSaveCloudflareConfig = async (event) => {
    event.preventDefault()
    setError('')
    setIntegrationResult('')
    try {
      const res = await apiFetch('/api/v1/integrations/cloudflare/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ api_token: cfToken, zone_id: cfZoneId }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '保存 Cloudflare 配置失败')
      }
      setIntegrationResult('Cloudflare 配置已保存')
      await loadIntegrationJobs()
    } catch (err) {
      setError(err.message || '保存 Cloudflare 配置失败')
    }
  }

  const onSaveBTConfig = async (event) => {
    event.preventDefault()
    setError('')
    setIntegrationResult('')
    try {
      const res = await apiFetch('/api/v1/integrations/bt/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ panel_url: btPanelUrl, panel_key: btPanelKey }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '保存宝塔配置失败')
      }
      setIntegrationResult('宝塔配置已保存')
      await loadIntegrationJobs()
    } catch (err) {
      setError(err.message || '保存宝塔配置失败')
    }
  }

  const onCloudflareSync = async () => {
    setError('')
    setIntegrationResult('')
    try {
      const res = await apiFetch('/api/v1/integrations/cloudflare/dns/sync', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          domain: integrationDomain,
          node_id: Number(integrationNodeId),
          proxied: true,
        }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || 'Cloudflare 同步失败')
      }
      setIntegrationResult(`Cloudflare DNS 同步成功，记录：${body.data.domain} -> ${body.data.content}（模式：${body.data.mode}）`)
      await loadIntegrationJobs()
    } catch (err) {
      setError(err.message || 'Cloudflare 同步失败')
    }
  }

  const onBTApply = async () => {
    setError('')
    setIntegrationResult('')
    try {
      const res = await apiFetch('/api/v1/integrations/bt/nginx/apply', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          node_id: Number(integrationNodeId),
          domain: integrationDomain,
          path: integrationPath,
          dry_run: btDryRun,
        }),
      })
      const body = await res.json()
      if (body.code !== 0) {
        throw new Error(body.message || '宝塔 Nginx 应用失败')
      }
      setIntegrationResult(`宝塔 Nginx 应用成功，状态：${body.data.status}（模式：${body.data.mode}）`)
      await loadIntegrationJobs()
    } catch (err) {
      setError(err.message || '宝塔 Nginx 应用失败')
    }
  }

  return (
    <main className="container">
      <h1>AutoNode 管理台（MVP）</h1>
      <p className="desc">当前实现：节点创建 + 节点列表（Go + SQLite + React）</p>
      <section className="card form">
        <h2>管理端 API Key（可选）</h2>
        <label>
          X-API-Key
          <input
            value={adminApiKey}
            onChange={(e) => setAdminApiKey(e.target.value)}
            placeholder="未设置则按无鉴权模式请求"
          />
        </label>
        <button type="button" onClick={loadOpsPanel} disabled={loadingOpsPanel}>
          {loadingOpsPanel ? '加载中...' : '刷新运维总览'}
        </button>
      </section>

      <section className="card">
        <div className="row">
          <h2>运维总览</h2>
        </div>
        <div className="history-grid">
          <div>
            <h3>运行指标</h3>
            <p className="desc-inline">24h 审计量：{metricsSummary?.audit_count_24h ?? '-'}</p>
            <p className="desc-inline">节点状态：{JSON.stringify(metricsSummary?.nodes_status || {})}</p>
            <p className="desc-inline">任务状态：{JSON.stringify(metricsSummary?.tasks_status || {})}</p>
            <p className="desc-inline">集成任务：{JSON.stringify(metricsSummary?.integration_jobs || {})}</p>
          </div>
          <div>
            <h3>上线前检查</h3>
            <p className="desc-inline">ready：{String(bootstrapCheck?.ready ?? false)}</p>
            <p className="desc-inline">CONTROL_PUBLIC_URL：{bootstrapCheck?.control_public_url || '-'}</p>
            <p className="desc-inline">INSTALL_NODE_SCRIPT_URL：{bootstrapCheck?.install_script_url || '-'}</p>
            <p className="desc-inline">ADMIN_API_KEY：{bootstrapCheck?.admin_api_key_set ? '已设置' : '未设置'}</p>
            {Array.isArray(bootstrapCheck?.warnings) && bootstrapCheck.warnings.length > 0 && (
              <ul>
                {bootstrapCheck.warnings.map((w, idx) => (
                  <li key={idx}>{w}</li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </section>

      <form className="card form" onSubmit={onSubmit}>
        <h2>新增节点</h2>
        <label>
          节点名称
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如 hk-01"
            required
          />
        </label>
        <label>
          地区（可选）
          <input
            value={region}
            onChange={(e) => setRegion(e.target.value)}
            placeholder="例如 hk / sg / us"
          />
        </label>
        <label>
          标签（可选，逗号分隔）
          <input
            value={tags}
            onChange={(e) => setTags(e.target.value)}
            placeholder="例如 vip,streaming"
          />
        </label>
        <label>
          反代模式
          <select value={mode} onChange={(e) => setMode(e.target.value)}>
            <option value="snippet">snippet（配置片段）</option>
            <option value="bt_api">bt_api（宝塔 API）</option>
          </select>
        </label>
        <button type="submit" disabled={submitting}>
          {submitting ? '提交中...' : '创建节点'}
        </button>
      </form>

      <section className="card">
        <div className="row">
          <h2>节点列表</h2>
          <button type="button" onClick={loadNodes} disabled={loading}>
            {loading ? '刷新中...' : '刷新'}
          </button>
        </div>
        {error && <p className="error">{error}</p>}
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>名称</th>
              <th>地区</th>
              <th>标签</th>
              <th>模式</th>
              <th>状态</th>
              <th>IP</th>
              <th>延迟(ms)</th>
              <th>最近心跳</th>
              <th>发布配置</th>
              <th>安装命令</th>
              <th>详情</th>
              <th>Token</th>
              <th>创建时间</th>
            </tr>
          </thead>
          <tbody>
            {nodes.length === 0 && (
              <tr>
                <td colSpan="14" className="empty">
                  暂无节点
                </td>
              </tr>
            )}
            {nodes.map((n) => (
              <tr key={n.id}>
                <td>{n.id}</td>
                <td>{n.name}</td>
                <td>{n.region || '-'}</td>
                <td>{n.tags || '-'}</td>
                <td>{n.mode}</td>
                <td>{n.status}</td>
                <td>{n.ip || '-'}</td>
                <td>{typeof n.latency_ms === 'number' ? n.latency_ms : '-'}</td>
                <td>{n.last_heartbeat_at || '-'}</td>
                <td>
                  <button
                    type="button"
                    className="small-btn"
                    onClick={() => onCopyInstallCommand(n.id)}
                    disabled={installingNodeId === n.id}
                  >
                    {installingNodeId === n.id ? '生成中...' : '复制命令'}
                  </button>
                </td>
                <td>
                  <button
                    type="button"
                    className="small-btn"
                    onClick={() => onPublish(n.id)}
                    disabled={publishingNodeId === n.id}
                  >
                    {publishingNodeId === n.id ? '发布中...' : '发布'}
                  </button>
                </td>
                <td>
                  <button
                    type="button"
                    className="small-btn"
                    onClick={() => {
                      setSelectedNodeId(String(n.id))
                      loadNodeDetail(n.id)
                    }}
                  >
                    查看
                  </button>
                </td>
                <td className="token">{n.token}</td>
                <td>{n.created_at}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="card">
        <div className="row">
          <h2>操作审计日志</h2>
          <button type="button" onClick={loadAuditLogs} disabled={loadingAuditLogs}>
            {loadingAuditLogs ? '刷新中...' : '刷新'}
          </button>
        </div>
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>operation_id</th>
              <th>action</th>
              <th>target</th>
              <th>node_id</th>
              <th>status</th>
              <th>message</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            {auditLogs.length === 0 && (
              <tr>
                <td colSpan="8" className="empty">
                  暂无审计日志
                </td>
              </tr>
            )}
            {auditLogs.map((l) => (
              <tr key={l.id}>
                <td>{l.id}</td>
                <td>{l.operation_id}</td>
                <td>{l.action}</td>
                <td>
                  {l.target_type}:{l.target_id}
                </td>
                <td>{l.node_id}</td>
                <td>{l.status}</td>
                <td className="error-msg">{l.message}</td>
                <td>{l.created_at}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="card">
        <div className="row">
          <h2>集成配置（Cloudflare / 宝塔）</h2>
        </div>
        <div className="history-grid">
          <form className="form" onSubmit={onSaveCloudflareConfig}>
            <h3>Cloudflare</h3>
            <label>
              API Token
              <input value={cfToken} onChange={(e) => setCfToken(e.target.value)} placeholder="cf-token" required />
            </label>
            <label>
              Zone ID
              <input value={cfZoneId} onChange={(e) => setCfZoneId(e.target.value)} placeholder="zone-id" required />
            </label>
            <button type="submit">保存 Cloudflare 配置</button>
          </form>
          <form className="form" onSubmit={onSaveBTConfig}>
            <h3>宝塔</h3>
            <label>
              Panel URL
              <input value={btPanelUrl} onChange={(e) => setBtPanelUrl(e.target.value)} placeholder="https://bt.example.com" required />
            </label>
            <label>
              Panel Key
              <input value={btPanelKey} onChange={(e) => setBtPanelKey(e.target.value)} placeholder="bt-key" required />
            </label>
            <button type="submit">保存宝塔配置</button>
          </form>
        </div>
        <div className="history-grid">
          <form className="form" onSubmit={(e) => e.preventDefault()}>
            <h3>执行模拟</h3>
            <label>
              域名
              <input value={integrationDomain} onChange={(e) => setIntegrationDomain(e.target.value)} placeholder="demo.example.com" required />
            </label>
            <label>
              节点ID
              <input value={integrationNodeId} onChange={(e) => setIntegrationNodeId(e.target.value)} placeholder="1" required />
            </label>
            <label>
              路径（宝塔）
              <input value={integrationPath} onChange={(e) => setIntegrationPath(e.target.value)} placeholder="/demo" />
            </label>
            <label>
              宝塔 dry_run
              <select value={btDryRun ? '1' : '0'} onChange={(e) => setBtDryRun(e.target.value === '1')}>
                <option value="1">是（仅验证）</option>
                <option value="0">否（允许真实应用）</option>
              </select>
            </label>
            <div className="row-actions">
              <button type="button" onClick={onCloudflareSync}>执行 Cloudflare DNS</button>
              <button type="button" onClick={onBTApply}>执行宝塔应用</button>
            </div>
          </form>
        </div>
        {integrationResult && <p className="desc-inline">{integrationResult}</p>}
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>Provider</th>
              <th>Action</th>
              <th>Status</th>
              <th>Message</th>
              <th>时间</th>
            </tr>
          </thead>
          <tbody>
            {integrationJobs.length === 0 && (
              <tr>
                <td colSpan="6" className="empty">
                  暂无集成任务
                </td>
              </tr>
            )}
            {integrationJobs.map((j) => (
              <tr key={j.id}>
                <td>{j.id}</td>
                <td>{j.provider}</td>
                <td>{j.action}</td>
                <td>{j.status}</td>
                <td className="error-msg">{j.message}</td>
                <td>{j.created_at}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="card">
        <div className="row">
          <h2>域名管理</h2>
          <button type="button" onClick={loadDomains}>
            刷新
          </button>
        </div>
        <div className="history-grid">
          <form className="form" onSubmit={onCreateDomain}>
            <h3>新增域名</h3>
            <label>
              域名
              <input value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="example.com" required />
            </label>
            <button type="submit" disabled={submittingDomain}>
              {submittingDomain ? '提交中...' : '创建域名'}
            </button>
          </form>
          <form className="form" onSubmit={onBindDomain}>
            <h3>绑定节点</h3>
            <label>
              域名
              <input value={bindDomain} onChange={(e) => setBindDomain(e.target.value)} placeholder="example.com" required />
            </label>
            <label>
              节点ID
              <input value={bindNodeId} onChange={(e) => setBindNodeId(e.target.value)} placeholder="1" required />
            </label>
            <label>
              路径（可选）
              <input value={bindPath} onChange={(e) => setBindPath(e.target.value)} placeholder="/node-1" />
            </label>
            <button type="submit" disabled={bindingDomain}>
              {bindingDomain ? '处理中...' : '绑定域名'}
            </button>
          </form>
        </div>
        <table>
          <thead>
            <tr>
              <th>ID</th>
              <th>域名</th>
              <th>节点</th>
              <th>路径</th>
              <th>状态</th>
              <th>创建时间</th>
            </tr>
          </thead>
          <tbody>
            {domains.length === 0 && (
              <tr>
                <td colSpan="6" className="empty">
                  暂无域名
                </td>
              </tr>
            )}
            {domains.map((d) => (
              <tr key={d.id}>
                <td>{d.id}</td>
                <td>{d.domain}</td>
                <td>
                  {d.node_name ? `${d.node_name}（${d.node_id}）` : '-'}
                </td>
                <td>{d.path || '-'}</td>
                <td>{d.status}</td>
                <td>{d.created_at}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="card form">
        <h2>发布参数（全局）</h2>
        <div className="grid-3">
          <label>
            协议
            <select value={publishProtocol} onChange={(e) => setPublishProtocol(e.target.value)}>
              <option value="vless">vless</option>
              <option value="vmess">vmess</option>
              <option value="trojan">trojan</option>
              <option value="ss">ss</option>
            </select>
          </label>
          <label>
            传输
            <select value={publishTransport} onChange={(e) => setPublishTransport(e.target.value)}>
              <option value="ws">ws</option>
              <option value="tcp">tcp</option>
              <option value="grpc">grpc</option>
              <option value="reality">reality</option>
            </select>
          </label>
          <label>
            TLS
            <select
              value={publishTLS ? 'true' : 'false'}
              onChange={(e) => setPublishTLS(e.target.value === 'true')}
            >
              <option value="false">关闭</option>
              <option value="true">开启</option>
            </select>
          </label>
        </div>
      </section>

      <section className="card">
        <div className="row">
          <h2>下发任务</h2>
          <button type="button" onClick={() => loadTasks()}>
            刷新
          </button>
        </div>
        <div className="row">
          <label className="inline-filter">
            状态筛选
            <select
              value={taskStatusFilter}
              onChange={(e) => {
                const val = e.target.value
                setTaskStatusFilter(val)
                loadTasks(val)
              }}
            >
              <option value="">全部</option>
              <option value="queued">queued</option>
              <option value="running">running</option>
              <option value="success">success</option>
              <option value="failed">failed</option>
              <option value="failed_final">failed_final</option>
            </select>
          </label>
        </div>
        <table>
          <thead>
            <tr>
              <th>任务ID</th>
              <th>节点</th>
              <th>配置版本</th>
              <th>状态</th>
              <th>重试</th>
              <th>错误信息</th>
              <th>操作</th>
              <th>创建时间</th>
            </tr>
          </thead>
          <tbody>
            {tasks.length === 0 && (
              <tr>
                <td colSpan="8" className="empty">
                  暂无任务
                </td>
              </tr>
            )}
            {tasks.map((t) => (
              <tr key={t.id}>
                <td>{t.id}</td>
                <td>
                  {t.node_name}（{t.node_id}）
                </td>
                <td>{t.config_version_id}</td>
                <td>{t.status}</td>
                <td>
                  {t.attempt}/{t.max_attempt}
                </td>
                <td className="error-msg">{t.error_message || '-'}</td>
                <td>
                  {(t.status === 'failed' || t.status === 'failed_final') && (
                    <button
                      type="button"
                      className="small-btn"
                      onClick={() => onRetryTask(t.id)}
                      disabled={retryingTaskId === t.id}
                    >
                      {retryingTaskId === t.id ? '重试中...' : '重试'}
                    </button>
                  )}
                </td>
                <td>{t.created_at}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="card">
        <div className="row">
          <h2>节点详情与历史</h2>
          <div className="row-actions">
            <select
              value={selectedNodeId}
              onChange={(e) => {
                const val = e.target.value
                setSelectedNodeId(val)
                if (val) {
                  loadNodeDetail(Number(val))
                } else {
                  setNodeDetail(null)
                }
              }}
            >
              <option value="">请选择节点</option>
              {nodes.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.name}（{n.id}）
                </option>
              ))}
            </select>
            <button
              type="button"
              onClick={() => selectedNodeId && loadNodeDetail(Number(selectedNodeId))}
              disabled={!selectedNodeId || loadingNodeDetail}
            >
              {loadingNodeDetail ? '加载中...' : '刷新详情'}
            </button>
          </div>
        </div>
        {!selectedNodeId && <p className="empty">请选择节点后查看配置与任务历史</p>}
        {nodeDetail && (
          <>
            <p className="desc-inline">
              节点状态：{nodeDetail.node.status}，IP：{nodeDetail.node.ip || '-'}，最近心跳：
              {nodeDetail.node.last_heartbeat_at || '-'}
            </p>
            <p className="desc-inline">
              地区：{nodeDetail.node.region || '-'}，标签：{nodeDetail.node.tags || '-'}
            </p>
            <p className="desc-inline">
              下一待执行任务：
              {nodeDetail.next_queued_task?.has_next
                ? `任务 ${nodeDetail.next_queued_task.task_id}（配置 ${nodeDetail.next_queued_task.config_version_id}）`
                : '无'}
            </p>
            {nodeDetail.next_queued_task?.has_next && (
              <button type="button" className="small-btn" onClick={onRetryNextTask} disabled={retryingNextTask}>
                {retryingNextTask ? '处理中...' : '重试下一任务'}
              </button>
            )}
            <div className="history-grid">
              <div>
                <h3>配置历史</h3>
                <table>
                  <thead>
                    <tr>
                      <th>ID</th>
                      <th>协议</th>
                      <th>传输</th>
                      <th>状态</th>
                      <th>时间</th>
                    </tr>
                  </thead>
                  <tbody>
                    {nodeDetail.configs.length === 0 && (
                      <tr>
                        <td colSpan="5" className="empty">
                          暂无配置
                        </td>
                      </tr>
                    )}
                    {nodeDetail.configs.map((c) => (
                      <tr key={c.id}>
                        <td>{c.id}</td>
                        <td>{c.protocol}</td>
                        <td>{c.transport}</td>
                        <td>{c.status}</td>
                        <td>{c.created_at}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div>
                <h3>任务历史</h3>
                <table>
                  <thead>
                    <tr>
                      <th>ID</th>
                      <th>配置ID</th>
                      <th>状态</th>
                      <th>重试</th>
                      <th>更新时间</th>
                    </tr>
                  </thead>
                  <tbody>
                    {nodeDetail.tasks.length === 0 && (
                      <tr>
                        <td colSpan="5" className="empty">
                          暂无任务
                        </td>
                      </tr>
                    )}
                    {nodeDetail.tasks.map((t) => (
                      <tr key={t.id}>
                        <td>{t.id}</td>
                        <td>{t.config_version_id}</td>
                        <td>{t.status}</td>
                        <td>
                          {t.attempt}/{t.max_attempt}
                        </td>
                        <td>{t.updated_at}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </>
        )}
      </section>

      <section className="card">
        <div className="row">
          <h2>订阅输出</h2>
          <div className="row-actions">
            <select
              value={subscriptionType}
              onChange={(e) => {
                const val = e.target.value
                setSubscriptionType(val)
                loadSubscription(val)
              }}
            >
              <option value="json">JSON</option>
              <option value="v2ray">V2Ray Base64</option>
              <option value="clash">Clash YAML</option>
            </select>
            <button type="button" onClick={() => loadSubscription()} disabled={loadingSubscription}>
              {loadingSubscription ? '加载中...' : '刷新'}
            </button>
            <button type="button" onClick={onCopySubscription} disabled={!subscriptionText}>
              复制
            </button>
          </div>
        </div>
        <pre className="subscription-box">{subscriptionText || '暂无订阅内容'}</pre>
      </section>
    </main>
  )
}

export default App
