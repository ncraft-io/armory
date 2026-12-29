package handlers

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/unitable"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"github.com/xuri/excelize/v2"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

func (s unitableServer) recheckData(ctx context.Context, access *readScope, table *unitable.Table) error {
	current, err := s.getTable(ctx, table.Database, table.Name)
	if err != nil {
		return err
	}
	if !proto.Equal(table, current) {
		return unsupportedScope()
	}
	latest, err := access.reload(ctx, access.resource, false)
	if err != nil {
		return err
	}
	if latest == nil || latest.Digest() != access.plan.Digest() {
		return unsupportedScope()
	}
	return nil
}

var exportName = regexp.MustCompile(`^[\p{L}0-9_-][\p{L}0-9_.-]{0,100}\.xlsx$`)

func (s unitableServer) exportScoped(ctx context.Context, access *readScope, in *pb.ExportRowRequest) (*pb.ExportRowResponse, error) {
	if access.action != "row.export" || in.Filename != "" && !exportName.MatchString(in.Filename) {
		return nil, unsupportedScope()
	}
	page, err := s.readPage(ctx, access, &pb.ListRowRequest{Database: in.Database, Table: in.Table, PageSize: in.PageSize, PageToken: in.PageToken, Skip: in.Skip, Filter: in.Filter, Order: in.Order, FieldMask: in.FieldMask, Unique: in.Unique}, nil)
	if err != nil {
		return nil, err
	}
	if in.Filename == "" {
		return &pb.ExportRowResponse{Objects: page.Objects, TotalCount: page.TotalCount, NextPageToken: page.NextPageToken}, nil
	}
	table, err := s.getTable(ctx, in.Database, in.Table)
	if err != nil {
		return nil, err
	}
	aliases, err := columnAliases(table, access.plan.Fields())
	if err != nil {
		return nil, err
	}
	// Only fields actually delivered on this page may create a header.
	book := excelize.NewFile()
	defer book.Close()
	names := map[string]string{}
	for _, c := range table.Columns {
		key := aliases.output[c.Name]
		if key == "" || !slices.ContainsFunc(page.Objects, func(row *core.Object) bool { return row.GetValue(key) != nil }) {
			continue
		}
		col, _ := excelize.ColumnNumberToName(len(names) + 1)
		names[key] = col
		label := c.ExportName
		if label == "" {
			label = c.DisplayName
		}
		if label == "" {
			label = key
		}
		if err := book.SetCellStr("Sheet1", col+"1", label); err != nil {
			return nil, dataFailure(err)
		}
	}
	for i, row := range page.Objects {
		for key, value := range row.Vals {
			col := names[key]
			if col == "" {
				return nil, unsupportedScope()
			}
			cell := col + strconv.Itoa(i+2)
			var err error
			switch value.GetKind() {
			case core.ValueKind_VALUE_KIND_STRING:
				err = book.SetCellStr("Sheet1", cell, value.GetStringVal())
			case core.ValueKind_VALUE_KIND_ARRAY:
				var text string
				text, err = jsoniter.MarshalToString(value)
				if err == nil {
					err = book.SetCellStr("Sheet1", cell, text)
				}
			default:
				err = book.SetCellValue("Sheet1", cell, value.ToInterface())
			}
			if err != nil {
				return nil, dataFailure(err)
			}
		}
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		return nil, dataFailure(err)
	}
	if err = s.recheckData(ctx, access, table); err != nil {
		return nil, err
	}
	file := core.NewObject().SetString("@fileName", in.Filename).SetValue("@fileContent", core.NewBytesValue(buf.Bytes()))
	return &pb.ExportRowResponse{Objects: []*core.Object{file}}, nil
}

func (s unitableServer) statScoped(ctx context.Context, access *readScope, in *pb.GetRowStatRequest, table *unitable.Table) (*core.Object, error) {
	if access.action != "row.stat" || access.resource != "table:"+table.Id || table.Database != in.Database || table.Id != in.Database+"."+table.Name || len(in.Stats) == 0 || len(in.Stats) > 32 || len(in.Filter) > 4096 {
		return nil, unsupportedScope()
	}
	fields := access.plan.Fields()
	aliases, err := columnAliases(table, fields)
	if err != nil {
		return nil, err
	}
	filters, err := aliases.filters(in.Filter, fields)
	if err != nil {
		return nil, err
	}
	plans := map[string]*scope.Aggregate{}
	var global []string
	for _, expr := range strings.Split(strings.Join(in.Stats, "|"), "|") {
		parts := strings.Fields(expr)
		if len(parts) != 2 && !(len(parts) == 4 && strings.ToLower(parts[2]) == "group") {
			return nil, badRead()
		}
		key := aliases.input[parts[1]]
		if key == "" || len(plans) > 32 {
			return nil, unsupportedScope()
		}
		if plans[key] == nil {
			plans[key] = &scope.Aggregate{Key: key}
		}
		a := plans[key]
		fun := strings.ToLower(parts[0])
		if fun == "group" {
			if len(parts) != 2 {
				return nil, badRead()
			}
			global = appendUnique(global, key)
			fun = "count"
		}
		if len(parts) == 4 {
			a.Groups = appendUnique(a.Groups, aliases.input[parts[3]])
		}
		a.Functions = appendUnique(a.Functions, fun)
	}
	db := synchro.GetDataDB(in.Database)
	if db == nil {
		return nil, core.NewUnavailableError("data source unavailable")
	}
	out := core.NewObject()
	err = scope.ReadSnapshot(db.WithContext(ctx), func(tx *gorm.DB) error {
		if err := checkPhysicalColumns(tx, table.Name, fields); err != nil {
			return err
		}
		for key, plan := range plans {
			plan.Groups = appendUnique(plan.Groups, global...)
			records, err := access.plan.Aggregate(tx, table.Name, scope.Query{IDKey: "id", Filters: filters}, *plan)
			if err != nil {
				return err
			}
			var items []*core.Value
			for _, r := range records {
				for _, group := range plan.Groups {
					if alias := aliases.output[group]; alias != group {
						r[alias] = r[group]
						delete(r, group)
					}
				}
				obj, err := core.NewObjectFromMap(r)
				if err != nil {
					return err
				}
				items = append(items, core.NewObjectValue(obj))
			}
			out.SetValue(aliases.output[key], core.NewArrayValue(items...))
		}
		return nil
	})
	if err != nil {
		return nil, dataFailure(err)
	}
	if err = s.recheckData(ctx, access, table); err != nil {
		return nil, err
	}
	return out, nil
}
