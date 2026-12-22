package methodregistry

import (
	"context"
	"testing"
)

// memRepo 是方法库的内存实现：够用来测状态机的读写与审计留痕。
type memRepo struct {
	methods map[string]*Method
	audit   []AuditEvent
}

func newMemRepo() *memRepo { return &memRepo{methods: map[string]*Method{}} }

func (r *memRepo) Save(_ context.Context, m *Method, event AuditEvent) error {
	r.methods[m.ID] = m
	r.audit = append(r.audit, event)
	return nil
}

func (r *memRepo) Get(_ context.Context, id string) (*Method, error) {
	m, ok := r.methods[id]
	if !ok {
		return nil, ErrNotFound
	}
	return m, nil
}

func (r *memRepo) Query(_ context.Context, _ Query) ([]*Method, error) {
	out := []*Method{}
	for _, m := range r.methods {
		out = append(out, m)
	}
	return out, nil
}

func (r *memRepo) ListAudit(_ context.Context, id string) ([]AuditEvent, error) {
	out := []AuditEvent{}
	for _, e := range r.audit {
		if e.MethodID == id {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *memRepo) Delete(_ context.Context, id string, event AuditEvent) error {
	delete(r.methods, id)
	r.audit = append(r.audit, event)
	return nil
}

// 启用之后的状态由证据决定：没有证据就是验证中，没过门槛就是未通过
// 验证，只有证据仍然可用才是「在用」。
func TestPolicyRestoreDecidesByEvidence(t *testing.T) {
	p := Policy{}
	cases := []struct {
		name string
		ev   *EvidenceSummary
		want Status
	}{
		{"no evidence -> candidate", nil, StatusCandidate},
		{"unusable evidence -> rejected", &EvidenceSummary{Passable: false}, StatusRejected},
		{"hard blocker -> rejected", &EvidenceSummary{Passable: true, Confidence: "strong",
			Blockers: []GateBlocker{{Code: "oos_sharpe_below_threshold", Severity: "hard"}}}, StatusRejected},
		{"low confidence -> rejected", &EvidenceSummary{Passable: true, Confidence: "weak"}, StatusRejected},
		{"usable evidence -> verified", &EvidenceSummary{Passable: true, Confidence: "moderate"}, StatusVerified},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := p.Restore(tc.ev)
			if got != tc.want {
				t.Fatalf("Restore = %s (%s), want %s", got, reason, tc.want)
			}
		})
	}
}

// 停用把方法移出选股；启用把它放回候选池，状态仍由证据说话。
func TestSetMethodActiveRetiresAndRestores(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	registry, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	repo.methods["m1"] = &Method{ID: "m1", FamilyID: "f1", Status: StatusVerified, CurrentVersion: 1,
		Versions: []MethodVersion{{Version: 1, Evidence: &EvidenceSummary{Passable: true, Confidence: "moderate"}}}}

	got, err := registry.SetMethodActive(ctx, "m1", false, "暂时不用", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRetired {
		t.Fatalf("a retired method must leave the selection, got %s", got.Status)
	}

	got, err = registry.SetMethodActive(ctx, "m1", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusVerified {
		t.Fatalf("usable evidence must restore the method, got %s", got.Status)
	}

	events, err := registry.Audit(ctx, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("both moves must leave an audit record, got %d", len(events))
	}
	for _, e := range events {
		if e.Action != "manual_activation" {
			t.Fatalf("the audit action is %q, want manual_activation", e.Action)
		}
	}
}

// 红线：人工启用不能把没过门槛的方法写成「在用」。
func TestSetMethodActiveNeverWritesVerifiedWithoutUsableEvidence(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	registry, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	repo.methods["m1"] = &Method{ID: "m1", FamilyID: "f1", Status: StatusRetired, CurrentVersion: 1,
		Versions: []MethodVersion{{Version: 1, Evidence: &EvidenceSummary{Passable: false, Confidence: "rejected"}}}}

	got, err := registry.SetMethodActive(ctx, "m1", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == StatusVerified {
		t.Fatalf("a method without usable evidence must not become verified")
	}
	if got.Status != StatusRejected {
		t.Fatalf("the method must go back to 未通过验证, got %s", got.Status)
	}
}

// 启用只对已停用的方法有意义；停用一个已经停用的方法也是错。
func TestSetMethodActiveRejectsTheWrongDirection(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	registry, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	repo.methods["m1"] = &Method{ID: "m1", FamilyID: "f1", Status: StatusVerified}
	repo.methods["m2"] = &Method{ID: "m2", FamilyID: "f2", Status: StatusRetired}

	if _, err := registry.SetMethodActive(ctx, "m1", true, "", "tester"); err == nil {
		t.Fatal("enabling a method that is not retired must fail")
	}
	if _, err := registry.SetMethodActive(ctx, "m2", false, "", "tester"); err == nil {
		t.Fatal("retiring an already retired method must fail")
	}
	if _, err := registry.SetMethodActive(ctx, "", true, "", "tester"); err == nil {
		t.Fatal("an empty method id must fail")
	}
}
