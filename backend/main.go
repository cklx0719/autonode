package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type server struct {
	db          *sql.DB
	adminAPIKey string
}

type response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

type node struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Region          string `json:"region"`
	Tags            string `json:"tags"`
	Mode            string `json:"mode"`
	Token           string `json:"token"`
	Status          string `json:"status"`
	IP              string `json:"ip"`
	LatencyMS       int    `json:"latency_ms"`
	LastHeartbeatAt string `json:"last_heartbeat_at"`
	CreatedAt       string `json:"created_at"`
}

type task struct {
	ID              int64  `json:"id"`
	NodeID          int64  `json:"node_id"`
	NodeName        string `json:"node_name"`
	ConfigVersionID int64  `json:"config_version_id"`
	Status          string `json:"status"`
	Attempt         int    `json:"attempt"`
	MaxAttempt      int    `json:"max_attempt"`
	ErrorMessage    string `json:"error_message"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

type latestConfig struct {
	ConfigVersionID int64  `json:"config_version_id"`
	Protocol        string `json:"protocol"`
	Transport       string `json:"transport"`
	EnableTLS       bool   `json:"enable_tls"`
	Signature       string `json:"signature"`
	Status          string `json:"status"`
	CreatedAt       string `json:"created_at"`
}

type domainBinding struct {
	ID        int64  `json:"id"`
	Domain    string `json:"domain"`
	NodeID    int64  `json:"node_id"`
	NodeName  string `json:"node_name"`
	Path      string `json:"path"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type integrationJob struct {
	ID        int64  `json:"id"`
	Provider  string `json:"provider"`
	Action    string `json:"action"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

type auditLog struct {
	ID          int64  `json:"id"`
	OperationID string `json:"operation_id"`
	Action      string `json:"action"`
	TargetType  string `json:"target_type"`
	TargetID    int64  `json:"target_id"`
	NodeID      int64  `json:"node_id"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	CreatedAt   string `json:"created_at"`
}

type metricsSummary struct {
	NodesStatus      map[string]int `json:"nodes_status"`
	TasksStatus      map[string]int `json:"tasks_status"`
	IntegrationJobs  map[string]int `json:"integration_jobs"`
	AuditCount24h    int            `json:"audit_count_24h"`
}

func main() {
	db, err := initDB()
	if err != nil {
		log.Fatalf("init db failed: %v", err)
	}
	defer db.Close()

	s := &server{
		db:          db,
		adminAPIKey: strings.TrimSpace(os.Getenv("ADMIN_API_KEY")),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	mux.HandleFunc("/api/v1/nodes/", s.handleNodeSubroutes)
	mux.HandleFunc("/api/v1/tasks", s.handleTasks)
	mux.HandleFunc("/api/v1/tasks/", s.handleTaskSubroutes)
	mux.HandleFunc("/api/v1/domains", s.handleDomains)
	mux.HandleFunc("/api/v1/domains/bind", s.handleBindDomain)
	mux.HandleFunc("/api/v1/audit-logs", s.handleAuditLogs)
	mux.HandleFunc("/api/v1/metrics/summary", s.handleMetricsSummary)
	mux.HandleFunc("/api/v1/ops/bootstrap-check", s.handleBootstrapCheck)
	mux.HandleFunc("/api/v1/integrations/cloudflare/config", s.handleCloudflareConfig)
	mux.HandleFunc("/api/v1/integrations/cloudflare/dns/sync", s.handleCloudflareDNSSync)
	mux.HandleFunc("/api/v1/integrations/bt/config", s.handleBTConfig)
	mux.HandleFunc("/api/v1/integrations/bt/nginx/apply", s.handleBTNginxApply)
	mux.HandleFunc("/api/v1/integrations/jobs", s.handleIntegrationJobs)
	mux.HandleFunc("/api/v1/subscriptions/json", s.handleSubscriptionJSON)
	mux.HandleFunc("/api/v1/subscriptions/v2ray", s.handleSubscriptionV2Ray)
	mux.HandleFunc("/api/v1/subscriptions/clash", s.handleSubscriptionClash)
	mux.HandleFunc("/api/v1/agent/register", s.handleAgentRegister)
	mux.HandleFunc("/api/v1/agent/heartbeat", s.handleAgentHeartbeat)
	mux.HandleFunc("/api/v1/agent/configs/latest", s.handleAgentLatestConfig)
	mux.HandleFunc("/api/v1/agent/tasks/", s.handleAgentTaskSubroutes)

	go s.startTaskScheduler()

	addr := ":8080"
	certFile := strings.TrimSpace(os.Getenv("SERVER_TLS_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("SERVER_TLS_KEY_FILE"))
	if certFile != "" && keyFile != "" {
		log.Printf("backend listening on %s with tls", addr)
		if err := http.ListenAndServeTLS(addr, certFile, keyFile, corsMiddleware(mux)); err != nil {
			log.Fatalf("server exit: %v", err)
		}
		return
	}
	log.Printf("backend listening on %s", addr)
	if err := http.ListenAndServe(addr, corsMiddleware(mux)); err != nil {
		log.Fatalf("server exit: %v", err)
	}
}

func initDB() (*sql.DB, error) {
	if err := os.MkdirAll("data", 0o755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join("data", "autonode.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	schema := `
CREATE TABLE IF NOT EXISTS nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  region TEXT NOT NULL DEFAULT '',
  tags TEXT NOT NULL DEFAULT '',
  mode TEXT NOT NULL,
  token TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'online',
  ip TEXT NOT NULL DEFAULT '',
  latency_ms INTEGER NOT NULL DEFAULT 0,
  last_heartbeat_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS config_versions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL,
  protocol TEXT NOT NULL,
  transport TEXT NOT NULL,
  enable_tls INTEGER NOT NULL DEFAULT 0,
  signature TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'issued',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS dispatch_tasks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL,
  config_version_id INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'queued',
  attempt INTEGER NOT NULL DEFAULT 0,
  max_attempt INTEGER NOT NULL DEFAULT 3,
  error_message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS domains (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  domain TEXT NOT NULL UNIQUE,
  node_id INTEGER NOT NULL DEFAULT 0,
  path TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unbound',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS integration_configs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL UNIQUE,
  api_token TEXT NOT NULL DEFAULT '',
  zone_id TEXT NOT NULL DEFAULT '',
  panel_url TEXT NOT NULL DEFAULT '',
  panel_key TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS integration_jobs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  action TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'ok',
  message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  operation_id TEXT NOT NULL,
  action TEXT NOT NULL,
  target_type TEXT NOT NULL,
  target_id INTEGER NOT NULL DEFAULT 0,
  node_id INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'ok',
  message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
`
	if _, err = db.Exec(schema); err != nil {
		return nil, err
	}
	if err = ensureColumn(db, "config_versions", "signature", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if err = ensureColumn(db, "dispatch_tasks", "updated_at", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if err = ensureColumn(db, "nodes", "latency_ms", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	if err = ensureColumn(db, "nodes", "region", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if err = ensureColumn(db, "nodes", "tags", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if _, err = db.Exec(`UPDATE dispatch_tasks SET updated_at = created_at WHERE updated_at = ''`); err != nil {
		return nil, err
	}

	return db, nil
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]string{
			"status": "up",
		},
	})
}

func (s *server) handleNodes(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListNodes(w)
	case http.MethodPost:
		s.handleCreateNode(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
	}
}

func (s *server) handleNodeSubroutes(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 5 {
		writeJSON(w, http.StatusNotFound, response{Code: 1002, Message: "not found", Data: nil})
		return
	}
	if parts[0] != "api" || parts[1] != "v1" || parts[2] != "nodes" {
		writeJSON(w, http.StatusNotFound, response{Code: 1002, Message: "not found", Data: nil})
		return
	}
	nodeID, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid node id", Data: nil})
		return
	}
	if len(parts) == 5 && parts[4] == "detail" {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
			return
		}
		s.handleNodeDetail(w, nodeID)
		return
	}
	if len(parts) == 5 && parts[4] == "install-command" {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
			return
		}
		s.handleNodeInstallCommand(w, r, nodeID)
		return
	}
	if len(parts) == 6 && parts[4] == "configs" && parts[5] == "publish" {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
			return
		}
		s.handlePublishConfig(w, r, nodeID)
		return
	}
	writeJSON(w, http.StatusNotFound, response{Code: 1002, Message: "not found", Data: nil})
}

func (s *server) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	actionFilter := strings.TrimSpace(r.URL.Query().Get("action"))
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	targetTypeFilter := strings.TrimSpace(r.URL.Query().Get("target_type"))
	nodeIDFilter := int64(0)
	if nodeRaw := strings.TrimSpace(r.URL.Query().Get("node_id")); nodeRaw != "" {
		parsed, err := strconv.ParseInt(nodeRaw, 10, 64)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid node_id", Data: nil})
			return
		}
		nodeIDFilter = parsed
	}
	rows, err := s.db.Query(`
SELECT id, operation_id, action, target_type, target_id, node_id, status, message, created_at
FROM audit_logs
WHERE (? = '' OR action = ?)
  AND (? = '' OR status = ?)
  AND (? = '' OR target_type = ?)
  AND (? = 0 OR node_id = ?)
ORDER BY id DESC
LIMIT 200
`, actionFilter, actionFilter, statusFilter, statusFilter, targetTypeFilter, targetTypeFilter, nodeIDFilter, nodeIDFilter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()
	items := make([]auditLog, 0)
	for rows.Next() {
		var it auditLog
		if err := rows.Scan(&it.ID, &it.OperationID, &it.Action, &it.TargetType, &it.TargetID, &it.NodeID, &it.Status, &it.Message, &it.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		items = append(items, it)
	}
	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: items})
}

func (s *server) handleMetricsSummary(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	buildCountMap := func(query string) (map[string]int, error) {
		rows, err := s.db.Query(query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		m := map[string]int{}
		for rows.Next() {
			var k string
			var c int
			if err := rows.Scan(&k, &c); err != nil {
				return nil, err
			}
			m[k] = c
		}
		return m, nil
	}
	nodesStatus, err := buildCountMap(`SELECT status, COUNT(1) FROM nodes GROUP BY status`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	tasksStatus, err := buildCountMap(`SELECT status, COUNT(1) FROM dispatch_tasks GROUP BY status`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	integrationJobs, err := buildCountMap(`SELECT status, COUNT(1) FROM integration_jobs GROUP BY status`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour).Format(time.RFC3339)
	var auditCount24h int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM audit_logs WHERE created_at >= ?`, cutoff).Scan(&auditCount24h); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: metricsSummary{
			NodesStatus:     nodesStatus,
			TasksStatus:     tasksStatus,
			IntegrationJobs: integrationJobs,
			AuditCount24h:   auditCount24h,
		},
	})
}

func (s *server) handleBootstrapCheck(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	controlURL := strings.TrimSpace(os.Getenv("CONTROL_PUBLIC_URL"))
	scriptURL := strings.TrimSpace(os.Getenv("INSTALL_NODE_SCRIPT_URL"))
	adminKey := strings.TrimSpace(os.Getenv("ADMIN_API_KEY"))
	mockCF := isMockEnabled("MOCK_CLOUDFLARE", true)
	mockBT := isMockEnabled("MOCK_BT", true)
	warnings := make([]string, 0)
	if controlURL == "" {
		warnings = append(warnings, "CONTROL_PUBLIC_URL 未设置，生成安装命令将回退到请求 Host")
	}
	if scriptURL == "" {
		warnings = append(warnings, "INSTALL_NODE_SCRIPT_URL 未设置，无法生成节点一键安装命令")
	}
	if adminKey == "" {
		warnings = append(warnings, "ADMIN_API_KEY 未设置，管理接口未启用鉴权")
	}
	if mockCF {
		warnings = append(warnings, "MOCK_CLOUDFLARE 当前为 mock 模式")
	}
	if mockBT {
		warnings = append(warnings, "MOCK_BT 当前为 mock 模式")
	}
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"ready":              len(warnings) == 0,
			"control_public_url": controlURL,
			"install_script_url": scriptURL,
			"admin_api_key_set":  adminKey != "",
			"mock_cloudflare":    mockCF,
			"mock_bt":            mockBT,
			"warnings":           warnings,
		},
	})
}

func (s *server) handleNodeInstallCommand(w http.ResponseWriter, r *http.Request, nodeID int64) {
	var nodeExists int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM nodes WHERE id = ?`, nodeID).Scan(&nodeExists); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if nodeExists == 0 {
		writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
		return
	}
	controlURL := strings.TrimSpace(os.Getenv("CONTROL_PUBLIC_URL"))
	if controlURL == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		controlURL = scheme + "://" + r.Host
	}
	controlURL = strings.TrimRight(controlURL, "/")
	scriptURL := strings.TrimSpace(os.Getenv("INSTALL_NODE_SCRIPT_URL"))
	if scriptURL == "" {
		writeJSON(w, http.StatusBadRequest, response{
			Code:    1002,
			Message: "INSTALL_NODE_SCRIPT_URL is required for install command",
			Data: map[string]string{
				"hint": "set INSTALL_NODE_SCRIPT_URL env, e.g. https://your-domain/install_node.sh",
			},
		})
		return
	}
	cmd := "curl -fsSL " + scriptURL + " | bash -s -- " + controlURL
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"node_id":          nodeID,
			"control_url":      controlURL,
			"install_script":   scriptURL,
			"install_command":  cmd,
			"requires_env_set": false,
		},
	})
}

func (s *server) handleTasks(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	rows, err := s.db.Query(`
SELECT t.id, t.node_id, n.name, t.config_version_id, t.status, t.attempt, t.max_attempt, t.error_message, t.created_at
     , t.updated_at
FROM dispatch_tasks t
JOIN nodes n ON n.id = t.node_id
WHERE (? = '' OR t.status = ?)
ORDER BY t.id DESC
LIMIT 50
`, statusFilter, statusFilter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()

	tasks := make([]task, 0)
	for rows.Next() {
		var t task
		if err := rows.Scan(&t.ID, &t.NodeID, &t.NodeName, &t.ConfigVersionID, &t.Status, &t.Attempt, &t.MaxAttempt, &t.ErrorMessage, &t.CreatedAt, &t.UpdatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		tasks = append(tasks, t)
	}
	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: tasks})
}

func (s *server) handleTaskSubroutes(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 5 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "tasks" || parts[4] != "retry" {
		writeJSON(w, http.StatusNotFound, response{Code: 1002, Message: "not found", Data: nil})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	taskID, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid task id", Data: nil})
		return
	}
	s.handleRetryTask(w, taskID)
}

func (s *server) handleDomains(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListDomains(w)
	case http.MethodPost:
		s.handleCreateDomain(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
	}
}

func (s *server) handleCreateDomain(w http.ResponseWriter, r *http.Request) {
	operationID := newOperationID()
	var req struct {
		Domain string `json:"domain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeAuditLog(operationID, "create_domain", "domain", 0, 0, "error", "invalid json body")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Domain = strings.TrimSpace(strings.ToLower(req.Domain))
	if req.Domain == "" {
		s.writeAuditLog(operationID, "create_domain", "domain", 0, 0, "error", "domain is required")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "domain is required", Data: nil})
		return
	}
	now := time.Now().Format(time.RFC3339)
	res, err := s.db.Exec(`
INSERT INTO domains(domain, node_id, path, status, created_at)
VALUES(?, 0, '', 'unbound', ?)
`, req.Domain, now)
	if err != nil {
		s.writeAuditLog(operationID, "create_domain", "domain", 0, 0, "error", err.Error())
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "domain already exists or invalid", Data: nil})
		return
	}
	domainID, _ := res.LastInsertId()
	s.writeAuditLog(operationID, "create_domain", "domain", domainID, 0, "ok", "domain created")
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"id":           domainID,
			"domain":       req.Domain,
			"status":       "unbound",
			"operation_id": operationID,
		},
	})
}

func (s *server) handleListDomains(w http.ResponseWriter) {
	rows, err := s.db.Query(`
SELECT d.id, d.domain, d.node_id, COALESCE(n.name, ''), d.path, d.status, d.created_at
FROM domains d
LEFT JOIN nodes n ON n.id = d.node_id
ORDER BY d.id DESC
LIMIT 100
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()
	items := make([]domainBinding, 0)
	for rows.Next() {
		var it domainBinding
		if err := rows.Scan(&it.ID, &it.Domain, &it.NodeID, &it.NodeName, &it.Path, &it.Status, &it.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		items = append(items, it)
	}
	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: items})
}

func (s *server) handleBindDomain(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	operationID := newOperationID()
	var req struct {
		Domain string `json:"domain"`
		NodeID int64  `json:"node_id"`
		Path   string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", "invalid json body")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Domain = strings.TrimSpace(strings.ToLower(req.Domain))
	req.Path = strings.TrimSpace(req.Path)
	if req.Domain == "" || req.NodeID <= 0 {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", "domain and node_id are required")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "domain and node_id are required", Data: nil})
		return
	}
	if req.Path == "" {
		req.Path = fmt.Sprintf("/node-%d", req.NodeID)
	}
	if !strings.HasPrefix(req.Path, "/") {
		req.Path = "/" + req.Path
	}
	var conflictCount int
	if err := s.db.QueryRow(`
SELECT COUNT(1)
FROM domains
WHERE path = ? AND status = 'bound' AND domain <> ?
`, req.Path, req.Domain).Scan(&conflictCount); err != nil {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if conflictCount > 0 {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", "path conflict")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "path conflict: already bound by another domain", Data: nil})
		return
	}
	var nodeExists int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM nodes WHERE id = ?`, req.NodeID).Scan(&nodeExists); err != nil {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if nodeExists == 0 {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", "node not found")
		writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
		return
	}
	res, err := s.db.Exec(`
UPDATE domains
SET node_id = ?, path = ?, status = 'bound'
WHERE domain = ?
`, req.NodeID, req.Path, req.Domain)
	if err != nil {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "error", "domain not found")
		writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "domain not found", Data: nil})
		return
	}
	s.writeAuditLog(operationID, "bind_domain", "domain", 0, req.NodeID, "ok", req.Domain+" -> "+req.Path)
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"domain":       req.Domain,
			"node_id":      req.NodeID,
			"path":         req.Path,
			"status":       "bound",
			"operation_id": operationID,
		},
	})
}

func (s *server) handleCloudflareConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetIntegrationConfig(w, "cloudflare")
	case http.MethodPost:
		var req struct {
			APIToken string `json:"api_token"`
			ZoneID   string `json:"zone_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
			return
		}
		req.APIToken = strings.TrimSpace(req.APIToken)
		req.ZoneID = strings.TrimSpace(req.ZoneID)
		if req.APIToken == "" || req.ZoneID == "" {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "api_token and zone_id are required", Data: nil})
			return
		}
		if err := s.upsertIntegrationConfig("cloudflare", req.APIToken, req.ZoneID, "", ""); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: map[string]string{"provider": "cloudflare", "status": "saved"}})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
	}
}

func (s *server) handleCloudflareDNSSync(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	var req struct {
		Domain  string `json:"domain"`
		NodeID  int64  `json:"node_id"`
		Proxied bool   `json:"proxied"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Domain = strings.TrimSpace(strings.ToLower(req.Domain))
	if req.Domain == "" || req.NodeID <= 0 {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "domain and node_id are required", Data: nil})
		return
	}
	var nodeIP string
	if err := s.db.QueryRow(`SELECT ip FROM nodes WHERE id = ?`, req.NodeID).Scan(&nodeIP); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if nodeIP == "" {
		nodeIP = "0.0.0.0"
	}
	apiToken, zoneID, _, _, _, cfgErr := s.getIntegrationConfigRaw("cloudflare")
	if cfgErr != nil {
		if errors.Is(cfgErr, sql.ErrNoRows) {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "cloudflare config not found", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: cfgErr.Error(), Data: nil})
		return
	}
	operationID := newOperationID()
	mode := "mock"
	jobStatus := "ok"
	jobMessage := fmt.Sprintf("mock sync domain=%s ip=%s proxied=%t", req.Domain, nodeIP, req.Proxied)
	if !isMockEnabled("MOCK_CLOUDFLARE", true) {
		mode = "real"
		if err := callCloudflareDNS(apiToken, zoneID, req.Domain, nodeIP, req.Proxied); err != nil {
			jobStatus = "error"
			jobMessage = err.Error()
			s.recordIntegrationJob("cloudflare", "dns_sync", jobStatus, jobMessage)
			s.writeAuditLog(operationID, "cloudflare_dns_sync", "domain", 0, req.NodeID, "error", jobMessage)
			writeJSON(w, http.StatusBadGateway, response{Code: 3001, Message: "cloudflare sync failed: " + err.Error(), Data: nil})
			return
		}
		jobMessage = fmt.Sprintf("real sync domain=%s ip=%s proxied=%t", req.Domain, nodeIP, req.Proxied)
	}
	s.recordIntegrationJob("cloudflare", "dns_sync", jobStatus, jobMessage)
	s.writeAuditLog(operationID, "cloudflare_dns_sync", "domain", 0, req.NodeID, "ok", req.Domain+" -> "+nodeIP)
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"operation_id": operationID,
			"provider":     "cloudflare",
			"domain":       req.Domain,
			"record_type":  "A",
			"content":      nodeIP,
			"proxied":      req.Proxied,
			"mode":         mode,
		},
	})
}

func (s *server) handleBTConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetIntegrationConfig(w, "bt")
	case http.MethodPost:
		var req struct {
			PanelURL string `json:"panel_url"`
			PanelKey string `json:"panel_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
			return
		}
		req.PanelURL = strings.TrimSpace(req.PanelURL)
		req.PanelKey = strings.TrimSpace(req.PanelKey)
		if req.PanelURL == "" || req.PanelKey == "" {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "panel_url and panel_key are required", Data: nil})
			return
		}
		if err := s.upsertIntegrationConfig("bt", "", "", req.PanelURL, req.PanelKey); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: map[string]string{"provider": "bt", "status": "saved"}})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
	}
}

func (s *server) handleBTNginxApply(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	var req struct {
		NodeID int64  `json:"node_id"`
		Domain string `json:"domain"`
		Path   string `json:"path"`
		DryRun bool   `json:"dry_run"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Domain = strings.TrimSpace(strings.ToLower(req.Domain))
	req.Path = strings.TrimSpace(req.Path)
	if req.NodeID <= 0 || req.Domain == "" {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "node_id and domain are required", Data: nil})
		return
	}
	if req.Path == "" {
		req.Path = fmt.Sprintf("/node-%d", req.NodeID)
	}
	if !strings.HasPrefix(req.Path, "/") {
		req.Path = "/" + req.Path
	}
	var nodeExists int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM nodes WHERE id = ?`, req.NodeID).Scan(&nodeExists); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if nodeExists == 0 {
		writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
		return
	}
	var pathConflict int
	if err := s.db.QueryRow(`
SELECT COUNT(1)
FROM domains
WHERE path = ? AND status = 'bound' AND domain <> ?
`, req.Path, req.Domain).Scan(&pathConflict); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if pathConflict > 0 {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "path conflict: already bound by another domain", Data: nil})
		return
	}
	_, _, panelURL, panelKey, _, cfgErr := s.getIntegrationConfigRaw("bt")
	if cfgErr != nil {
		if errors.Is(cfgErr, sql.ErrNoRows) {
			writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "bt config not found", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: cfgErr.Error(), Data: nil})
		return
	}
	listenPort := 20000 + int(req.NodeID%10000)
	snippet := fmt.Sprintf("location %s {\n    proxy_pass http://127.0.0.1:%d;\n}", req.Path, listenPort)
	status := "dry_run"
	if !req.DryRun {
		status = "mock_applied"
	}
	mode := "mock"
	if !req.DryRun && !isMockEnabled("MOCK_BT", true) {
		mode = "real"
		if err := callBTPushNginx(panelURL, panelKey, req.Domain, snippet); err != nil {
			status = "error"
			s.recordIntegrationJob("bt", "nginx_apply", status, err.Error())
			writeJSON(w, http.StatusBadGateway, response{Code: 3001, Message: "bt apply failed: " + err.Error(), Data: nil})
			return
		}
		status = "real_applied"
	}
	operationID := newOperationID()
	s.recordIntegrationJob("bt", "nginx_apply", status, fmt.Sprintf("%s apply domain=%s node=%d path=%s", mode, req.Domain, req.NodeID, req.Path))
	s.writeAuditLog(operationID, "bt_nginx_apply", "node", req.NodeID, req.NodeID, "ok", status)
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"operation_id": operationID,
			"provider":     "bt",
			"status":       status,
			"domain":       req.Domain,
			"path":         req.Path,
			"listen_port":  listenPort,
			"snippet":      snippet,
			"mode":         mode,
		},
	})
}

func (s *server) handleIntegrationJobs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	rows, err := s.db.Query(`
SELECT id, provider, action, status, message, created_at
FROM integration_jobs
ORDER BY id DESC
LIMIT 100
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()
	items := make([]integrationJob, 0)
	for rows.Next() {
		var it integrationJob
		if err := rows.Scan(&it.ID, &it.Provider, &it.Action, &it.Status, &it.Message, &it.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		items = append(items, it)
	}
	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: items})
}

func (s *server) handleGetIntegrationConfig(w http.ResponseWriter, provider string) {
	var apiToken, zoneID, panelURL, panelKey, updatedAt string
	err := s.db.QueryRow(`
SELECT api_token, zone_id, panel_url, panel_key, updated_at
FROM integration_configs
WHERE provider = ?
`, provider).Scan(&apiToken, &zoneID, &panelURL, &panelKey, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, response{
				Code:    0,
				Message: "ok",
				Data: map[string]interface{}{
					"provider":   provider,
					"configured": false,
				},
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	data := map[string]interface{}{
		"provider":   provider,
		"configured": true,
		"updated_at": updatedAt,
	}
	if provider == "cloudflare" {
		data["api_token"] = maskSecret(apiToken)
		data["zone_id"] = zoneID
	}
	if provider == "bt" {
		data["panel_url"] = panelURL
		data["panel_key"] = maskSecret(panelKey)
	}
	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: data})
}

func (s *server) upsertIntegrationConfig(provider, apiToken, zoneID, panelURL, panelKey string) error {
	_, err := s.db.Exec(`
INSERT INTO integration_configs(provider, api_token, zone_id, panel_url, panel_key, updated_at)
VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(provider) DO UPDATE SET
  api_token = excluded.api_token,
  zone_id = excluded.zone_id,
  panel_url = excluded.panel_url,
  panel_key = excluded.panel_key,
  updated_at = excluded.updated_at
`, provider, apiToken, zoneID, panelURL, panelKey, time.Now().Format(time.RFC3339))
	return err
}

func (s *server) getIntegrationConfigRaw(provider string) (apiToken, zoneID, panelURL, panelKey, updatedAt string, err error) {
	err = s.db.QueryRow(`
SELECT api_token, zone_id, panel_url, panel_key, updated_at
FROM integration_configs
WHERE provider = ?
`, provider).Scan(&apiToken, &zoneID, &panelURL, &panelKey, &updatedAt)
	return
}

func (s *server) recordIntegrationJob(provider, action, status, message string) {
	_, _ = s.db.Exec(`
INSERT INTO integration_jobs(provider, action, status, message, created_at)
VALUES(?, ?, ?, ?, ?)
`, provider, action, status, message, time.Now().Format(time.RFC3339))
}

func (s *server) handleSubscriptionJSON(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	rows, err := s.db.Query(`
SELECT n.id, n.name, n.region, n.tags, n.ip, cv.id, cv.protocol, cv.transport, cv.enable_tls, cv.signature, cv.created_at
FROM nodes n
JOIN config_versions cv ON cv.id = (
  SELECT id
  FROM config_versions c
  WHERE c.node_id = n.id AND c.status = 'applied'
  ORDER BY c.id DESC
  LIMIT 1
)
WHERE n.status = 'online'
ORDER BY n.id DESC
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()

	type item struct {
		NodeID          int64  `json:"node_id"`
		NodeName        string `json:"node_name"`
		Region          string `json:"region"`
		Tags            string `json:"tags"`
		TagList         []string `json:"tag_list"`
		IP              string `json:"ip"`
		ConfigVersionID int64  `json:"config_version_id"`
		Protocol        string `json:"protocol"`
		Transport       string `json:"transport"`
		EnableTLS       bool   `json:"enable_tls"`
		Signature       string `json:"signature"`
		CreatedAt       string `json:"created_at"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var it item
		var tlsInt int
		if err := rows.Scan(&it.NodeID, &it.NodeName, &it.Region, &it.Tags, &it.IP, &it.ConfigVersionID, &it.Protocol, &it.Transport, &tlsInt, &it.Signature, &it.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		it.EnableTLS = tlsInt == 1
		it.TagList = splitTags(it.Tags)
		items = append(items, it)
	}
	groupBy := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("group_by")))
	if groupBy != "region" && groupBy != "tag" {
		writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: items})
		return
	}
	grouped := map[string][]item{}
	if groupBy == "region" {
		for _, it := range items {
			k := it.Region
			if k == "" {
				k = "unknown"
			}
			grouped[k] = append(grouped[k], it)
		}
	} else {
		for _, it := range items {
			tags := it.TagList
			if len(tags) == 0 {
				grouped["untagged"] = append(grouped["untagged"], it)
				continue
			}
			for _, tag := range tags {
				grouped[tag] = append(grouped[tag], it)
			}
		}
	}
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"group_by": groupBy,
			"groups":   grouped,
		},
	})
}

func (s *server) handleNodeDetail(w http.ResponseWriter, nodeID int64) {
	var n node
	err := s.db.QueryRow(`
SELECT id, name, region, tags, mode, token, status, ip, latency_ms, last_heartbeat_at, created_at
FROM nodes
WHERE id = ?
`, nodeID).Scan(&n.ID, &n.Name, &n.Region, &n.Tags, &n.Mode, &n.Token, &n.Status, &n.IP, &n.LatencyMS, &n.LastHeartbeatAt, &n.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	configRows, err := s.db.Query(`
SELECT id, protocol, transport, enable_tls, signature, status, created_at
FROM config_versions
WHERE node_id = ?
ORDER BY id DESC
LIMIT 50
`, nodeID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer configRows.Close()

	type configItem struct {
		ID        int64  `json:"id"`
		Protocol  string `json:"protocol"`
		Transport string `json:"transport"`
		EnableTLS bool   `json:"enable_tls"`
		Signature string `json:"signature"`
		Status    string `json:"status"`
		CreatedAt string `json:"created_at"`
	}
	configs := make([]configItem, 0)
	for configRows.Next() {
		var it configItem
		var tlsInt int
		if err := configRows.Scan(&it.ID, &it.Protocol, &it.Transport, &tlsInt, &it.Signature, &it.Status, &it.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		it.EnableTLS = tlsInt == 1
		configs = append(configs, it)
	}

	taskRows, err := s.db.Query(`
SELECT id, config_version_id, status, attempt, max_attempt, error_message, created_at, updated_at
FROM dispatch_tasks
WHERE node_id = ?
ORDER BY id DESC
LIMIT 50
`, nodeID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer taskRows.Close()

	type taskItem struct {
		ID              int64  `json:"id"`
		ConfigVersionID int64  `json:"config_version_id"`
		Status          string `json:"status"`
		Attempt         int    `json:"attempt"`
		MaxAttempt      int    `json:"max_attempt"`
		ErrorMessage    string `json:"error_message"`
		CreatedAt       string `json:"created_at"`
		UpdatedAt       string `json:"updated_at"`
	}
	tasks := make([]taskItem, 0)
	for taskRows.Next() {
		var it taskItem
		if err := taskRows.Scan(&it.ID, &it.ConfigVersionID, &it.Status, &it.Attempt, &it.MaxAttempt, &it.ErrorMessage, &it.CreatedAt, &it.UpdatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		tasks = append(tasks, it)
	}

	nextTaskID, nextConfigID, hasNext, nextErr := s.findNextQueuedTask(nodeID)
	if nextErr != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: nextErr.Error(), Data: nil})
		return
	}

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"node":    n,
			"configs": configs,
			"tasks":   tasks,
			"next_queued_task": map[string]interface{}{
				"has_next":          hasNext,
				"task_id":           nextTaskID,
				"config_version_id": nextConfigID,
			},
		},
	})
}

func (s *server) handleSubscriptionV2Ray(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	rows, err := s.db.Query(`
SELECT n.name, n.ip, cv.protocol, cv.transport, cv.enable_tls, cv.signature
FROM nodes n
JOIN config_versions cv ON cv.id = (
  SELECT id
  FROM config_versions c
  WHERE c.node_id = n.id AND c.status = 'applied'
  ORDER BY c.id DESC
  LIMIT 1
)
WHERE n.status = 'online'
ORDER BY n.id DESC
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()

	lines := make([]string, 0)
	for rows.Next() {
		var name, ip, protocol, transport, signature string
		var tlsInt int
		if err := rows.Scan(&name, &ip, &protocol, &transport, &tlsInt, &signature); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		line := fmt.Sprintf("%s://%s?transport=%s&tls=%t#%s", protocol, ip, transport, tlsInt == 1, name)
		if signature != "" {
			line = line + "-" + signature[:8]
		}
		lines = append(lines, line)
	}
	raw := strings.Join(lines, "\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(raw))
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]string{
			"raw":    raw,
			"base64": encoded,
		},
	})
}

func (s *server) handleSubscriptionClash(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	rows, err := s.db.Query(`
SELECT n.name, n.ip, cv.protocol, cv.transport, cv.enable_tls
FROM nodes n
JOIN config_versions cv ON cv.id = (
  SELECT id
  FROM config_versions c
  WHERE c.node_id = n.id AND c.status = 'applied'
  ORDER BY c.id DESC
  LIMIT 1
)
WHERE n.status = 'online'
ORDER BY n.id DESC
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()

	proxyItems := make([]string, 0)
	proxyNames := make([]string, 0)
	index := 1
	for rows.Next() {
		var name, ip, protocol, transport string
		var tlsInt int
		if err := rows.Scan(&name, &ip, &protocol, &transport, &tlsInt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		if ip == "" {
			continue
		}
		itemName := fmt.Sprintf("%s-%d", name, index)
		proxyNames = append(proxyNames, fmt.Sprintf("      - %s", itemName))
		proxyItems = append(proxyItems, fmt.Sprintf("  - name: %s\n    type: ss\n    server: %s\n    port: 443\n    cipher: aes-128-gcm\n    password: %s\n    udp: true", itemName, ip, protocol+"-"+transport))
		index++
	}

	yaml := "proxies:\n"
	if len(proxyItems) == 0 {
		yaml += "  []\n"
	} else {
		yaml += strings.Join(proxyItems, "\n")
	}
	yaml += "\nproxy-groups:\n"
	yaml += "  - name: AUTO-NODE\n    type: select\n    proxies:\n"
	if len(proxyNames) == 0 {
		yaml += "      - DIRECT\n"
	} else {
		yaml += strings.Join(proxyNames, "\n") + "\n"
	}
	yaml += "rules:\n  - MATCH,AUTO-NODE\n"

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]string{
			"yaml": yaml,
		},
	})
}

func (s *server) handleListNodes(w http.ResponseWriter) {
	rows, err := s.db.Query(`
SELECT id, name, region, tags, mode, token, status, ip, latency_ms, last_heartbeat_at, created_at
FROM nodes
ORDER BY id DESC
`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer rows.Close()

	var nodes []node
	for rows.Next() {
		var n node
		if err := rows.Scan(&n.ID, &n.Name, &n.Region, &n.Tags, &n.Mode, &n.Token, &n.Status, &n.IP, &n.LatencyMS, &n.LastHeartbeatAt, &n.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		nodes = append(nodes, n)
	}

	writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: nodes})
}

func (s *server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Region string `json:"region"`
		Tags   string `json:"tags"`
		Mode   string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Region = strings.TrimSpace(strings.ToLower(req.Region))
	req.Tags = normalizeTags(req.Tags)
	req.Mode = strings.TrimSpace(req.Mode)
	if err := validateNodePayload(req.Name, req.Mode, req.Region, req.Tags); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: err.Error(), Data: nil})
		return
	}

	createdAt := time.Now().Format(time.RFC3339)
	token := "node_" + strconv.FormatInt(time.Now().UnixNano(), 10)

	res, err := s.db.Exec(`
INSERT INTO nodes(name, region, tags, mode, token, status, ip, latency_ms, last_heartbeat_at, created_at)
VALUES(?, ?, ?, ?, ?, 'online', '', 0, '', ?)
`, req.Name, req.Region, req.Tags, req.Mode, token, createdAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"id":    id,
			"name":  req.Name,
			"region": req.Region,
			"tags":  req.Tags,
			"mode":  req.Mode,
			"token": token,
		},
	})
}

func (s *server) handlePublishConfig(w http.ResponseWriter, r *http.Request, nodeID int64) {
	operationID := newOperationID()
	var nodeExists int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM nodes WHERE id = ?`, nodeID).Scan(&nodeExists); err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if nodeExists == 0 {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", "node not found")
		writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "node not found", Data: nil})
		return
	}

	var req struct {
		Protocol  string `json:"protocol"`
		Transport string `json:"transport"`
		EnableTLS bool   `json:"enable_tls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", "invalid json body")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}

	req.Protocol = strings.TrimSpace(req.Protocol)
	req.Transport = strings.TrimSpace(req.Transport)
	if req.Protocol == "" {
		req.Protocol = "vless"
	}
	if req.Transport == "" {
		req.Transport = "ws"
	}
	if !isAllowed(req.Protocol, []string{"vless", "vmess", "trojan", "ss"}) {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", "unsupported protocol")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "unsupported protocol", Data: nil})
		return
	}
	if !isAllowed(req.Transport, []string{"ws", "tcp", "grpc", "reality"}) {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", "unsupported transport")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "unsupported transport", Data: nil})
		return
	}

	now := time.Now().Format(time.RFC3339)
	signature := buildSignature(nodeID, req.Protocol, req.Transport, req.EnableTLS, now)
	tx, err := s.db.Begin()
	if err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
INSERT INTO config_versions(node_id, protocol, transport, enable_tls, signature, status, created_at)
VALUES(?, ?, ?, ?, ?, 'issued', ?)
`, nodeID, req.Protocol, req.Transport, boolToInt(req.EnableTLS), signature, now)
	if err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	configVersionID, _ := res.LastInsertId()

	taskRes, err := tx.Exec(`
INSERT INTO dispatch_tasks(node_id, config_version_id, status, attempt, max_attempt, error_message, created_at, updated_at)
VALUES(?, ?, 'queued', 0, 3, '', ?, ?)
`, nodeID, configVersionID, now, now)
	if err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	taskID, _ := taskRes.LastInsertId()
	if err := tx.Commit(); err != nil {
		s.writeAuditLog(operationID, "publish_config", "node", nodeID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	s.writeAuditLog(operationID, "publish_config", "config_version", configVersionID, nodeID, "ok", "config published")

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"node_id":           nodeID,
			"config_version_id": configVersionID,
			"dispatch_task_id":  taskID,
			"status":            "queued",
			"signature":         signature,
			"operation_id":      operationID,
		},
	})
}

func (s *server) handleAgentRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	var req struct {
		Hostname string `json:"hostname"`
		IP       string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Hostname = strings.TrimSpace(req.Hostname)
	req.IP = strings.TrimSpace(req.IP)
	if req.Hostname == "" {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "hostname is required", Data: nil})
		return
	}

	var existingID int64
	var existingToken string
	err := s.db.QueryRow(`SELECT id, token FROM nodes WHERE name = ? LIMIT 1`, req.Hostname).Scan(&existingID, &existingToken)
	now := time.Now().Format(time.RFC3339)
	if err == nil {
		_, execErr := s.db.Exec(`
UPDATE nodes SET ip = ?, status = 'online', latency_ms = 0, last_heartbeat_at = ?
WHERE id = ?
`, req.IP, now, existingID)
		if execErr != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: execErr.Error(), Data: nil})
			return
		}
		writeJSON(w, http.StatusOK, response{
			Code:    0,
			Message: "ok",
			Data: map[string]interface{}{
				"node_id":           existingID,
				"node_token":        existingToken,
				"poll_interval_sec": 30,
			},
		})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	token := "node_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	res, execErr := s.db.Exec(`
INSERT INTO nodes(name, region, tags, mode, token, status, ip, latency_ms, last_heartbeat_at, created_at)
VALUES(?, '', '', 'snippet', ?, 'online', ?, 0, ?, ?)
`, req.Hostname, token, req.IP, now, now)
	if execErr != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: execErr.Error(), Data: nil})
		return
	}
	nodeID, _ := res.LastInsertId()

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"node_id":           nodeID,
			"node_token":        token,
			"poll_interval_sec": 30,
		},
	})
}

func (s *server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	token := strings.TrimSpace(r.Header.Get("X-Node-Token"))
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "missing X-Node-Token", Data: nil})
		return
	}

	var req struct {
		Status    string `json:"status"`
		IP        string `json:"ip"`
		LatencyMS *int   `json:"latency_ms"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	req.Status = strings.TrimSpace(req.Status)
	req.IP = strings.TrimSpace(req.IP)
	if req.Status == "" {
		req.Status = "online"
	}
	latencyMS := -1
	if req.LatencyMS != nil {
		if *req.LatencyMS < 0 {
			latencyMS = 0
		} else {
			latencyMS = *req.LatencyMS
		}
	}

	now := time.Now().Format(time.RFC3339)
	res, err := s.db.Exec(`
UPDATE nodes
SET status = ?, ip = CASE WHEN ? = '' THEN ip ELSE ? END, latency_ms = CASE WHEN ? < 0 THEN latency_ms ELSE ? END, last_heartbeat_at = ?
WHERE token = ?
`, req.Status, req.IP, req.IP, latencyMS, latencyMS, now, token)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "invalid node token", Data: nil})
		return
	}

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]string{
			"status": "received",
		},
	})
}

func (s *server) handleAgentLatestConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	token := strings.TrimSpace(r.Header.Get("X-Node-Token"))
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "missing X-Node-Token", Data: nil})
		return
	}

	var nodeID int64
	if err := s.db.QueryRow(`SELECT id FROM nodes WHERE token = ?`, token).Scan(&nodeID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "invalid node token", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	var cfg latestConfig
	var enableTLSInt int
	var taskID int64
	var taskStatus string
	err := s.db.QueryRow(`
SELECT t.id, t.status, c.id, c.protocol, c.transport, c.enable_tls, c.signature, c.status, c.created_at
FROM dispatch_tasks t
JOIN config_versions c ON c.id = t.config_version_id
WHERE t.node_id = ? AND t.status IN ('queued', 'running')
ORDER BY CASE WHEN t.status = 'running' THEN 0 ELSE 1 END, t.id ASC
LIMIT 1
`, nodeID).Scan(&taskID, &taskStatus, &cfg.ConfigVersionID, &cfg.Protocol, &cfg.Transport, &enableTLSInt, &cfg.Signature, &cfg.Status, &cfg.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, response{Code: 0, Message: "ok", Data: nil})
			return
		}
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	cfg.EnableTLS = enableTLSInt == 1

	if taskStatus == "queued" {
		now := time.Now().Format(time.RFC3339)
		if _, err := s.db.Exec(`UPDATE dispatch_tasks SET status = 'running', updated_at = ? WHERE id = ?`, now, taskID); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
			return
		}
		taskStatus = "running"
	}

	routePath := fmt.Sprintf("/node-%d", nodeID)
	routeDomain := ""
	_ = s.db.QueryRow(`
SELECT domain, path
FROM domains
WHERE node_id = ? AND status = 'bound'
ORDER BY id DESC
LIMIT 1
`, nodeID).Scan(&routeDomain, &routePath)
	if routePath == "" {
		routePath = fmt.Sprintf("/node-%d", nodeID)
	}
	if !strings.HasPrefix(routePath, "/") {
		routePath = "/" + routePath
	}
	listenPort := 20000 + int(nodeID%10000)

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"node_id":     nodeID,
			"config":      cfg,
			"task_id":     taskID,
			"task_status": taskStatus,
			"route": map[string]interface{}{
				"domain":      routeDomain,
				"path":        routePath,
				"listen_port": listenPort,
			},
		},
	})
}

func (s *server) handleAgentTaskSubroutes(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 6 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "agent" || parts[3] != "tasks" || parts[5] != "report" {
		writeJSON(w, http.StatusNotFound, response{Code: 1002, Message: "not found", Data: nil})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, response{Code: 1002, Message: "method not allowed", Data: nil})
		return
	}
	taskID, err := strconv.ParseInt(parts[4], 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid task id", Data: nil})
		return
	}
	s.handleReportTask(w, r, taskID)
}

func (s *server) handleReportTask(w http.ResponseWriter, r *http.Request, taskID int64) {
	operationID := newOperationID()
	token := strings.TrimSpace(r.Header.Get("X-Node-Token"))
	if token == "" {
		s.writeAuditLog(operationID, "report_task", "task", taskID, 0, "error", "missing X-Node-Token")
		writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "missing X-Node-Token", Data: nil})
		return
	}

	var req struct {
		Result    string `json:"result"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, 0, "error", "invalid json body")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "invalid json body", Data: nil})
		return
	}
	req.Result = strings.TrimSpace(req.Result)
	req.Message = strings.TrimSpace(req.Message)
	req.Signature = strings.TrimSpace(req.Signature)
	if req.Result != "success" && req.Result != "failed" && req.Result != "running" {
		s.writeAuditLog(operationID, "report_task", "task", taskID, 0, "error", "invalid result")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "result must be success/failed/running", Data: nil})
		return
	}

	var nodeID int64
	if err := s.db.QueryRow(`SELECT id FROM nodes WHERE token = ?`, token).Scan(&nodeID); err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, 0, "error", "invalid node token")
		writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "invalid node token", Data: nil})
		return
	}

	var taskNodeID, configVersionID int64
	var attempt, maxAttempt int
	var configSignature string
	if err := s.db.QueryRow(`
SELECT t.node_id, t.config_version_id, t.attempt, t.max_attempt, c.signature
FROM dispatch_tasks t
JOIN config_versions c ON c.id = t.config_version_id
WHERE t.id = ?
`, taskID).Scan(&taskNodeID, &configVersionID, &attempt, &maxAttempt, &configSignature); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", "task not found")
			writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "task not found", Data: nil})
			return
		}
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	if taskNodeID != nodeID {
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", "task does not belong to node")
		writeJSON(w, http.StatusForbidden, response{Code: 1001, Message: "task does not belong to node", Data: nil})
		return
	}
	if req.Result != "running" {
		if req.Signature == "" {
			s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", "signature is required")
			writeJSON(w, http.StatusBadRequest, response{Code: 2002, Message: "signature is required", Data: nil})
			return
		}
		if configSignature != req.Signature {
			s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", "signature mismatch")
			writeJSON(w, http.StatusBadRequest, response{Code: 2002, Message: "signature mismatch", Data: nil})
			return
		}
	}

	nextTaskStatus := req.Result
	nextConfigStatus := "issued"
	nextAttempt := attempt
	if req.Result == "success" {
		nextConfigStatus = "applied"
		nextAttempt = attempt + 1
	} else if req.Result == "failed" {
		nextConfigStatus = "failed"
		nextAttempt = attempt + 1
	} else {
		nextConfigStatus = "issued"
	}
	if req.Result == "failed" && nextAttempt >= maxAttempt {
		nextTaskStatus = "failed_final"
	}

	tx, err := s.db.Begin()
	if err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
UPDATE dispatch_tasks
SET status = ?, attempt = ?, error_message = ?, updated_at = ?
WHERE id = ?
`, nextTaskStatus, nextAttempt, req.Message, time.Now().Format(time.RFC3339), taskID)
	if err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	_, err = tx.Exec(`
UPDATE config_versions
SET status = ?
WHERE id = ?
`, nextConfigStatus, configVersionID)
	if err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	if err := tx.Commit(); err != nil {
		s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	s.writeAuditLog(operationID, "report_task", "task", taskID, nodeID, "ok", req.Result)

	nextTaskID, nextConfigID, hasNext, nextErr := s.findNextQueuedTask(taskNodeID)
	if nextErr != nil {
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: nextErr.Error(), Data: nil})
		return
	}

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"task_id":             taskID,
			"status":              nextTaskStatus,
			"attempt":             nextAttempt,
			"config_status":       nextConfigStatus,
			"max_retry_reach":     nextTaskStatus == "failed_final",
			"has_next_queued":     hasNext,
			"next_task_id":        nextTaskID,
			"next_config_version": nextConfigID,
			"operation_id":        operationID,
		},
	})
}

func (s *server) handleRetryTask(w http.ResponseWriter, taskID int64) {
	operationID := newOperationID()
	var currentStatus string
	var maxAttempt int
	if err := s.db.QueryRow(`
SELECT status, max_attempt
FROM dispatch_tasks
WHERE id = ?
`, taskID).Scan(&currentStatus, &maxAttempt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.writeAuditLog(operationID, "retry_task", "task", taskID, 0, "error", "task not found")
			writeJSON(w, http.StatusNotFound, response{Code: 2001, Message: "task not found", Data: nil})
			return
		}
		s.writeAuditLog(operationID, "retry_task", "task", taskID, 0, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}

	if currentStatus == "success" || currentStatus == "running" {
		s.writeAuditLog(operationID, "retry_task", "task", taskID, 0, "error", "task cannot retry in current status")
		writeJSON(w, http.StatusBadRequest, response{Code: 1002, Message: "task cannot retry in current status", Data: nil})
		return
	}

	_, err := s.db.Exec(`
UPDATE dispatch_tasks
SET status = 'queued', error_message = '', updated_at = ?
WHERE id = ?
`, time.Now().Format(time.RFC3339), taskID)
	if err != nil {
		s.writeAuditLog(operationID, "retry_task", "task", taskID, 0, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, response{Code: 3001, Message: err.Error(), Data: nil})
		return
	}
	s.writeAuditLog(operationID, "retry_task", "task", taskID, 0, "ok", "task queued")

	writeJSON(w, http.StatusOK, response{
		Code:    0,
		Message: "ok",
		Data: map[string]interface{}{
			"task_id":      taskID,
			"status":       "queued",
			"max_attempt":  maxAttempt,
			"operation_id": operationID,
		},
	})
}

func (s *server) findNextQueuedTask(nodeID int64) (int64, int64, bool, error) {
	var taskID, configVersionID int64
	err := s.db.QueryRow(`
SELECT id, config_version_id
FROM dispatch_tasks
WHERE node_id = ? AND status = 'queued'
ORDER BY id ASC
LIMIT 1
`, nodeID).Scan(&taskID, &configVersionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, false, nil
		}
		return 0, 0, false, err
	}
	return taskID, configVersionID, true, nil
}

func ensureColumn(db *sql.DB, tableName, columnName, columnDef string) error {
	rows, err := db.Query("PRAGMA table_info(" + tableName + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if name == columnName {
			return nil
		}
	}
	_, err = db.Exec("ALTER TABLE " + tableName + " ADD COLUMN " + columnName + " " + columnDef)
	return err
}

func validateNodePayload(name, mode, region, tags string) error {
	if name == "" {
		return errors.New("name is required")
	}
	if mode != "snippet" && mode != "bt_api" {
		return errors.New("mode must be snippet or bt_api")
	}
	if len(region) > 32 {
		return errors.New("region is too long")
	}
	if len(tags) > 128 {
		return errors.New("tags is too long")
	}
	return nil
}

func normalizeTags(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ",")
	uniq := map[string]struct{}{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if _, ok := uniq[t]; ok {
			continue
		}
		uniq[t] = struct{}{}
		out = append(out, t)
	}
	return strings.Join(out, ",")
}

func splitTags(tags string) []string {
	if strings.TrimSpace(tags) == "" {
		return []string{}
	}
	parts := strings.Split(tags, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func isAllowed(value string, allowed []string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func buildSignature(nodeID int64, protocol, transport string, enableTLS bool, createdAt string) string {
	raw := strconv.FormatInt(nodeID, 10) + "|" + protocol + "|" + transport + "|" + strconv.FormatBool(enableTLS) + "|" + createdAt + "|autonode-dev-secret"
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func maskSecret(secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ""
	}
	if len(secret) <= 8 {
		return "****"
	}
	return secret[:4] + "****" + secret[len(secret)-4:]
}

func isMockEnabled(envName string, defaultValue bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(envName)))
	if v == "" {
		return defaultValue
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func callCloudflareDNS(apiToken, zoneID, domain, ip string, proxied bool) error {
	apiToken = strings.TrimSpace(apiToken)
	zoneID = strings.TrimSpace(zoneID)
	domain = strings.TrimSpace(strings.ToLower(domain))
	ip = strings.TrimSpace(ip)
	if apiToken == "" || zoneID == "" {
		return errors.New("cloudflare api_token or zone_id is empty")
	}
	if domain == "" || ip == "" {
		return errors.New("cloudflare domain or ip is empty")
	}
	baseURL := strings.TrimSpace(os.Getenv("CLOUDFLARE_API_BASE"))
	if baseURL == "" {
		baseURL = "https://api.cloudflare.com/client/v4"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	client := &http.Client{Timeout: 10 * time.Second}
	headers := map[string]string{
		"Authorization": "Bearer " + apiToken,
		"Content-Type":  "application/json",
	}
	listURL := fmt.Sprintf("%s/zones/%s/dns_records?type=A&name=%s&per_page=1", baseURL, zoneID, url.QueryEscape(domain))
	listRespBody, err := doJSONRequest(client, http.MethodGet, listURL, headers, nil)
	if err != nil {
		return err
	}
	listIDs, err := parseCloudflareRecordIDs(listRespBody)
	if err != nil {
		return err
	}

	payload := map[string]interface{}{
		"type":    "A",
		"name":    domain,
		"content": ip,
		"proxied": proxied,
		"ttl":     1,
	}
	method := http.MethodPost
	writeURL := fmt.Sprintf("%s/zones/%s/dns_records", baseURL, zoneID)
	if len(listIDs) > 0 {
		method = http.MethodPut
		writeURL = fmt.Sprintf("%s/zones/%s/dns_records/%s", baseURL, zoneID, listIDs[0])
	}
	writeRespBody, err := doJSONRequest(client, method, writeURL, headers, payload)
	if err != nil {
		return err
	}
	_, err = parseCloudflareRecordIDs(writeRespBody)
	return err
}

func callBTPushNginx(panelURL, panelKey, domain, snippet string) error {
	panelURL = strings.TrimSpace(panelURL)
	panelKey = strings.TrimSpace(panelKey)
	if panelURL == "" || panelKey == "" {
		return errors.New("bt panel_url or panel_key is empty")
	}
	endpoint := strings.TrimRight(panelURL, "/")
	if !strings.Contains(strings.ToLower(endpoint), "/api/") {
		endpoint += "/api/autonode/nginx/apply"
	}
	payload := map[string]string{
		"action":  "nginx_apply",
		"domain":  domain,
		"snippet": snippet,
	}
	client := &http.Client{Timeout: 10 * time.Second}
	respBody, err := doJSONRequest(client, http.MethodPost, endpoint, map[string]string{
		"X-API-Key":    panelKey,
		"Content-Type": "application/json",
	}, payload)
	if err != nil {
		return err
	}
	return validateBTSuccessResponse(respBody)
}

func doJSONRequest(client *http.Client, method, reqURL string, headers map[string]string, payload interface{}) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		bs, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(bs)
	}
	req, err := http.NewRequest(method, reqURL, body)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http status %d body=%s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return respBody, nil
}

func parseCloudflareRecordIDs(body []byte) ([]string, error) {
	if len(body) == 0 {
		return nil, errors.New("cloudflare empty response")
	}
	type cfError struct {
		Message string `json:"message"`
	}
	type cfRecord struct {
		ID string `json:"id"`
	}
	type cfResp struct {
		Success bool            `json:"success"`
		Errors  []cfError       `json:"errors"`
		Result  json.RawMessage `json:"result"`
	}
	var parsed cfResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("cloudflare invalid json: %w", err)
	}
	if !parsed.Success {
		msg := "cloudflare api returned success=false"
		if len(parsed.Errors) > 0 && strings.TrimSpace(parsed.Errors[0].Message) != "" {
			msg = parsed.Errors[0].Message
		}
		return nil, errors.New(msg)
	}
	ids := make([]string, 0, 1)
	if len(parsed.Result) == 0 || string(parsed.Result) == "null" {
		return ids, nil
	}
	var list []cfRecord
	if err := json.Unmarshal(parsed.Result, &list); err == nil {
		for _, item := range list {
			if strings.TrimSpace(item.ID) != "" {
				ids = append(ids, item.ID)
			}
		}
		return ids, nil
	}
	var single cfRecord
	if err := json.Unmarshal(parsed.Result, &single); err == nil {
		if strings.TrimSpace(single.ID) != "" {
			ids = append(ids, single.ID)
		}
		return ids, nil
	}
	return ids, nil
}

func validateBTSuccessResponse(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	getMsg := func() string {
		for _, key := range []string{"message", "msg", "error"} {
			if v, ok := parsed[key].(string); ok && strings.TrimSpace(v) != "" {
				return v
			}
		}
		return "bt api returned unsuccessful response"
	}
	if v, ok := parsed["status"].(bool); ok && !v {
		return errors.New(getMsg())
	}
	if v, ok := parsed["success"].(bool); ok && !v {
		return errors.New(getMsg())
	}
	if v, ok := parsed["code"].(float64); ok && int(v) != 0 {
		return errors.New(getMsg())
	}
	return nil
}

func newOperationID() string {
	return "op_" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

func (s *server) writeAuditLog(operationID, action, targetType string, targetID, nodeID int64, status, message string) {
	_, _ = s.db.Exec(`
INSERT INTO audit_logs(operation_id, action, target_type, target_id, node_id, status, message, created_at)
VALUES(?, ?, ?, ?, ?, ?, ?, ?)
`, operationID, action, targetType, targetID, nodeID, status, message, time.Now().Format(time.RFC3339))
}

func (s *server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.adminAPIKey == "" {
		return true
	}
	incoming := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if incoming == s.adminAPIKey {
		return true
	}
	writeJSON(w, http.StatusUnauthorized, response{Code: 1001, Message: "invalid api key", Data: nil})
	return false
}

func (s *server) startTaskScheduler() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.requeueTimeoutRunningTasks(90 * time.Second)
		s.markStaleNodesDegraded(90 * time.Second)
	}
}

func (s *server) requeueTimeoutRunningTasks(timeout time.Duration) {
	cutoff := time.Now().Add(-timeout).Format(time.RFC3339)
	rows, err := s.db.Query(`
SELECT id, config_version_id, attempt, max_attempt
FROM dispatch_tasks
WHERE status = 'running' AND updated_at < ?
`, cutoff)
	if err != nil {
		return
	}
	defer rows.Close()

	type timeoutTask struct {
		id              int64
		configVersionID int64
		attempt         int
		maxAttempt      int
	}
	timeoutTasks := make([]timeoutTask, 0)
	for rows.Next() {
		var t timeoutTask
		if err := rows.Scan(&t.id, &t.configVersionID, &t.attempt, &t.maxAttempt); err != nil {
			return
		}
		timeoutTasks = append(timeoutTasks, t)
	}

	for _, t := range timeoutTasks {
		now := time.Now().Format(time.RFC3339)
		nextAttempt := t.attempt + 1
		nextStatus := "queued"
		nextConfigStatus := "issued"
		errorMsg := "task running timeout, auto requeue"
		if nextAttempt >= t.maxAttempt {
			nextStatus = "failed_final"
			nextConfigStatus = "failed"
			errorMsg = "task running timeout, max retry reached"
		}
		tx, err := s.db.Begin()
		if err != nil {
			continue
		}
		_, err = tx.Exec(`
UPDATE dispatch_tasks
SET status = ?, attempt = ?, error_message = ?, updated_at = ?
WHERE id = ?
`, nextStatus, nextAttempt, errorMsg, now, t.id)
		if err != nil {
			tx.Rollback()
			continue
		}
		_, err = tx.Exec(`
UPDATE config_versions
SET status = ?
WHERE id = ?
`, nextConfigStatus, t.configVersionID)
		if err != nil {
			tx.Rollback()
			continue
		}
		_ = tx.Commit()
	}
}

func (s *server) markStaleNodesDegraded(timeout time.Duration) {
	cutoff := time.Now().Add(-timeout).Format(time.RFC3339)
	_, _ = s.db.Exec(`
UPDATE nodes
SET status = 'degraded'
WHERE status = 'online'
  AND last_heartbeat_at <> ''
  AND last_heartbeat_at < ?
`, cutoff)
}

func writeJSON(w http.ResponseWriter, status int, payload response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Node-Token, X-API-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
