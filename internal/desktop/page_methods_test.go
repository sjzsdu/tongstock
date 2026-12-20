package desktop

import (
	"context"
	"testing"
)

// The read model of the methods keeps the state of the kernel, so that
// the page writes it in Chinese the way every other state of the desktop
// is written.
func TestTheMethodsPageKeepsTheStateOfTheKernel(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedPages)
	p, err := facade.Page(context.Background(), PageMethods)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) == 0 {
		t.Fatal("the page returned no rows")
	}
	if got := p.Rows[0].Cells["status"]; got != "verified" {
		t.Fatalf("the row keeps the state %q, want the one of the kernel", got)
	}
}

// The filter of the states reads in Chinese: 全部 for every method, and
// the very words the table writes in its state column.
func TestTheStatusFilterReadsInChinese(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "全部"},
		{"verified", "已验证"},
		{"observing", "观察中"},
		{"rejected", "已拒绝"},
		{"VERIFIED", "已验证"},
	}
	for _, c := range cases {
		if got := methodStatusFilterLabel(c.in); got != c.want {
			t.Errorf("methodStatusFilterLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The filter of the states offers every state the table can show, and
// nothing else: a choice that is not a state of a method would filter
// away every row.
func TestTheStatusFilterOffersTheStatesOfAMethod(t *testing.T) {
	want := []string{"", "verified", "observing", "rejected"}
	if len(methodStatusChoices) != len(want) {
		t.Fatalf("the filter offers %v, want %v", methodStatusChoices, want)
	}
	for i, choice := range methodStatusChoices {
		if choice != want[i] {
			t.Fatalf("the filter offers %v, want %v", methodStatusChoices, want)
		}
	}
}
