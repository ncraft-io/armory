package handlers_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"gorm.io/gorm"
)

type payload = map[string]any

func jointFiles(t *testing.T, dir, server string) (config string, editions []payload, save func([]string)) {
	t.Helper()
	write := func(name string, value any) string {
		data, err := jsoniter.Marshal(value)
		check(t, err)
		path := filepath.Join(dir, name)
		check(t, os.WriteFile(path, data, 0600))
		return path
	}
	data, err := os.ReadFile("../../unitable-service/handlers/testdata/standards-cases.json")
	check(t, err)
	var fixture struct{ Rows []payload }
	check(t, jsoniter.Unmarshal(data, &fixture))
	db, err := sql.Open("sqlite3", filepath.Join(dir, "content.sqlite"))
	check(t, err)
	defer db.Close()
	_, err = db.Exec(`PRAGMA user_version=2;
    CREATE TABLE revision(id TEXT PRIMARY KEY,source_path TEXT,source_bytes INTEGER,source_sha256 TEXT,content_sha256 TEXT);
    CREATE TABLE node(id TEXT PRIMARY KEY,parent TEXT,kind TEXT,part TEXT,number TEXT,title TEXT,text TEXT,data TEXT,revision TEXT,position INTEGER);`)
	check(t, err)
	primary := map[string]string{"1": "结构", "2": "建筑", "3": "建筑", "4": "通用", "5": "通用"}
	for _, row := range fixture.Rows {
		id := row["id"].(string)
		file := id + ".pdf"
		content := []byte("source-" + id)
		check(t, os.WriteFile(filepath.Join(dir, file), content, 0600))
		hash := fmt.Sprintf("%x", sha256.Sum256(content))
		_, err = db.Exec("INSERT INTO revision VALUES(?,?,?,?,?)", id, file, len(content), hash, hash)
		check(t, err)
		for i, kind := range []string{"clause", "table"} {
			_, err = db.Exec(`INSERT INTO node VALUES(?,NULL,?,'body','4.1','样例',?,'{"locations":[{"page":5,"pdf_box":[0,1,3,4]}]}',?,?)`, id+kind, kind, "限定正文"+row["title"].(string), id, i)
			check(t, err)
		}
		editions = append(editions, payload{"id": id, "number": "GB 001-202" + id, "edition": "202" + id, "title": row["title"], "discipline": primary[id], "companyId": row["company_id"], "projectId": row["project_id"], "revision": id, "sourceSHA256": hash, "contentSHA256": hash, "applicableDisciplines": row["applicable_disciplines"], "modelAllowed": row["model_allowed"], "licensed": id != "8", "current": true, "expiresAt": time.Now().Add(time.Hour)})
	}
	cfg := payload{"domain": "d1", "application": "docs", "environment": "prod", "audience": "files", "armory": server, "tools": readTools, "originals": dir, "manifest": filepath.Join(dir, "manifest.json"), "content": filepath.Join(dir, "content.sqlite"), "state": filepath.Join(dir, "state.sqlite")}
	var version int
	save = func(ids []string) {
		version++
		write("manifest.json", payload{"version": version, "domain": "d1", "application": "docs", "environment": "prod", "audience": "files", "required": ids, "editions": editions})
	}
	save([]string{"1", "4"})
	return write("pilot.json", cfg), editions, save
}

// Build the actual ArcKnowledge cmd/api and set ARCKNOWLEDGE_API_BIN.
// Both the HTTP transport and the independent SQLite stores are exercised.
func TestArcKnowledgeJointPilot(t *testing.T) {
	binary := os.Getenv("ARCKNOWLEDGE_API_BIN")
	if binary == "" {
		t.Skip("set ARCKNOWLEDGE_API_BIN to test the separate workbench process")
	}
	f := setupKnowledge(t)
	router := mux.NewRouter()
	handlers.NewServiceWithManager(f.m).(interface{ RegisterHTTPHandlers(*mux.Router) }).RegisterHTTPHandlers(router)
	svc.RegisterHttpHandler(router, f.Endpoints, nil, log.NewNopLogger())
	var offline, changeAtDelegation atomic.Bool
	var change, taskChecks, failAt atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":resolve_knowledge_task") && taskChecks.Add(1) == failAt.Load() {
			w.WriteHeader(503)
			return
		}
		if offline.Load() {
			w.WriteHeader(503)
			return
		}
		if (strings.HasSuffix(r.URL.Path, ":resolve_knowledge_agent") && change.Load() > 0 && change.Add(-1) == 0) ||
			(strings.HasSuffix(r.URL.Path, ":delegate_knowledge_task") && changeAtDelegation.Swap(false)) {
			if err := f.m.DB.Model(&authing.Qualification{}).Where("employee_id=?", "Aalice").Update("revision", gorm.Expr("revision + 1")).Error; err != nil {
				t.Error(err)
			}
		}
		router.ServeHTTP(w, r)
	}))
	defer server.Close()
	dir := t.TempDir()
	config, editions, save := jointFiles(t, dir, server.URL)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	addr := listener.Addr().String()
	check(t, listener.Close())
	entry := os.Getenv("ARMORY_IAM_ENTRY")
	var cloud *sql.DB
	args := []string{"-addr", addr, "-iam-pilot", config}
	switch entry {
	case "iam":
		args[2] = "-iam"
	case "cloud":
		cloud = jointCloud(t, config, addr, editions, save)
		args = []string{"-config", config}
	}
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), "ARCKNOWLEDGE_ARMORY_KEY="+f.key)
	cmd.Stderr = os.Stderr
	check(t, cmd.Start())
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	base := "http://" + addr
	client := &http.Client{Timeout: 20 * time.Second}
	for i := 0; i < 100; i++ {
		resp, err := client.Get(base + "/armory/iam/")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatal(resp.StatusCode)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	post := func(token, path string, body payload, status int) payload {
		t.Helper()
		data, err := jsoniter.Marshal(body)
		check(t, err)
		route := "/arcknowledge/" + path
		if strings.HasPrefix(path, "/") {
			route = path
		}
		if entry != "" && path == "mcp" {
			route = "/mcp"
		}
		req, err := http.NewRequest("POST", base+route, bytes.NewReader(data))
		check(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		check(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%s %v: got %d, want %d", path, body["method"], resp.StatusCode, status)
		}
		data, err = io.ReadAll(resp.Body)
		check(t, err)
		var result payload
		check(t, jsoniter.Unmarshal(data, &result))
		if bytes.Contains(data, []byte(token)) {
			t.Fatal("credential in response")
		}
		return result
	}
	mcp := func(token, method string, params payload, status int) payload {
		t.Helper()
		resp := post(token, "mcp", payload{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}, status)
		if status != 200 {
			return nil
		}
		out := resp["result"].(payload)
		if method == "tools/call" {
			return out["structuredContent"].(payload)
		}
		return out
	}
	call := func(token, name string, args payload, status int) payload {
		t.Helper()
		return mcp(token, "tools/call", payload{"name": name, "arguments": args}, status)
	}
	confirm := func(a *auth.IssuedAgent) {
		t.Helper()
		post(f.session, "connections", payload{"connectionId": a.Connection.ConnectionId, "generation": a.Connection.Generation}, 200)
	}
	query := payload{"query": "GB"}
	titles := func(out payload, want ...string) {
		t.Helper()
		var got []string
		for _, item := range out["standards"].([]any) {
			got = append(got, item.(payload)["title"].(string))
		}
		if !slices.Equal(got, want) || int(out["total"].(float64)) != len(got) || int(out["visibleFiles"].(float64)) != len(got) {
			t.Fatal("unexpected visibility", got)
		}
	}
	titles(post(f.session, "workbench", payload{"name": "search_standard", "arguments": query}, 200), "甲", "乙", "丁")
	if entry != "" {
		res, err := client.Get(base + "/workbench")
		check(t, err)
		res.Body.Close()
		if res.Request.URL.Path != "/armory/iam/" || res.StatusCode != 200 {
			t.Fatal("legacy workbench not protected")
		}
		post(f.session, "/api/preview/search", payload{"query": "限定正文"}, 200)
		post(f.session, "/api/preview/search", payload{"query": "限定正文", "company": "B"}, 400)
	}
	if cloud != nil {
		for _, pair := range [][2]string{
			{"UPDATE arcknowledge.content_node SET position=12 WHERE key='1clause'", "UPDATE arcknowledge.content_node SET position=0 WHERE key='1clause'"},
			{"UPDATE arcknowledge.content_revision SET organization='other' WHERE id=$1", "UPDATE arcknowledge.content_revision SET organization='test' WHERE id=$1"},
			{"DELETE FROM arcknowledge.content_commit WHERE revision=$1", "INSERT INTO arcknowledge.content_commit VALUES($1)"},
			{"UPDATE arcknowledge.catalog_file SET replacement=gen_random_uuid() WHERE id=$1", "UPDATE arcknowledge.catalog_file SET replacement=NULL WHERE id=$1"},
		} {
			execSQL := func(query string) {
				var args []any
				if strings.Contains(query, "$1") {
					args = append(args, editions[0]["revision"])
				}
				_, err := cloud.Exec(query, args...)
				check(t, err)
			}
			execSQL(pair[0])
			titles(post(f.session, "workbench", payload{"name": "search_standard", "arguments": query}, 200), "乙", "丁")
			execSQL(pair[1])
		}
	}
	first, second := f.issue(t, readTools, nil), f.issue(t, readTools, nil)
	inspect := func() payload {
		return post(f.session, "connections", payload{"connectionId": first.Connection.ConnectionId, "generation": 1, "inspectOnly": true}, 200)
	}
	if inspect()["reason"] != "pending_confirmation" {
		t.Fatal("scope lookup activated the connection")
	}
	mcp(first.Token, "tools/list", payload{}, 403)
	for _, a := range []*auth.IssuedAgent{first, second} {
		confirm(a)
		mcp(a.Token, "initialize", payload{"protocolVersion": "2025-11-25"}, 200)
		if len(mcp(a.Token, "tools/list", payload{}, 200)["tools"].([]any)) != 8 {
			t.Fatal("incomplete discovery")
		}
		titles(call(a.Token, "search_standard", query, 200), "甲", "丁")
	}
	if info := inspect(); info["visibleFiles"] != float64(2) || info["enabled"] != true {
		t.Fatal("scope lookup ignored model gate")
	}
	limited := f.issue(t, []string{"search_standard"}, []string{"4"})
	confirm(limited)
	titles(call(limited.Token, "search_standard", query, 200), "丁")
	if len(mcp(limited.Token, "tools/list", payload{}, 200)["tools"].([]any)) != 1 {
		t.Fatal("tool ceiling")
	}
	call(limited.Token, "read_basis", payload{"citationId": strings.Repeat("x", 20)}, 403)
	call(first.Token, "publish", payload{}, 403)
	call(first.Token, "search_basis", payload{"query": "secret_question", "companyId": "B"}, 400)
	mcp(f.session, "tools/list", payload{}, 401)
	post(first.Token, "workbench", payload{}, 401)
	secret := payload{"query": "限定正文"}
	hits := call(first.Token, "search_basis", secret, 200)
	if call(first.Token, "search_basis", secret, 200)["cached"] != true {
		t.Fatal("cache not exercised")
	}
	refs := map[string]string{}
	for _, h := range hits["hits"].([]any) {
		node := h.(payload)
		refs[node["standard"].(payload)["id"].(string)] = node["citationId"].(string)
	}
	if len(refs) != 2 || refs["1"] == "" || refs["4"] == "" {
		t.Fatal("hidden node reached retrieval")
	}
	table := call(first.Token, "search_table", secret, 200)
	if len(table["hits"].([]any)) != 2 {
		t.Fatal("table search scope")
	}
	ref := payload{"citationId": refs["1"]}
	for _, tool := range []string{"read_basis", "trace_basis", "get_original_page"} {
		call(first.Token, tool, ref, 200)
	}
	call(first.Token, "compare_editions", payload{"left": refs["1"], "right": refs["4"]}, 200)
	call(first.Token, "verify_basis", payload{"items": []payload{{"id": "sample", "claim": "secret_claim", "citationIds": []string{refs["1"]}}}}, 200)
	call(second.Token, "read_basis", ref, 403)
	post(f.session, "workbench", payload{"name": "read_basis", "arguments": ref}, 403)
	state, err := sql.Open("sqlite3", filepath.Join(dir, "state.sqlite"))
	check(t, err)
	defer state.Close()
	var reason string
	check(t, state.QueryRow("SELECT reason FROM knowledge_exclusion WHERE request_id=? AND edition_id='2'", hits["requestId"]).Scan(&reason))
	if reason != "model_not_permitted" {
		t.Fatal("missing exclusion reason")
	}
	if script := os.Getenv("ARCKNOWLEDGE_BROWSER_TEST"); script != "" {
		browser := exec.Command("node", script, base+"/armory/iam/")
		browser.Stdout, browser.Stderr = os.Stdout, os.Stderr
		check(t, browser.Run())
	}
	oldManifest, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	check(t, err)
	editions[0]["modelAllowed"] = false
	save([]string{"1", "4"})
	call(first.Token, "read_basis", ref, 403)
	titles(call(first.Token, "search_standard", query, 200), "丁")
	check(t, os.WriteFile(filepath.Join(dir, "manifest.json"), oldManifest, 0600))
	call(first.Token, "read_basis", ref, 409)
	editions[0]["modelAllowed"] = true
	save([]string{"1", "3"})
	partial := post(f.session, "preview", payload{}, 200)
	if len(partial["standards"].([]any)) != 1 {
		t.Fatal("preview did not narrow")
	}
	post(f.session, "publish", payload{"requestId": "p"}, 403)
	save([]string{"1", "4"})
	post(f.session, "publish", payload{"requestId": "p", "preview": partial["preview"]}, 409)
	publish := payload{"requestId": "p", "preview": post(f.session, "preview", payload{}, 200)["preview"]}
	changeAtDelegation.Store(true)
	post(f.session, "publish", publish, 409)
	if taskChecks.Load() != 0 {
		t.Fatal("stale preview reached worker")
	}
	publish["preview"] = post(f.session, "preview", payload{}, 200)["preview"]
	failAt.Store(2)
	post(f.session, "publish", publish, 503)
	if taskChecks.Load() != 2 {
		t.Fatal("missing final task check")
	}
	_, err = state.Exec(`CREATE TRIGGER fail_write BEFORE INSERT ON knowledge_receipt BEGIN SELECT RAISE(ABORT, 'retry'); END`)
	check(t, err)
	post(f.session, "publish", publish, 503)
	if taskChecks.Load() != 6 {
		t.Fatal("retry did not recheck task at claim and commit")
	}
	_, err = state.Exec("DROP TRIGGER fail_write")
	check(t, err)
	var count int
	check(t, state.QueryRow("SELECT count(*) FROM knowledge_receipt").Scan(&count))
	if count != 0 {
		t.Fatal("receipt written during failure")
	}
	for i := 0; i < 2; i++ {
		out := post(f.session, "publish", publish, 200)
		if out["replayed"] != (i == 1) {
			t.Fatal("duplicate receipt")
		}
	}
	change.Store(2)
	call(first.Token, "search_basis", secret, 409)
	call(first.Token, "read_basis", ref, 403)
	offline.Store(true)
	call(first.Token, "search_basis", secret, 503)
	offline.Store(false)
	_, err = f.RevokeAgent(f.alice, &pb.RevokeAgentRequest{Input: &auth.RevokeAgentInput{ConnectionId: first.Connection.ConnectionId}})
	check(t, err)
	call(first.Token, "read_basis", ref, 401)
	titles(call(second.Token, "search_standard", query, 200), "甲", "丁")
	prior := call(second.Token, "search_basis", secret, 200)["hits"].([]any)[0].(payload)["citationId"]
	r := &auth.IssueAgentInput{Application: "docs", Environment: "prod", EmployeeId: "Aalice", RequestId: rand.Text(), ConnectionId: second.Connection.ConnectionId, Generation: 1, OverlapSeconds: 600}
	r.Proof = agentProof(t, f.enterprise, f.alice, "rotate_agent", r.ConnectionId, "Aalice")
	renewed, err := f.RotateAgent(f.alice, &pb.RotateAgentRequest{Input: r})
	check(t, err)
	mcp(renewed.Token, "tools/list", payload{}, 403)
	confirm(renewed)
	call(second.Token, "read_basis", payload{"citationId": prior}, 200)
	call(renewed.Token, "read_basis", payload{"citationId": prior}, 403)
	titles(call(renewed.Token, "search_standard", query, 200), "甲", "丁")
	agentChange(t, f.enterprise, false)
	agentChange(t, f.enterprise, true)
	mcp(second.Token, "tools/list", payload{}, 401)
	mcp(limited.Token, "tools/list", payload{}, 401)
	mcp(renewed.Token, "tools/list", payload{}, 401)
	// Restore membership with a new credential. A deny must remove a tool
	// from discovery and from direct execution without invalidating other tools.
	fresh := f.issue(t, readTools, nil)
	confirm(fresh)
	const resource = "system:knowledge.docs"
	_, err = f.CreatePolicy(f.admin, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "no-table", Domain: "d1", Effect: auth.Policy_EFFECT_DENY, Permissions: []*auth.Permission{{Resource: resource, Action: "search_table"}}}})
	check(t, err)
	_, err = f.CreateRole(f.admin, &pb.CreateRoleRequest{Role: &auth.Role{Id: "restrict", Domain: "d1", PolicyIds: []string{"no-table"}}})
	check(t, err)
	b := binding("A", "alice")
	b.Binding.RoleId, b.Binding.Resource = "restrict", resource
	_, err = f.CreateBinding(f.admin, b)
	check(t, err)
	if len(mcp(fresh.Token, "tools/list", payload{}, 200)["tools"].([]any)) != 7 {
		t.Fatal("deny missing in discovery")
	}
	call(fresh.Token, "search_table", secret, 403)
	prior = call(fresh.Token, "search_basis", secret, 200)["hits"].([]any)[0].(payload)["citationId"]
	var current auth.Assignment
	check(t, f.m.DB.First(&current, "id=?", "Aalicejob").Error)
	current.EndTime = core.FromTime(time.Now().Add(-time.Second))
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: &current})
	check(t, err)
	call(fresh.Token, "read_basis", payload{"citationId": prior}, 403)
	call(fresh.Token, "search_basis", secret, 403)
	check(t, state.Close())
	audit, err := os.ReadFile(filepath.Join(dir, "state.sqlite"))
	check(t, err)
	for _, secret := range []string{"限定正文", "secret_claim", first.Token, second.Token, f.key, f.session} {
		if bytes.Contains(audit, []byte(secret)) {
			t.Fatal("sensitive audit or state")
		}
	}
}
