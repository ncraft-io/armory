package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/file"
	pb "github.com/ncraft-io/armory/go/pkg/armory/file/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/storage"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/svc"
	"github.com/ncraft-io/armory/service-go/pkg/file-service/util"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/fileaccess"
	nhttp "github.com/ncraft-io/ncraft/go/pkg/gokit/transport/http"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func recordDenied() error { return core.NewPermissionDeniedError("restricted file unavailable") }

// Record mode is a separate deployment. Even a legacy whole-resource grant
// cannot fetch by storage key or upload into this read-only root.
func newRecordService(ctx context.Context, cfg *util.Config) (*fileServer, error) {
	r := cfg.Records
	invalid := errors.New("invalid record file configuration")
	if cfg.Provider != "records" || cfg.StaticProviderConfig != nil || cfg.S3ProviderConfig != nil || cfg.RootUrl != "" || r == nil ||
		!filepath.IsAbs(r.Root) || r.Domain == "" || r.Application == "" || r.Environment == "" || r.Audience == "" {
		return nil, invalid
	}
	dir, err := os.Stat(r.Root)
	if err != nil || !dir.IsDir() {
		return nil, invalid
	}
	if err := checkRecordContract(); err != nil {
		return nil, err
	}
	backend, err := storage.New(ctx, &util.Config{Provider: "local", StaticProviderConfig: &util.StaticProviderConfig{Root: r.Root}})
	if err != nil {
		return nil, err
	}
	deployment := *r
	return &fileServer{records: &deployment, store: backend}, nil
}

func checkRecordContract() error {
	for _, purpose := range []string{fileaccess.Preview, fileaccess.Download} {
		mapping, caps, ok := svc.IAMDataRequirements(purpose + "_file")
		if !ok || !fileaccess.Supports(purpose, mapping, caps) {
			return errors.New("unsupported file delivery requirements")
		}
	}
	// Static allowlist covers the exact response projection. A schema upgrade
	// cannot publish a new field until the adapter is reviewed.
	type field struct {
		name  protoreflect.Name
		alias string
		kind  protoreflect.Kind
	}
	expected := []field{
		{"record_id", "recordId", protoreflect.StringKind}, {"version", "version", protoreflect.Int64Kind},
		{"media_type", "mediaType", protoreflect.StringKind}, {"size", "size", protoreflect.Int64Kind},
		{"url", "url", protoreflect.StringKind}, {"content", "content", protoreflect.BytesKind},
	}
	for _, m := range []protoreflect.ProtoMessage{&pb.PreviewFileRequest{}, &pb.DownloadFileRequest{}, &file.RecordContent{}} {
		fields := m.ProtoReflect().Descriptor().Fields()
		want := expected
		if _, content := m.(*file.RecordContent); !content {
			want = want[:2]
		}
		if fields.Len() != len(want) {
			return errors.New("unmapped file field")
		}
		for i, f := range want {
			got := fields.ByNumber(protoreflect.FieldNumber(i + 1))
			if got == nil || got.Name() != f.name || got.JSONName() != f.alias || got.Kind() != f.kind || got.IsList() || got.IsMap() {
				return errors.New("unknown file field type")
			}
		}
	}
	return nil
}

type fileCallKey struct{}
type fileCall struct {
	service *fileServer
	manager *authing.Manager
	grant   fileaccess.Decision
}

// One slot per verified request. No mutable manager or decision cache is
// shared by callers. Both HTTP and gRPC enter through this generated gate.
func (s *fileServer) recordEnforcement(m *authing.Manager) (*credential.Enforcement, error) {
	rules, err := m.Enforcement(s.resolveRecord)
	if err != nil {
		return nil, err
	}
	verify := rules.Verify
	rules.Verify = func(ctx context.Context, method credential.Method, req any) (context.Context, error) {
		verified, err := verify(ctx, method, req)
		if err != nil || method.Access != "resolver" {
			return verified, err
		}
		return context.WithValue(verified, fileCallKey{}, &fileCall{manager: m, service: s}), nil
	}
	return rules, nil
}

func (s *fileServer) resolveRecord(ctx context.Context, m *authing.Manager, rule string, request any) error {
	invocation, _ := ctx.Value(fileCallKey{}).(*fileCall)
	cfg := s.records
	if cfg == nil || invocation == nil || invocation.manager != m || invocation.service != s {
		return recordDenied()
	}
	p, err := authing.Current(ctx)
	if err != nil {
		return err
	}
	if cfg.Domain != p.User.Domain || cfg.Application != p.Session.Application || cfg.Environment != p.Session.Environment || cfg.Audience != p.Session.Audience {
		return recordDenied()
	}
	if r, ok := nhttp.RequestFromContext(ctx); ok && r.URL.RawQuery != "" {
		return recordDenied()
	}
	var target fileaccess.Target
	switch in := request.(type) {
	case *pb.PreviewFileRequest:
		if in == nil || len(in.ProtoReflect().GetUnknown()) != 0 {
			return recordDenied()
		}
		target = fileaccess.Target{RecordID: in.RecordId, Version: in.Version, Purpose: fileaccess.Preview}
	case *pb.DownloadFileRequest:
		if in == nil || len(in.ProtoReflect().GetUnknown()) != 0 {
			return recordDenied()
		}
		target = fileaccess.Target{RecordID: in.RecordId, Version: in.Version, Purpose: fileaccess.Download}
	default:
		return recordDenied()
	}
	if rule != "file."+target.Purpose {
		return recordDenied()
	}
	invocation.grant, err = m.ResolveFile(ctx, target)
	return err
}

func (s *fileServer) PreviewFile(ctx context.Context, in *pb.PreviewFileRequest) (*file.RecordContent, error) {
	return s.serveRecord(ctx, fileaccess.Target{RecordID: in.GetRecordId(), Version: in.GetVersion(), Purpose: fileaccess.Preview})
}

func (s *fileServer) DownloadFile(ctx context.Context, in *pb.DownloadFileRequest) (*file.RecordContent, error) {
	return s.serveRecord(ctx, fileaccess.Target{RecordID: in.GetRecordId(), Version: in.GetVersion(), Purpose: fileaccess.Download})
}

func (s *fileServer) serveRecord(ctx context.Context, target fileaccess.Target) (*file.RecordContent, error) {
	call, _ := ctx.Value(fileCallKey{}).(*fileCall)
	if call == nil || s.records == nil || call.service != s || call.grant.Target != target {
		return nil, recordDenied()
	}
	if _, ok := nhttp.RequestFromContext(ctx); ok {
		// Do not populate metadata before the encoder performs the final
		// checks. Discarded/replaced endpoint responses convey nothing.
		response := &file.RecordContent{}
		// The encoder receives the pre-endpoint context. Capture the verified one
		// for the checks performed when the bound writer actually runs.
		writer := &recordWriter{ctx: ctx, call: call}
		if err := nhttp.BindResponseWriter(ctx, response, writer); err != nil {
			return nil, err
		}
		return response, nil
	}
	content, err := call.read(ctx)
	if err != nil {
		return nil, err
	}
	return call.response(content), nil
}

func (c *fileCall) response(data []byte) *file.RecordContent {
	t, obj := c.grant.Target, c.grant.Object
	return &file.RecordContent{RecordId: t.RecordID, Version: t.Version, Size: obj.Size, MediaType: obj.MediaType, Content: data,
		Url: fmt.Sprintf("/armory/file/v1/records/%s/versions/%d/%s", t.RecordID, t.Version, t.Purpose)}
}

func (c *fileCall) read(ctx context.Context) ([]byte, error) {
	content, err := fileaccess.Read(ctx, c.grant, func(ctx context.Context, phase fileaccess.Phase) (fileaccess.Decision, error) {
		switch phase {
		case fileaccess.BeforeOpen:
			return c.manager.ResolveFile(ctx, c.grant.Target)
		case fileaccess.BeforeDelivery:
			return c.manager.ConfirmFile(ctx, c.grant)
		default:
			return fileaccess.Decision{}, recordDenied()
		}
	}, func(ctx context.Context, object fileaccess.Object) (io.ReadCloser, error) {
		r, _, err := c.service.store.Open(ctx, object.SHA256)
		return r, err
	})
	if err != nil && c.manager.RecordFileFailure(ctx, c.grant, err) != nil {
		return nil, core.NewUnavailableError("file audit unavailable")
	}
	return content, err
}

type recordWriter struct {
	ctx  context.Context
	call *fileCall
}

func (r *recordWriter) WriteHttpResponse(ctx context.Context, w http.ResponseWriter) error {
	req, ok := nhttp.RequestFromContext(ctx)
	original, _ := nhttp.RequestFromContext(r.ctx)
	if !ok || original != req || ctx.Err() != nil {
		return recordDenied()
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Request-ID", credential.RequestID(r.ctx))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	data, err := r.call.read(r.ctx)
	if err != nil {
		return credential.PublicError(err)
	}
	w.Header().Add("Vary", "Accept")
	// Generated HTTP clients request the typed response. Encode a fresh,
	// unbound pointer to keep standard envelopes without recursing.
	if req.Method == http.MethodGet && req.Header.Get("Accept") == "application/json" && req.Header.Get("Range") == "" {
		return svc.EncodeHTTPGenericResponse(ctx, w, r.call.response(data))
	}
	d := r.call.grant
	name := fmt.Sprintf("%s-%d-%s", d.Target.RecordID, d.Target.Version, d.Target.Purpose)
	w.Header().Set("Content-Type", d.Object.MediaType)
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	// Range and conditional requests operate only on these verified bytes.
	http.ServeContent(w, req, name, time.Time{}, bytes.NewReader(data))
	return nil
}
