package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	client "github.com/ncraft-io/armory/client-go/pkg/unitable-client"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
	"google.golang.org/protobuf/proto"
)

// Round-trip explicit presence through generated client and server codecs.
// Legacy clients can still use a body's exact keys when the mask is absent.
func TestWriteMaskTransport(t *testing.T) {
	ctx := t.Context()
	var row core.Object
	if err := jsoniter.UnmarshalFromString(`{"count":0,"active":false,"title":"","tag":null,"child":{"value":0}}`, &row); err != nil {
		t.Fatal(err)
	}
	for _, mask := range []*core.FieldMask{nil, core.NewFieldMask("count,active,title,tag,child.value")} {
		for _, batch := range []bool{false, true} {
			single := &pb.UpdateRowRequest{Database: "d", Table: "t", Id: "1", Row: &row, UpdateMask: mask}
			many := &pb.BatchUpdateRowsRequest{Database: "d", Table: "t", Rows: []*core.Object{&row, &row}, UpdateMask: mask}
			var req proto.Message = single
			encode, decode, grpcDecode := client.EncodeHTTPUpdateRowZeroRequest, svc.DecodeHTTPUpdateRowZeroRequest, svc.DecodeGRPCUpdateRowRequest
			if batch {
				req = many
				encode, decode, grpcDecode = client.EncodeHTTPBatchUpdateRowsZeroRequest, svc.DecodeHTTPBatchUpdateRowsZeroRequest, svc.DecodeGRPCBatchUpdateRowsRequest
			}
			r := httptest.NewRequest(http.MethodPut, "http://localhost/", nil)
			if err := encode(ctx, r, req); err != nil {
				t.Fatal(err)
			}
			r = mux.SetURLVars(r, map[string]string{"database": "d", "table": "t", "id": "1"})
			if masks, ok := r.URL.Query()["update_mask"]; ok != (mask != nil) || ok && !slices.Equal(masks, []string{mask.Format()}) {
				t.Fatal("client mask mismatch", masks)
			}
			actual, err := decode(ctx, r)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := proto.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			remote := req.ProtoReflect().New().Interface()
			if err := proto.Unmarshal(raw, remote); err != nil {
				t.Fatal(err)
			}
			rpc, err := grpcDecode(ctx, remote)
			if err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(req, actual.(proto.Message)) || !proto.Equal(req, rpc.(proto.Message)) {
				t.Fatalf("mask, null, nested or zero value changed: HTTP %v RPC %v", actual, rpc)
			}
		}
	}
}
func TestWriteMaskAmbiguity(t *testing.T) {
	for _, bad := range []string{"update_mask=", "update_mask=id&update_mask=title", "update_mask=id,,title", "update_mask=title,title", "updateMask=id", "update_mask.paths=id", "update_mask=parent%7Bchild", "update_mask=parent..child"} {
		for _, batch := range []bool{false, true} {
			body, decode := `{"title":"example"}`, svc.DecodeHTTPUpdateRowZeroRequest
			if batch {
				body, decode = "["+body+"]", svc.DecodeHTTPBatchUpdateRowsZeroRequest
			}
			r := httptest.NewRequest(http.MethodPut, "http://localhost/?"+bad, strings.NewReader(body))
			if _, err := decode(t.Context(), r); !core.IsInvalidArgumentError(err) {
				t.Errorf("accepted %s for batch=%v", bad, batch)
			}
		}
	}
}

func TestDeleteVersionTransport(t *testing.T) {
	const revision int64 = 9007199254740993
	for _, req := range []proto.Message{
		&pb.DeleteRowRequest{Database: "d", Table: "t", Id: "a", Revision: revision},
		&pb.BatchDeleteRowsRequest{Database: "d", Table: "t", Ids: []string{"a"}, Revisions: []int64{revision}},
		&pb.BatchDeleteRowsRequest{Database: "d", Table: "t", Ids: []string{"b", "a"}, Revisions: []int64{2, revision}},
	} {
		encode, decode, grpcDecode := client.EncodeHTTPDeleteRowZeroRequest, svc.DecodeHTTPDeleteRowZeroRequest, svc.DecodeGRPCDeleteRowRequest
		if _, ok := req.(*pb.BatchDeleteRowsRequest); ok {
			encode, decode, grpcDecode = client.EncodeHTTPBatchDeleteRowsZeroRequest, svc.DecodeHTTPBatchDeleteRowsZeroRequest, svc.DecodeGRPCBatchDeleteRowsRequest
		}
		ctx := t.Context()
		r := httptest.NewRequest(http.MethodDelete, "http://localhost/", nil)
		if err := encode(ctx, r, req); err != nil {
			t.Fatal(err)
		}
		r = mux.SetURLVars(r, map[string]string{"database": "d", "table": "t", "id": "a"})
		actual, err := decode(ctx, r)
		if err != nil {
			t.Fatalf("decode %s: %v", r.URL.RawQuery, err)
		}
		raw, err := proto.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		remote := req.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(raw, remote); err != nil {
			t.Fatal(err)
		}
		rpc, err := grpcDecode(ctx, remote)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(req, actual.(proto.Message)) || !proto.Equal(req, rpc.(proto.Message)) {
			t.Fatalf("ID/revision pairs changed: HTTP %v RPC %v", actual, rpc)
		}
	}
}
