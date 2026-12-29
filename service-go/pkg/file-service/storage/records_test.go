package storage

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ncraft-io/armory/service-go/pkg/file-service/util"
)

func TestReadOnlyRecords(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test-only")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-only")
	t.Setenv("AWS_SESSION_TOKEN", "")
	key := strings.Repeat("a", 64)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != "GET" && r.Method != "HEAD") || r.URL.Path != "/store/private/"+key || r.Header.Get("Authorization") == "" {
			t.Error("unexpected storage operation")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("ETag", `"fixture"`)
		http.ServeContent(w, r, "sample", time.Unix(1700000000, 0), bytes.NewReader([]byte("verified")))
	}))
	defer endpoint.Close()
	for _, vendor := range []string{"minio", "s3"} {
		cfg := &util.RecordConfig{Objects: &util.S3ProviderConfig{Vendor: vendor, Endpoint: endpoint.URL, Region: "test", BucketName: "store", Prefix: "private"}}
		store, err := RecordStore(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !errors.Is(store.Write(t.Context(), key, nil, ""), fs.ErrPermission) {
			t.Fatal("record store is writable")
		}
		if _, _, err := store.Open(t.Context(), "../file"); err == nil {
			t.Fatal("arbitrary key")
		}
		stream, _, err := store.Open(t.Context(), key)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil || string(data) != "verified" {
			t.Fatal(err)
		}
		cfg.Objects.Endpoint = "http://objects.example.invalid"
		if _, err := RecordStore(t.Context(), cfg); err == nil {
			t.Fatal("insecure remote endpoint")
		}
	}
}
