package handlers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	fileclient "github.com/ncraft-io/armory/client-go/pkg/file-client"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/go/pkg/armory/file"
	pb "github.com/ncraft-io/armory/go/pkg/armory/file/v1"
	host "github.com/ncraft-io/armory/service-go/internal/file-server"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/svc"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/util"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/fileaccess"
	nhttp "github.com/ncraft-io/ncraft/go/pkg/gokit/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"gorm.io/gorm"
)

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRecordConfiguration(t *testing.T) {
	root := t.TempDir()
	records := &util.RecordConfig{Root: root, Domain: "d", Application: "case", Environment: "test", Audience: "archive"}
	for _, c := range []*util.Config{
		{Provider: "records"}, {Provider: "local", Records: records}, {Provider: "records", Records: records, RootUrl: "https://static.example.org"},
		{Provider: "records", Records: records, StaticProviderConfig: &util.StaticProviderConfig{Root: root}},
		{Provider: "records", Records: &util.RecordConfig{Root: root}},
	} {
		if _, err := handlers.NewServiceWithConfig(c); err == nil {
			t.Fatal("accepted ambiguous or incomplete deployment")
		}
	}
}

func TestFileRecordDelivery(t *testing.T) {
	const recordResource = "system:files.case"
	const original = "restricted full file"
	const crop = "public crop"
	const previewURL = "/armory/file/v1/records/A1/versions/1/preview"
	const downloadURL = "/armory/file/v1/records/A1/versions/1/download"
	root := t.TempDir()
	save := func(content string) fileaccess.Object {
		h := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
		ok(t, os.WriteFile(filepath.Join(root, h), []byte(content), 0600))
		return fileaccess.Object{SHA256: h, MediaType: "text/plain", Size: int64(len(content))}
	}
	part := save(crop)
	doc := authing.FileRecord{ID: "A1", Domain: "d", CompanyID: "A", ProjectID: "P", Application: "case", Environment: "test", Version: 1,
		ExpiresAt: time.Now().Add(time.Hour), ApplicableDisciplines: []string{"building", "structure"}, Preview: &part, Original: save(original), AllowDownload: true}
	m := testauth.New(t)
	// Grant the old API deliberately. The scoped deployment must still close
	// every raw-name path, regardless of WholeResourceActions.
	for _, action := range []string{"read", "write"} {
		m.Config.WholeResourceActions = append(m.Config.WholeResourceActions, authing.WholeResourceAction{Domain: "d", Company: "A", Application: "case", Environment: "test", Resource: "system:files", Action: action})
	}
	u := testauth.User(t, m, "alice", "d", false, true)
	personal := testauth.Token(t, m, u, "access")
	for _, row := range []any{
		&auth.IdentityDomain{Id: "d", Name: "d"},
		&auth.Application{Id: "case", Domain: "d", Name: "Record archive", Environment: "test", Audience: "archive", Service: "armory.file.v1.File", OwnerId: "manager"},
		&auth.Resource{Id: "system:files", Kind: "system", Domain: "d", Application: "case", Environment: "test", Actions: []string{"read", "write"}},
		&auth.Resource{Id: recordResource, Kind: "system", Domain: "d", Application: "case", Environment: "test", Actions: []string{"read", "preview", "download", "export"}},
		&auth.Policy{Id: "partial", Domain: "d", Revision: 1, Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{
			{Resource: recordResource, Action: "read"}, {Resource: recordResource, Action: "preview"}, {Resource: "system:files", Action: "*"}}},
		&auth.Policy{Id: "full", Domain: "d", Revision: 1, Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{
			{Resource: recordResource, Action: "download"}, {Resource: recordResource, Action: "export"}}},
		&auth.Role{Id: "viewer", Domain: "d", PolicyIds: []string{"partial"}},
		&auth.Role{Id: "exporter", Domain: "d", PolicyIds: []string{"full"}},
	} {
		ok(t, m.DB.Create(row).Error)
	}
	bind := func(company, role string) {
		ok(t, m.DB.Create(&auth.Binding{Id: company + role, Domain: "d", CompanyId: company, Application: "case", Environment: "test",
			SubjectType: "user", SubjectId: "alice", EmployeeId: company + "employee", Resource: "*", RoleId: role, RoleCeiling: []string{role}}).Error)
	}
	tokens := map[string]string{}
	for _, company := range []string{"A", "B"} {
		emp, dept, job := company+"employee", company+"team", company+"job"
		for _, row := range []any{
			&auth.OrgUnit{Id: company, Domain: "d", CompanyId: company, Kind: "company"},
			&auth.OrgUnit{Id: dept, Domain: "d", CompanyId: company, Kind: "department", ParentId: company},
			&auth.Employee{Id: emp, Domain: "d", CompanyId: company, UserId: "alice"},
			&auth.Position{Id: job, Domain: "d", CompanyId: company, DepartmentId: dept},
			&auth.Assignment{Id: company + "main", Domain: "d", CompanyId: company, DepartmentId: dept, EmployeeId: emp, PositionId: job, IsPrimary: true, StartTime: core.FromTime(time.Now().Add(-time.Hour))},
			&auth.Admission{Id: company + "allow", Domain: "d", CompanyId: company, Application: "case", Environment: "test", SubjectType: "company", SubjectId: company},
		} {
			ok(t, m.DB.Create(row).Error)
		}
		bind(company, "viewer")
		ok(t, m.DB.Transaction(func(tx *gorm.DB) error {
			return authing.SyncQualification(tx, authing.Qualification{
				Domain: "d", CompanyID: company, EmployeeID: emp, Application: "case", Environment: "test", Revision: 1, ExpiresAt: time.Now().Add(time.Hour),
				ProjectIDs: []string{"P"}, Disciplines: []string{"structure"},
			})
		}))
		verified, err := m.Authenticate(testauth.Context(personal), false)
		ok(t, err)
		actor, err := authing.Current(verified)
		ok(t, err)
		session, err := m.IssueSession(m.DB, u, "access", authing.Scope{CompanyID: company, EmployeeID: emp, Application: "case", Environment: "test", Audience: "archive", Service: "armory.file.v1.File"}, actor.Session.Proof, "")
		ok(t, err)
		tokens[company] = session.Token
	}
	publish := func(records ...authing.FileRecord) error {
		raw, err := jsoniter.Marshal(map[string]any{"contract": fileaccess.Contract, "records": records})
		ok(t, err)
		return authing.ImportFileRecords(m.DB, raw)
	}
	bad := doc
	bad.ID = "bad"
	bad.Preview = &doc.Original
	if publish(doc, bad) == nil {
		t.Fatal("preview used original")
	}
	if err := authing.ImportFileRecords(m.DB, []byte(`{"contract":"file.records.v1","records":[{"id":"a","newPermit":true}]}`)); err == nil {
		t.Fatal("unknown data field")
	}
	foreign := doc
	foreign.CompanyID, foreign.ID = "B", "B1"
	other := doc
	other.ProjectID, other.ID = "Q", "P2"
	wrong := doc
	wrong.ID, wrong.ApplicableDisciplines = "Z9", []string{"water"}
	ok(t, publish(doc, foreign, other, wrong))
	if publish(doc) == nil {
		t.Fatal("replayed version")
	}

	server, err := handlers.NewServiceWithConfig(&util.Config{Provider: "records", Records: &util.RecordConfig{Root: root, Domain: "d", Application: "case", Environment: "test", Audience: "archive"}})
	ok(t, err)
	options := map[string]any{"security": m}
	_, err = svc.BindIAM(server, options)
	ok(t, err)
	ep := host.NewEndpoints(options, server)
	router := mux.NewRouter()
	svc.RegisterHttpHandler(router, ep, nil, log.NewNopLogger())
	request := func(token, method, path, byteRange string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if byteRange != "" {
			r.Header.Set("Range", byteRange)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, want)
		}
		if want >= 400 && (w.Header().Get("Content-Range") != "" || bytes.Contains(w.Body.Bytes(), []byte(original)) || bytes.Contains(w.Body.Bytes(), []byte(crop))) {
			t.Fatal("leaked object bytes")
		}
		return w
	}
	a, b := tokens["A"], tokens["B"]
	caller, err := m.Authenticate(testauth.Context(a), false)
	ok(t, err)
	decision, err := m.Decide(caller, recordResource, "read")
	ok(t, err)
	if decision.Allowed || decision.Reason != "data_scope_required" {
		t.Fatal("downgraded to a flat grant")
	}
	request("", "GET", previewURL, "", 401)
	request(personal, "GET", previewURL, "", 403)
	request(a, "GET", previewURL+"?company_id=B", "", 403)
	request(a, "GET", strings.Replace(previewURL, "/1/", "/2/", 1), "", 403)
	for _, id := range []string{"B1", "P2", "Z9"} {
		request(a, "GET", strings.Replace(previewURL, "A1", id, 1), "", 403)
	}
	request(b, "GET", previewURL, "", 403)
	request(b, "GET", strings.Replace(previewURL, "A1", "B1", 1), "", 200)
	for _, method := range []string{"GET", "HEAD"} {
		request(a, method, downloadURL, "bytes=0-3", 403)
		request(a, method, "/armory/file/v1/files/"+doc.Original.SHA256, "", 403)
	}
	if w := request(a, "GET", previewURL, "", 200); w.Body.String() != crop || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("X-Request-ID") == "" {
		t.Fatal("preview content or headers")
	}
	if w := request(a, "HEAD", previewURL, "", 200); w.Body.Len() != 0 || w.Header().Get("Content-Length") != fmt.Sprint(len(crop)) {
		t.Fatal("preview HEAD scope")
	}
	if w := request(a, "GET", previewURL, "bytes=0-5", 206); w.Body.String() != "public" || w.Header().Get("Content-Range") != "bytes 0-5/11" {
		t.Fatal("preview Range scope")
	}

	listener := bufconn.Listen(1 << 20)
	rpc := grpc.NewServer()
	pb.RegisterFileServer(rpc, svc.MakeGRPCServer(ep, nil, log.NewNopLogger()))
	go func() { _ = rpc.Serve(listener) }()
	t.Cleanup(func() { rpc.Stop(); _ = listener.Close() })
	conn, err := grpc.NewClient("passthrough:///records", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	ok(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewFileClient(conn)
	ctx := metadata.NewOutgoingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+a))
	preview := &pb.PreviewFileRequest{RecordId: doc.ID, Version: 1}
	download := &pb.DownloadFileRequest{RecordId: doc.ID, Version: 1}
	httpService := httptest.NewServer(router)
	defer httpService.Close()
	typed, err := fileclient.NewHttpClient(httpService.URL, fileclient.CtxValuesToSend("Authorization"))
	ok(t, err)
	typedCtx := context.WithValue(t.Context(), "Authorization", "Bearer "+a)
	partial, err := typed.PreviewFile(typedCtx, preview)
	ok(t, err)
	if partial.Url != previewURL || string(partial.Content) != crop || partial.RecordId != "A1" {
		t.Fatal("generated HTTP client projection")
	}
	if _, err := typed.DownloadFile(typedCtx, download); err == nil {
		t.Fatal("generated client bypassed download gate")
	}
	delivered, err := client.PreviewFile(ctx, preview)
	ok(t, err)
	if string(delivered.Content) != crop || delivered.Url != previewURL || delivered.Size != part.Size {
		t.Fatal("preview link or bytes")
	}
	if _, err := client.DownloadFile(ctx, download); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	if _, err := client.GetFile(ctx, &pb.GetFileRequest{Name: doc.Original.SHA256}); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	if _, err := client.CreateFile(ctx, &pb.CreateFileRequest{File: &file.BinaryFile{Name: doc.Original.SHA256, Content: []byte(crop)}}); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	unsupported := &pb.PreviewFileRequest{RecordId: doc.ID, Version: 1}
	unsupported.ProtoReflect().SetUnknown([]byte{0x18, 1})
	if _, err := client.PreviewFile(ctx, unsupported); status.Code(err) != codes.PermissionDenied {
		t.Fatal("accepted unregistered field", err)
	}
	// Only the original exists in storage. Render the published rectangle,
	// then perform Range and HEAD against its pinned output.
	img := image.NewRGBA(image.Rect(0, 0, 3, 1))
	img.Set(0, 0, color.Black)
	img.Set(1, 0, color.White)
	var encoded bytes.Buffer
	ok(t, png.Encode(&encoded, img))
	regional := doc
	regional.ID = "R1"
	regional.PreviewRegion = &fileaccess.Region{X: 1, Width: 1, Height: 1}
	regional.Original = save(encoded.String())
	regional.Original.MediaType = "image/png"
	rendered, err := fileaccess.RenderPreview(encoded.Bytes(), "image/png", *regional.PreviewRegion)
	ok(t, err)
	regional.Preview = &fileaccess.Object{MediaType: "image/png", Size: int64(len(rendered)), SHA256: fmt.Sprintf("%x", sha256.Sum256(rendered))}
	ok(t, publish(regional))
	regionURL := strings.Replace(previewURL, "A1", "R1", 1)
	if got := request(a, "GET", regionURL, "", 200); !bytes.Equal(got.Body.Bytes(), rendered) {
		t.Fatal("unexpected server-side preview")
	}
	if got := request(a, "GET", regionURL, "bytes=0-8", 206); !bytes.Equal(got.Body.Bytes(), rendered[:9]) {
		t.Fatal("preview range")
	}
	if got := request(a, "HEAD", regionURL, "", 200); got.Header().Get("Content-Length") != fmt.Sprint(len(rendered)) {
		t.Fatal("preview length")
	}
	request(b, "GET", regionURL, "", 403)
	request(a, "GET", strings.Replace(downloadURL, "A1", "R1", 1), "", 403)
	regional.Version++
	regional.PreviewRegion.X = 0
	ok(t, publish(regional))
	request(a, "GET", strings.Replace(regionURL, "/1/", "/2/", 1), "", 503)

	bind("A", "exporter")
	httpFull, err := typed.DownloadFile(typedCtx, download)
	ok(t, err)
	if string(httpFull.Content) != original || httpFull.Url != downloadURL {
		t.Fatal("generated HTTP client download")
	}
	full, err := client.DownloadFile(ctx, download)
	ok(t, err)
	if string(full.Content) != original || full.Url != downloadURL {
		t.Fatal("download link or bytes")
	}
	if w := request(a, "GET", full.Url, "bytes=0-9", 206); w.Body.String() != "restricted" {
		t.Fatal("original Range")
	}
	request(b, "GET", full.Url, "", 403)

	// Rotate the record after middleware has accepted it but before the
	// transport opens its writer. No old bytes or length must be released.
	r := httptest.NewRequest(http.MethodGet, full.Url, nil)
	r.Header.Set("Authorization", "Bearer "+a)
	httpCtx := nhttp.RequestToContext(t.Context(), r)
	pending, err := ep.DownloadFile(httpCtx, download)
	ok(t, err)
	doc.Version = 2
	doc.AllowDownload = false
	ok(t, publish(doc))
	w := httptest.NewRecorder()
	if err := svc.EncodeHTTPGenericResponse(httpCtx, w, pending); err == nil || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "" {
		t.Fatal("stale writer")
	}
	request(a, "GET", full.Url, "", 403)
	request(a, "GET", delivered.Url, "", 403)
	request(a, "GET", strings.Replace(downloadURL, "/1/", "/2/", 1), "", 403)
	latest := strings.Replace(previewURL, "/1/", "/2/", 1)
	request(a, "GET", latest, "", 200)
	ok(t, os.WriteFile(filepath.Join(root, part.SHA256), []byte(original), 0600))
	request(a, "HEAD", latest, "", 503)
	request(a, "GET", latest, "bytes=0-1", 503)
	save(crop)
	doc.Version = 3
	doc.Disabled = true
	ok(t, publish(doc))
	request(a, "GET", latest, "", 403)
	doc.Version = 2
	doc.Disabled = false
	if publish(doc) == nil {
		t.Fatal("tombstone reactivated")
	}
	var count int64
	ok(t, m.DB.Model(&authing.AuditEvent{}).Where("operation=? AND target_id=? AND outcome=?", "download_file", "A1/1", "denied").Count(&count).Error)
	if count == 0 {
		t.Fatal("missing failed writer audit")
	}
}
