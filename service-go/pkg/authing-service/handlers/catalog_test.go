package handlers_test

import (
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
)

func TestRolesBindingsPoliciesAndRevocation(t *testing.T) {
	m, e, admin, user := fixture(t)
	ac, uc := testauth.Context(admin), testauth.Context(user)
	testauth.User(t, m, "bob", "d1", false, true)
	other := testauth.User(t, m, "outsider", "d2", false, true)
	otherContext := testauth.Context(testauth.Token(t, m, other, "access"))
	resource := &auth.Resource{Id: "table:test.orders", Name: "Orders", Kind: "table", Domain: "d1", Actions: []string{"row.read", "row.update", "row.export"}}
	_, err := e.CreateResource(uc, &pb.CreateResourceRequest{Resource: resource})
	denied(t, err)
	_, err = e.CreateResource(ac, &pb.CreateResourceRequest{Resource: resource})
	check(t, err)
	// Unknown/unregistered resources and missing grants are denied.
	d, err := e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("default allow")
	}
	allow := &auth.Policy{Id: "reader", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: resource.Id, Action: "row.read"}}}
	allow, err = e.CreatePolicy(ac, &pb.CreatePolicyRequest{Policy: allow})
	check(t, err)
	role := &auth.Role{Id: "reader", Domain: "d1", PolicyIds: []string{"reader"}}
	_, err = e.CreateRole(ac, &pb.CreateRoleRequest{Role: role})
	check(t, err)
	binding := &auth.Binding{Id: "alice-reader", Domain: "d1", SubjectType: "user", SubjectId: "alice", RoleId: "reader", Resource: resource.Id}
	_, err = e.CreateBinding(ac, &pb.CreateBindingRequest{Binding: binding})
	check(t, err)
	for _, c := range []struct {
		action  string
		allowed bool
	}{{"row.read", true}, {"row.update", false}, {"row.export", false}} {
		d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: c.action})
		check(t, err)
		if d.Allowed != c.allowed {
			t.Fatalf("%s: %v", c.action, d)
		}
	}
	d, err = e.CheckAccess(otherContext, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("cross-domain access")
	}
	_, err = e.CreateBinding(ac, &pb.CreateBindingRequest{Binding: &auth.Binding{Domain: "d1", SubjectType: "user", SubjectId: "outsider", RoleId: "reader", Resource: "*"}})
	denied(t, err)
	// Another role contributes deny; grant order does not matter.
	_, err = e.CreatePolicy(ac, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "deny", Domain: "d1", Effect: auth.Policy_EFFECT_DENY, Permissions: []*auth.Permission{{Resource: "*", Action: "row.read"}}}})
	check(t, err)
	role.PolicyIds = append(role.PolicyIds, "deny")
	_, err = e.UpdateRole(ac, &pb.UpdateRoleRequest{Id: role.Id, Role: role})
	check(t, err)
	d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed || d.Reason != "explicit_deny" {
		t.Fatal("deny did not override allow")
	}
	role.PolicyIds = []string{"reader"}
	_, err = e.UpdateRole(ac, &pb.UpdateRoleRequest{Id: role.Id, Role: role})
	check(t, err)
	// Supported context conditions use trusted principal/resource attributes.
	allow.Conditions = []*auth.Policy_Condition{{Operator: "eq", Key: "subject.id", Values: []*core.Value{core.NewStringValue("bob")}}}
	allow, err = e.UpdatePolicy(ac, &pb.UpdatePolicyRequest{Id: allow.Id, Policy: allow})
	check(t, err)
	d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("condition ignored")
	}
	allow.Conditions[0].Key = "row.owner_id"
	_, err = e.UpdatePolicy(ac, &pb.UpdatePolicyRequest{Id: allow.Id, Policy: allow})
	denied(t, err)
	allow.Conditions = nil
	_, err = e.UpdatePolicy(ac, &pb.UpdatePolicyRequest{Id: allow.Id, Policy: allow})
	check(t, err)
	_, err = e.DeleteRole(ac, &pb.DeleteRoleRequest{Id: role.Id})
	denied(t, err)
	_, err = e.DeletePolicy(ac, &pb.DeletePolicyRequest{Id: allow.Id})
	denied(t, err)
	_, err = e.DeleteResource(ac, &pb.DeleteResourceRequest{Id: resource.Id})
	denied(t, err)
	_, err = e.DeleteBinding(ac, &pb.DeleteBindingRequest{Id: binding.Id})
	check(t, err)
	d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("binding revocation stale")
	}
	// Group membership grants and revokes without reissuing the session.
	group := &auth.Group{Id: "sales", Domain: "d1", UserIds: []string{"alice"}}
	_, err = e.CreateGroup(ac, &pb.CreateGroupRequest{Group: group})
	check(t, err)
	binding.Id = "group-reader"
	binding.SubjectType = "group"
	binding.SubjectId = group.Id
	_, err = e.CreateBinding(ac, &pb.CreateBindingRequest{Binding: binding})
	check(t, err)
	d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if !d.Allowed {
		t.Fatal("group grant missing")
	}
	group.UserIds = nil
	_, err = e.UpdateGroup(ac, &pb.UpdateGroupRequest{Id: group.Id, Group: group})
	check(t, err)
	d, err = e.CheckAccess(uc, &pb.CheckAccessRequest{Resource: resource.Id, Action: "row.read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("group membership revocation stale")
	}
	_, err = e.UpdateResource(ac, &pb.UpdateResourceRequest{Id: resource.Id, Resource: &auth.Resource{Id: resource.Id, Domain: "d2", Kind: "table", Actions: []string{"row.read"}}})
	denied(t, err)
	roles, err := e.ListRoles(ac, &pb.ListRolesRequest{Domain: "d1", PageSize: 1})
	check(t, err)
	if len(roles.Roles) != 1 {
		t.Fatal("role list missing")
	}
}
