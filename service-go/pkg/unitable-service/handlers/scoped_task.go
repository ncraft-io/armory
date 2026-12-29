package handlers

import (
	"context"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
)

// NewRevisionTask gives an in-process worker a single idempotent, read-only
// revision check. The closure accepts only a cancellation context. The worker
// receives neither a session token, row contents, a SQL string nor a Plan.
func NewRevisionTask(ctx context.Context, m *authing.Manager, database, table, id string, revision int64) (func(context.Context) error, error) {
	if id == "" || len(id) > 191 || strings.ContainsRune(id, 0) || revision < 1 {
		return nil, badRead()
	}
	resource := "table:" + database + "." + table
	check, err := m.BindRevisionCheck(ctx, resource)
	if err != nil {
		return nil, err
	}
	run := func(worker context.Context) error {
		plan, err := check(worker)
		if err != nil {
			return err
		}
		access := &readScope{resource: resource, action: "row.hook", plan: plan, reload: func(ctx context.Context, _ string, _ bool) (*scope.Plan, error) { return check(ctx) }}
		request := &pb.ListRowRequest{Database: database, Table: table, FieldMask: &core.FieldMask{Paths: []string{"id", "revision"}}, PageSize: 1}
		page, err := NewService().(unitableServer).readPage(worker, access, request, []string{id})
		if err != nil {
			return err
		}
		if len(page.Objects) != 1 || page.Objects[0].GetString("id") != id || page.Objects[0].GetInt64("revision") != revision {
			return unsupportedScope()
		}
		return nil
	}
	// Only issue a task for an already committed and visible version.
	if err := run(ctx); err != nil {
		return nil, err
	}
	return run, nil
}
