package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestServer(t *testing.T) (*server, http.Handler, func()) {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd failed: %v", err)
	}
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}

	db, err := initDB()
	if err != nil {
		t.Fatalf("initDB failed: %v", err)
	}
	s := &server{db: db}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	mux.HandleFunc("/api/v1/nodes/", s.handleNodeSubroutes)
	mux.HandleFunc("/api/v1/tasks", s.handleTasks)
	mux.HandleFunc("/api/v1/tasks/", s.handleTaskSubroutes)
	mux.HandleFunc("/api/v1/domains", s.handleDomains)
	mux.HandleFunc("/api/v1/domains/bind", s.handleBindDomain)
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

	cleanup := func() {
		_ = db.Close()
		_ = os.Chdir(wd)
		_ = os.RemoveAll(filepath.Join(tmp, "data"))
	}
	return s, corsMiddleware(mux), cleanup
}

func requestJSON(t *testing.T, h http.Handler, method, path string, body interface{}, headers map[string]string) map[string]interface{} {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body failed: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v, body=%s", err, rr.Body.String())
	}
	resp["_status"] = float64(rr.Code)
	return resp
}

func TestSignatureValidationFlow(t *testing.T) {
	_, h, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := requestJSON(t, h, http.MethodPost, "/api/v1/nodes", map[string]interface{}{
		"name": "test-node",
		"mode": "snippet",
	}, nil)
	data := createResp["data"].(map[string]interface{})
	nodeID := int64(data["id"].(float64))
	token := data["token"].(string)

	publishResp := requestJSON(t, h, http.MethodPost, "/api/v1/nodes/1/configs/publish", map[string]interface{}{
		"protocol":   "vless",
		"transport":  "ws",
		"enable_tls": false,
	}, nil)
	pubData := publishResp["data"].(map[string]interface{})
	taskID := int64(pubData["dispatch_task_id"].(float64))
	signature := pubData["signature"].(string)
	if nodeID != 1 {
		t.Fatalf("unexpected node id: %d", nodeID)
	}

	latestResp := requestJSON(t, h, http.MethodGet, "/api/v1/agent/configs/latest", nil, map[string]string{
		"X-Node-Token": token,
	})
	if int(latestResp["code"].(float64)) != 0 {
		t.Fatalf("latest response failed: %+v", latestResp)
	}

	badReport := requestJSON(t, h, http.MethodPost, "/api/v1/agent/tasks/1/report", map[string]interface{}{
		"result":    "success",
		"message":   "bad",
		"signature": "wrong",
	}, map[string]string{
		"X-Node-Token": token,
	})
	if int(badReport["code"].(float64)) != 2002 {
		t.Fatalf("expected signature mismatch, got: %+v", badReport)
	}

	goodReport := requestJSON(t, h, http.MethodPost, "/api/v1/agent/tasks/1/report", map[string]interface{}{
		"result":    "success",
		"message":   "ok",
		"signature": signature,
	}, map[string]string{
		"X-Node-Token": token,
	})
	if int(goodReport["code"].(float64)) != 0 {
		t.Fatalf("good report failed: %+v", goodReport)
	}
	if int64(goodReport["data"].(map[string]interface{})["task_id"].(float64)) != taskID {
		t.Fatalf("unexpected task id in report")
	}
}

func TestNodeDetailIncludesNextQueuedTask(t *testing.T) {
	_, h, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := requestJSON(t, h, http.MethodPost, "/api/v1/nodes", map[string]interface{}{
		"name": "queue-node",
		"mode": "snippet",
	}, nil)
	token := createResp["data"].(map[string]interface{})["token"].(string)

	p1 := requestJSON(t, h, http.MethodPost, "/api/v1/nodes/1/configs/publish", map[string]interface{}{
		"protocol":   "vless",
		"transport":  "ws",
		"enable_tls": false,
	}, nil)
	p1sig := p1["data"].(map[string]interface{})["signature"].(string)

	_ = requestJSON(t, h, http.MethodPost, "/api/v1/nodes/1/configs/publish", map[string]interface{}{
		"protocol":   "trojan",
		"transport":  "grpc",
		"enable_tls": true,
	}, nil)

	_ = requestJSON(t, h, http.MethodGet, "/api/v1/agent/configs/latest", nil, map[string]string{
		"X-Node-Token": token,
	})
	_ = requestJSON(t, h, http.MethodPost, "/api/v1/agent/tasks/1/report", map[string]interface{}{
		"result":    "success",
		"message":   "ok",
		"signature": p1sig,
	}, map[string]string{
		"X-Node-Token": token,
	})

	detail := requestJSON(t, h, http.MethodGet, "/api/v1/nodes/1/detail", nil, nil)
	if int(detail["code"].(float64)) != 0 {
		t.Fatalf("detail failed: %+v", detail)
	}
	next := detail["data"].(map[string]interface{})["next_queued_task"].(map[string]interface{})
	if has, ok := next["has_next"].(bool); !ok || !has {
		t.Fatalf("expected next queued task, got: %+v", next)
	}
}

func TestIntegrationConfigAndMockActions(t *testing.T) {
	_, h, cleanup := setupTestServer(t)
	defer cleanup()

	_ = requestJSON(t, h, http.MethodPost, "/api/v1/nodes", map[string]interface{}{
		"name": "int-node",
		"mode": "snippet",
	}, nil)
	_ = requestJSON(t, h, http.MethodPost, "/api/v1/domains", map[string]interface{}{
		"domain": "int.example.com",
	}, nil)

	cfSave := requestJSON(t, h, http.MethodPost, "/api/v1/integrations/cloudflare/config", map[string]interface{}{
		"api_token": "cf_token_123456",
		"zone_id":   "zone_123",
	}, nil)
	if int(cfSave["code"].(float64)) != 0 {
		t.Fatalf("save cloudflare failed: %+v", cfSave)
	}

	cfGet := requestJSON(t, h, http.MethodGet, "/api/v1/integrations/cloudflare/config", nil, nil)
	if int(cfGet["code"].(float64)) != 0 {
		t.Fatalf("get cloudflare failed: %+v", cfGet)
	}
	cfData := cfGet["data"].(map[string]interface{})
	if configured, ok := cfData["configured"].(bool); !ok || !configured {
		t.Fatalf("cloudflare config should be configured: %+v", cfData)
	}

	syncResp := requestJSON(t, h, http.MethodPost, "/api/v1/integrations/cloudflare/dns/sync", map[string]interface{}{
		"domain":  "int.example.com",
		"node_id": 1,
		"proxied": true,
	}, nil)
	if int(syncResp["code"].(float64)) != 0 {
		t.Fatalf("cloudflare sync failed: %+v", syncResp)
	}

	btSave := requestJSON(t, h, http.MethodPost, "/api/v1/integrations/bt/config", map[string]interface{}{
		"panel_url": "https://bt.local",
		"panel_key": "bt_key_123456",
	}, nil)
	if int(btSave["code"].(float64)) != 0 {
		t.Fatalf("save bt failed: %+v", btSave)
	}

	btApply := requestJSON(t, h, http.MethodPost, "/api/v1/integrations/bt/nginx/apply", map[string]interface{}{
		"domain":  "int.example.com",
		"node_id": 1,
		"path":    "/abc",
		"dry_run": true,
	}, nil)
	if int(btApply["code"].(float64)) != 0 {
		t.Fatalf("bt apply failed: %+v", btApply)
	}

	jobs := requestJSON(t, h, http.MethodGet, "/api/v1/integrations/jobs", nil, nil)
	if int(jobs["code"].(float64)) != 0 {
		t.Fatalf("integration jobs failed: %+v", jobs)
	}
}

func TestHeartbeatUpdatesLatency(t *testing.T) {
	_, h, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := requestJSON(t, h, http.MethodPost, "/api/v1/nodes", map[string]interface{}{
		"name": "latency-node",
		"mode": "snippet",
	}, nil)
	token := createResp["data"].(map[string]interface{})["token"].(string)

	hbResp := requestJSON(t, h, http.MethodPost, "/api/v1/agent/heartbeat", map[string]interface{}{
		"status":     "online",
		"ip":         "1.2.3.4",
		"latency_ms": 123,
	}, map[string]string{
		"X-Node-Token": token,
	})
	if int(hbResp["code"].(float64)) != 0 {
		t.Fatalf("heartbeat failed: %+v", hbResp)
	}

	listResp := requestJSON(t, h, http.MethodGet, "/api/v1/nodes", nil, nil)
	if int(listResp["code"].(float64)) != 0 {
		t.Fatalf("list nodes failed: %+v", listResp)
	}
	nodes := listResp["data"].([]interface{})
	if len(nodes) == 0 {
		t.Fatalf("expected at least one node")
	}
	first := nodes[0].(map[string]interface{})
	if int(first["latency_ms"].(float64)) != 123 {
		t.Fatalf("latency_ms not updated: %+v", first)
	}
}

func TestLatestConfigIncludesRouteInfo(t *testing.T) {
	_, h, cleanup := setupTestServer(t)
	defer cleanup()

	createResp := requestJSON(t, h, http.MethodPost, "/api/v1/nodes", map[string]interface{}{
		"name": "route-node",
		"mode": "snippet",
	}, nil)
	token := createResp["data"].(map[string]interface{})["token"].(string)

	_ = requestJSON(t, h, http.MethodPost, "/api/v1/domains", map[string]interface{}{
		"domain": "route.example.com",
	}, nil)
	_ = requestJSON(t, h, http.MethodPost, "/api/v1/domains/bind", map[string]interface{}{
		"domain":  "route.example.com",
		"node_id": 1,
		"path":    "/edge",
	}, nil)
	_ = requestJSON(t, h, http.MethodPost, "/api/v1/nodes/1/configs/publish", map[string]interface{}{
		"protocol":   "vless",
		"transport":  "ws",
		"enable_tls": false,
	}, nil)

	latestResp := requestJSON(t, h, http.MethodGet, "/api/v1/agent/configs/latest", nil, map[string]string{
		"X-Node-Token": token,
	})
	if int(latestResp["code"].(float64)) != 0 {
		t.Fatalf("latest response failed: %+v", latestResp)
	}
	route := latestResp["data"].(map[string]interface{})["route"].(map[string]interface{})
	if route["path"].(string) != "/edge" {
		t.Fatalf("unexpected route path: %+v", route)
	}
	if int(route["listen_port"].(float64)) <= 0 {
		t.Fatalf("unexpected listen_port: %+v", route)
	}
}

func TestCallCloudflareDNSUpsert(t *testing.T) {
	var methodPath []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methodPath = append(methodPath, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[{"id":"rid_1"}]}`))
			return
		}
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/rid_1") {
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"rid_1"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	t.Setenv("CLOUDFLARE_API_BASE", ts.URL)
	if err := callCloudflareDNS("token_xxx", "zone_xxx", "demo.example.com", "1.2.3.4", true); err != nil {
		t.Fatalf("callCloudflareDNS failed: %v", err)
	}
	if len(methodPath) != 2 {
		t.Fatalf("unexpected request count: %v", methodPath)
	}
	if methodPath[0] != "GET /zones/zone_xxx/dns_records" {
		t.Fatalf("unexpected first request: %v", methodPath[0])
	}
	if methodPath[1] != "PUT /zones/zone_xxx/dns_records/rid_1" {
		t.Fatalf("unexpected second request: %v", methodPath[1])
	}
}

func TestCallCloudflareDNSError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"invalid token"}]}`))
	}))
	defer ts.Close()

	t.Setenv("CLOUDFLARE_API_BASE", ts.URL)
	err := callCloudflareDNS("bad_token", "zone_xxx", "demo.example.com", "1.2.3.4", false)
	if err == nil {
		t.Fatalf("expected error for cloudflare failure")
	}
	if !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCallBTPushNginxValidateResponse(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/autonode/nginx/apply" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"status":false,"msg":"permission denied"}`))
	}))
	defer ts.Close()

	err := callBTPushNginx(ts.URL, "bt_key", "demo.example.com", "location /x {}")
	if err == nil {
		t.Fatalf("expected bt error")
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("unexpected bt error: %v", err)
	}
}
