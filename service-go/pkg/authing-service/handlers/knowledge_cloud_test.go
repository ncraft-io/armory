package handlers_test

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	jsoniter "github.com/json-iterator/go"
)

// Match the columns consumed by the production reader. Never use the
// developer's cloud DSN or a persistent catalog for these fault injections.
func jointCloud(t *testing.T, config, addr string, editions []payload, save func([]string)) *sql.DB {
	t.Helper()
	sock := os.Getenv("ARMORY_TEST_PG_SOCKET")
	if filepath.Dir(sock) != "/tmp" || !strings.HasPrefix(filepath.Base(sock), "iam-pg-") || strings.ContainsAny(sock, " =\\'\n\t") {
		t.Fatal("use verify-iam-postgres.py")
	}
	dsn := "host=" + sock + " dbname=postgres sslmode=disable"
	db, err := sql.Open("pgx", dsn)
	check(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE SCHEMA arcknowledge;
    CREATE TABLE arcknowledge.catalog_entry(id uuid PRIMARY KEY,number text,title text,edition text);
    CREATE TABLE arcknowledge.catalog_file(id uuid PRIMARY KEY,entry uuid,sha256 text,bytes bigint,replacement uuid);
    CREATE TABLE arcknowledge.content_revision(id uuid PRIMARY KEY,file uuid,organization text,sha256 text,manifest bytea,create_time timestamptz DEFAULT now());
    CREATE TABLE arcknowledge.content_commit(revision uuid UNIQUE);
    CREATE TABLE arcknowledge.content_node(revision uuid,key text,parent text,position int,kind text,number text,PRIMARY KEY(revision,key))`)
	check(t, err)
	for _, e := range editions {
		id := e["id"].(string)
		rev := "00000000-0000-4000-8000-" + fmt.Sprintf("%012s", id)
		src, err := os.ReadFile(filepath.Join(filepath.Dir(config), id+".pdf"))
		check(t, err)
		check(t, os.WriteFile(filepath.Join(filepath.Dir(config), e["sourceSHA256"].(string)+".pdf"), src, 0600))
		_, err = db.Exec("INSERT INTO arcknowledge.catalog_entry VALUES($1,$2,$3,$4)", rev, e["number"], e["title"], e["edition"])
		check(t, err)
		_, err = db.Exec("INSERT INTO arcknowledge.catalog_file VALUES($1,$1,$2,$3,NULL)", rev, e["sourceSHA256"], len(src))
		check(t, err)
		var nodes []payload
		for i, kind := range []string{"clause", "table"} {
			nodes = append(nodes, payload{"id": id + kind, "kind": kind, "number": "4.1", "order": i, "part": "body", "text": "限定正文" + e["title"].(string), "locations": []payload{{"page": 5, "pdf_box": []int{0, 1, 3, 4}}}})
			_, err = db.Exec("INSERT INTO arcknowledge.content_node VALUES($1,$2,NULL,$3,$4,'4.1')", rev, id+kind, i, kind)
			check(t, err)
		}
		raw, err := jsoniter.Marshal(payload{"nodes": nodes})
		check(t, err)
		e["revision"], e["contentSHA256"] = rev, fmt.Sprintf("%x", sha256.Sum256(raw))
		_, err = db.Exec("INSERT INTO arcknowledge.content_revision(id,file,organization,sha256,manifest) VALUES($1,$1,'test', $2,$3)", rev, e["contentSHA256"], raw)
		check(t, err)
		_, err = db.Exec("INSERT INTO arcknowledge.content_commit VALUES($1)", rev)
		check(t, err)
	}
	save([]string{"1", "4"})
	data, err := os.ReadFile(config)
	check(t, err)
	var cfg payload
	check(t, jsoniter.Unmarshal(data, &cfg))
	delete(cfg, "content")
	data, err = jsoniter.Marshal(payload{"armory_iam": cfg, "database": dsn, "organization": "test", "origin": "https://" + addr, "address": addr})
	check(t, err)
	check(t, os.WriteFile(config, data, 0600))
	return db
}
