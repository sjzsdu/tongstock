package desktop

import (
	"context"
	"strings"
	"testing"
)

// The signals of a multi-signal screen are the ones the user picked, in
// that order and without repeats.
func TestUniqueSignalKindsKeepsTheOrderAndDropsRepeats(t *testing.T) {
	got := uniqueSignalKinds([]string{"golden_cross", " Golden_Cross ", "overbought", "", "overbought"})
	want := []string{"golden_cross", "overbought"}
	if len(got) != len(want) {
		t.Fatalf("the signals are %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the signals are %v, want %v", got, want)
		}
	}
}

// The intersection keeps the codes every signal hit, in the order of the
// codes the user gave.
func TestIntersectScreenRowsKeepsTheCodesOfEverySet(t *testing.T) {
	sets := [][]ScreenRow{
		{{Code: "000001", Signals: "golden_cross"}, {Code: "600519", Signals: "golden_cross"}},
		{{Code: "600519", Signals: "overbought"}},
	}
	got := intersectScreenRows([]string{"600519", "000001"}, sets)
	if len(got) != 1 {
		t.Fatalf("the intersection is %+v, want one row", got)
	}
	if got[0].Code != "600519" {
		t.Fatalf("the intersection keeps %q, want %q", got[0].Code, "600519")
	}
	if got[0].Signals != "golden_cross, overbought" {
		t.Fatalf("the row carries %q, want both signals", got[0].Signals)
	}
}

// An intersection with nothing in common keeps nothing.
func TestIntersectScreenRowsWithNothingInCommon(t *testing.T) {
	sets := [][]ScreenRow{
		{{Code: "000001"}},
		{{Code: "600519"}},
	}
	if got := intersectScreenRows([]string{"000001", "600519"}, sets); len(got) != 0 {
		t.Fatalf("the intersection is %+v, want nothing", got)
	}
}

// One signal asks the screen once and keeps its hits.
func TestScreenMultiWithOneSignalAsksTheScreenOnce(t *testing.T) {
	calls := 0
	got, err := screenMulti([]string{"000001", "600519"}, []string{"golden_cross"}, func(kind string) ([]ScreenRow, error) {
		calls++
		if kind != "golden_cross" {
			t.Fatalf("the screen was asked for %q, want %q", kind, "golden_cross")
		}
		return []ScreenRow{{Code: "600519", Signals: "golden_cross"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("the screen was asked %d times, want 1", calls)
	}
	if len(got) != 1 || got[0].Code != "600519" {
		t.Fatalf("the screen kept %+v, want the hit of the signal", got)
	}
}

// Two signals ask the screen twice and keep the stocks both of them hit.
func TestScreenMultiWithTwoSignalsKeepsTheIntersection(t *testing.T) {
	calls := []string{}
	got, err := screenMulti([]string{"600519", "000001"}, []string{"golden_cross", "overbought"}, func(kind string) ([]ScreenRow, error) {
		calls = append(calls, kind)
		switch kind {
		case "golden_cross":
			return []ScreenRow{{Code: "600519", Signals: "golden_cross"}, {Code: "000001", Signals: "golden_cross"}}, nil
		case "overbought":
			return []ScreenRow{{Code: "000001", Signals: "overbought"}}, nil
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("the screen was asked %d times, want 2", len(calls))
	}
	if len(got) != 1 || got[0].Code != "000001" {
		t.Fatalf("the screen kept %+v, want the stock both signals hit", got)
	}
	if got[0].Signals != "golden_cross, overbought" {
		t.Fatalf("the row carries %q, want both signals", got[0].Signals)
	}
}

// Three signals ask the screen three times and keep the stocks all of
// them hit.
func TestScreenMultiWithThreeSignalsKeepsTheIntersection(t *testing.T) {
	calls := 0
	got, err := screenMulti([]string{"600519", "000001"}, []string{"golden_cross", "overbought", "oversold"}, func(kind string) ([]ScreenRow, error) {
		calls++
		switch kind {
		case "golden_cross":
			return []ScreenRow{{Code: "600519", Signals: "golden_cross"}, {Code: "000001", Signals: "golden_cross"}}, nil
		case "overbought":
			return []ScreenRow{{Code: "000001", Signals: "overbought"}}, nil
		default:
			return []ScreenRow{{Code: "000001", Signals: "oversold"}}, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("the screen was asked %d times, want 3", calls)
	}
	if len(got) != 1 || got[0].Code != "000001" {
		t.Fatalf("the screen kept %+v, want the stock all three signals hit", got)
	}
}

// The rows come in the order of the codes, not in the order the signals
// were hit.
func TestScreenMultiKeepsTheOrderOfTheCodes(t *testing.T) {
	got, err := screenMulti([]string{"600519", "000001", "300750"}, []string{"golden_cross", "overbought"}, func(kind string) ([]ScreenRow, error) {
		return []ScreenRow{
			{Code: "000001", Signals: "golden_cross"},
			{Code: "600519", Signals: "golden_cross"},
			{Code: "300750", Signals: "golden_cross"},
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"600519", "000001", "300750"}
	if len(got) != len(want) {
		t.Fatalf("the screen kept %+v, want %v", got, want)
	}
	for i := range want {
		if got[i].Code != want[i] {
			t.Fatalf("the screen kept %+v, want %v", got, want)
		}
	}
}

// A signal that cannot be read fails the whole screen, and the error
// names it.
func TestScreenMultiFailsWhenASignalCannotBeRead(t *testing.T) {
	_, err := screenMulti([]string{"000001"}, []string{"golden_cross", "overbought"}, func(kind string) ([]ScreenRow, error) {
		if kind == "overbought" {
			return nil, errScreenFailed
		}
		return []ScreenRow{{Code: "000001"}}, nil
	})
	if err == nil {
		t.Fatal("the screen should have failed")
	}
	if !strings.Contains(err.Error(), "overbought") {
		t.Fatalf("the error does not name the signal: %v", err)
	}
	if !strings.Contains(err.Error(), errScreenFailed.Error()) {
		t.Fatalf("the error does not carry the cause: %v", err)
	}
}

// Without a signal the screen keeps every stock; with one it keeps the
// hits of that signal.
func TestScreenMultiWithoutASignalKeepsEveryStock(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)

	rows, err := facade.ScreenMulti(context.Background(), []string{"000001", "600519"}, "day", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("the screen kept %d rows, want one per code: %+v", len(rows), rows)
	}
	if rows[0].Code != "000001" || rows[0].Err != "" {
		t.Fatalf("the row of the seeded stock is %+v", rows[0])
	}

	rows, err = facade.ScreenMulti(context.Background(), []string{"000001"}, "day", []string{"golden_cross"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("the screen kept %+v, want no hit of the signal", rows)
	}
}

// A signal the screen does not know fails the screen and is named.
func TestScreenMultiFailsOnASignalItDoesNotKnow(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)

	_, err := facade.ScreenMulti(context.Background(), []string{"000001"}, "day", []string{"golden_cross", "no_such_signal"})
	if err == nil {
		t.Fatal("the screen should have failed")
	}
	if !strings.Contains(err.Error(), "no_such_signal") {
		t.Fatalf("the error does not name the signal: %v", err)
	}
}
