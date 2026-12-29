package testauth

import (
	"os"
	"slices"
	"testing"

	jsoniter "github.com/json-iterator/go"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
)

// Validate the future company/assignment and edition oracle as fixture data.
// Only user/domain and explicit-operation grants are executed by phase 0.
func TestIAMIsolationFixture(t *testing.T) {
	var f struct {
		Companies   []struct{ ID, Domain string }
		Users       []struct{ ID, Domain, Role string }
		Assignments []struct {
			ID, User, Company, Discipline, Until string
			Primary                              bool
		}
		Connections []struct{ ID, Assignment string }
		Editions    []struct {
			ID      string
			Applies []string
			Model   bool
		}
		Expected struct{ Human, Agent []string }
	}
	data, err := os.ReadFile("testdata/iam0.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = jsoniter.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Companies) != 2 || f.Companies[0].Domain != f.Companies[1].Domain || len(f.Assignments) < 5 || len(f.Connections) != 2 || f.Connections[0].ID == f.Connections[1].ID || len(f.Editions) != 5 {
		t.Fatal("incomplete isolation sample")
	}
	var human, agent []string
	for _, e := range f.Editions {
		if slices.Contains(e.Applies, "结构") {
			human = append(human, e.ID)
			if e.Model {
				agent = append(agent, e.ID)
			}
		}
	}
	if !slices.Equal(human, f.Expected.Human) || !slices.Equal(agent, f.Expected.Agent) {
		t.Fatal("edition oracle differs from spec")
	}
	m := New(t)
	resource := "system:files"
	for _, row := range []interface{}{
		&auth.Resource{Id: resource, Domain: "d1", Actions: []string{"read"}},
		&auth.Policy{Id: "reader", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: resource, Action: "read"}}},
		&auth.Role{Id: "reader", Domain: "d1", PolicyIds: []string{"reader"}},
		&auth.Binding{Id: "grant", Domain: "d1", SubjectId: "zhang", SubjectType: "user", Resource: resource, RoleId: "reader"},
	} {
		if err = m.DB.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range f.Users {
		ctx := Principal(t, m, User(t, m, u.ID, u.Domain, u.Role == "platform_admin", true))
		d, err := m.Decide(ctx, resource, "read")
		if err != nil || d.Allowed != (u.ID == "zhang") {
			t.Fatalf("unexpected business access for %s", u.ID)
		}
	}
}
