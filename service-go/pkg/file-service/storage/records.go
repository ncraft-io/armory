package storage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ncraft-io/armory/service-go/pkg/file-service/util"
)

// RecordStore cannot write or create a bucket, even if the process was
// mistakenly given broader storage credentials.
type recordStore struct{ Store }

func (recordStore) Write(context.Context, string, []byte, string) error { return fs.ErrPermission }
func (s recordStore) Open(ctx context.Context, key string) (io.ReadSeekCloser, Info, error) {
	if len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" {
		return nil, Info{}, fs.ErrPermission
	}
	return s.Store.Open(ctx, key)
}
func RecordStore(ctx context.Context, r *util.RecordConfig) (Store, error) {
	invalid := errors.New("invalid private record store")
	if r == nil {
		return nil, invalid
	}
	if r.Objects == nil {
		if !filepath.IsAbs(r.Root) {
			return nil, invalid
		}
		info, err := os.Stat(r.Root)
		if err != nil || !info.IsDir() {
			return nil, invalid
		}
		return recordStore{&localStore{root: r.Root}}, nil
	}
	cfg := *r.Objects
	u, err := url.Parse(cfg.Endpoint)
	if r.Root != "" || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) ||
		cfg.AccessKey != "" || cfg.SecretKey != "" || cfg.SessionToken != "" || cfg.CreateBucket != nil && *cfg.CreateBucket ||
		!fs.ValidPath(cfg.Prefix) || cfg.Prefix == "." || strings.Contains(cfg.Prefix, "\\") {
		return nil, invalid
	}
	create := false
	cfg.CreateBucket = &create
	s, err := newS3(ctx, &cfg)
	if err != nil {
		return nil, invalid
	}
	return recordStore{s}, nil
}
