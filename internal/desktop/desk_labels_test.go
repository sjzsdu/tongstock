package desktop

import "testing"

// TestDeskActionLabelKnowsEveryAction covers the whole action table, the
// empty value, a value nobody knows, and the same action written in
// another case.
func TestDeskActionLabelKnowsEveryAction(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"hold", "hold", "持有"},
		{"watch", "watch", "观察"},
		{"reduce", "reduce", "减仓"},
		{"exit", "exit", "退出"},
		{"empty", "", ""},
		{"unknown", "trim", "trim"},
		{"upper case", "HOLD", "持有"},
		{"mixed case", "Reduce", "减仓"},
		{"padded", "  watch  ", "观察"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskActionLabel(tt.in); got != tt.want {
				t.Errorf("deskActionLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskActionToneKnowsEveryAction covers the tone of every action: a
// held position is fine, a watched or reduced one asks for attention, and
// an exited one is blocked.
func TestDeskActionToneKnowsEveryAction(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"hold", "hold", "ok"},
		{"watch", "watch", "attention"},
		{"reduce", "reduce", "attention"},
		{"exit", "exit", "blocked"},
		{"empty", "", "muted"},
		{"unknown", "trim", "muted"},
		{"upper case", "HOLD", "ok"},
		{"mixed case", "Exit", "blocked"},
		{"padded", "  reduce  ", "attention"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskActionTone(tt.in); got != tt.want {
				t.Errorf("deskActionTone(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskPriorityLabelKnowsEveryPriority covers the priority table, the
// empty value, an unknown value and the case of the value.
func TestDeskPriorityLabelKnowsEveryPriority(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"urgent", "urgent", "紧急"},
		{"high", "high", "高"},
		{"medium", "medium", "中"},
		{"low", "low", "低"},
		{"empty", "", ""},
		{"unknown", "later", "later"},
		{"upper case", "URGENT", "紧急"},
		{"mixed case", "High", "高"},
		{"padded", "  medium  ", "中"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskPriorityLabel(tt.in); got != tt.want {
				t.Errorf("deskPriorityLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskSideLabelKnowsEverySide covers the side table, the empty value,
// an unknown value and the case of the value.
func TestDeskSideLabelKnowsEverySide(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"buy", "buy", "买入"},
		{"sell", "sell", "卖出"},
		{"empty", "", ""},
		{"unknown", "short", "short"},
		{"upper case", "BUY", "买入"},
		{"mixed case", "Sell", "卖出"},
		{"padded", "  buy  ", "买入"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskSideLabel(tt.in); got != tt.want {
				t.Errorf("deskSideLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskPeriodLabelKnowsEveryPeriod covers every period the chart
// offers, the empty value, an unknown value and the case of the value.
func TestDeskPeriodLabelKnowsEveryPeriod(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"day", "day", "日K"},
		{"week", "week", "周K"},
		{"month", "month", "月K"},
		{"60m", "60m", "60分"},
		{"30m", "30m", "30分"},
		{"15m", "15m", "15分"},
		{"5m", "5m", "5分"},
		{"1m", "1m", "1分"},
		{"empty", "", ""},
		{"unknown", "4h", "4h"},
		{"upper case", "60M", "60分"},
		{"mixed case", "Month", "月K"},
		{"padded", "  1m  ", "1分"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskPeriodLabel(tt.in); got != tt.want {
				t.Errorf("deskPeriodLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskSnapshotStatusKnowsEveryState covers every state of a snapshot:
// the label and the tone that goes with it.
func TestDeskSnapshotStatusKnowsEveryState(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantLabel string
		wantTone  string
	}{
		{"building", "building", "构建中", "attention"},
		{"ready", "ready", "可用", "ok"},
		{"partial", "partial", "部分可用", "attention"},
		{"failed", "failed", "失败", "blocked"},
		{"empty", "", "", "muted"},
		{"unknown", "stale", "stale", "muted"},
		{"upper case", "READY", "可用", "ok"},
		{"mixed case", "Failed", "失败", "blocked"},
		{"padded", "  partial  ", "部分可用", "attention"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label, tone := deskSnapshotStatus(tt.in)
			if label != tt.wantLabel || tone != tt.wantTone {
				t.Errorf("deskSnapshotStatus(%q) = (%q, %q), want (%q, %q)", tt.in, label, tone, tt.wantLabel, tt.wantTone)
			}
		})
	}
}

// TestDeskMethodStatusKnowsEveryState covers every state of a method: the
// label and the tone that goes with it.
func TestDeskMethodStatusKnowsEveryState(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantLabel string
		wantTone  string
	}{
		{"draft", "draft", "草稿", "muted"},
		{"candidate", "candidate", "候选", "attention"},
		{"verified", "verified", "已验证", "ok"},
		{"observing", "observing", "观察中", "attention"},
		{"degraded", "degraded", "已退化", "attention"},
		{"retired", "retired", "已退役", "muted"},
		{"rejected", "rejected", "已拒绝", "blocked"},
		{"empty", "", "", "muted"},
		{"unknown", "pending", "pending", "muted"},
		{"upper case", "VERIFIED", "已验证", "ok"},
		{"mixed case", "Rejected", "已拒绝", "blocked"},
		{"padded", "  observing  ", "观察中", "attention"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label, tone := deskMethodStatus(tt.in)
			if label != tt.wantLabel || tone != tt.wantTone {
				t.Errorf("deskMethodStatus(%q) = (%q, %q), want (%q, %q)", tt.in, label, tone, tt.wantLabel, tt.wantTone)
			}
		})
	}
}

// TestDeskBoolLabelSaysYesOrNo covers both flags.
func TestDeskBoolLabelSaysYesOrNo(t *testing.T) {
	tests := []struct {
		name string
		in   bool
		want string
	}{
		{"true", true, "是"},
		{"false", false, "否"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskBoolLabel(tt.in); got != tt.want {
				t.Errorf("deskBoolLabel(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskSignalLabelKnowsEverySignal covers every signal, the empty
// signal (which is no signal at all), an unknown signal and the case of
// the value.
func TestDeskSignalLabelKnowsEverySignal(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"golden cross", "golden_cross", "金叉"},
		{"death cross", "death_cross", "死叉"},
		{"overbought", "overbought", "超买"},
		{"oversold", "oversold", "超卖"},
		{"empty", "", "无"},
		{"blank", "   ", "无"},
		{"unknown", "flat", "flat"},
		{"upper case", "GOLDEN_CROSS", "金叉"},
		{"mixed case", "Overbought", "超买"},
		{"padded", "  death_cross  ", "死叉"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskSignalLabel(tt.in); got != tt.want {
				t.Errorf("deskSignalLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestDeskFreshnessLabelKnowsEveryState covers every freshness state, the
// empty value, an unknown value and the case of the value.
func TestDeskFreshnessLabelKnowsEveryState(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"fresh", "fresh", "新鲜"},
		{"attention", "attention", "注意"},
		{"blocked", "blocked", "阻塞"},
		{"empty", "", ""},
		{"unknown", "old", "old"},
		{"upper case", "FRESH", "新鲜"},
		{"mixed case", "Blocked", "阻塞"},
		{"padded", "  attention  ", "注意"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deskFreshnessLabel(tt.in); got != tt.want {
				t.Errorf("deskFreshnessLabel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestEveryDeskTableEntryHasALabel checks that no entry of a table is left
// behind: the tables and the functions must not drift apart.
func TestEveryDeskTableEntryHasALabel(t *testing.T) {
	for key, want := range deskActionLabels {
		if got := deskActionLabel(key); got != want {
			t.Errorf("deskActionLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
	for key, want := range deskPriorityLabels {
		if got := deskPriorityLabel(key); got != want {
			t.Errorf("deskPriorityLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
	for key, want := range deskSideLabels {
		if got := deskSideLabel(key); got != want {
			t.Errorf("deskSideLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
	for key, want := range deskPeriodLabels {
		if got := deskPeriodLabel(key); got != want {
			t.Errorf("deskPeriodLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
	for key, want := range deskSignalLabels {
		if got := deskSignalLabel(key); got != want {
			t.Errorf("deskSignalLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
	for key, want := range deskFreshnessLabels {
		if got := deskFreshnessLabel(key); got != want {
			t.Errorf("deskFreshnessLabel(%q) = %q, want the table's %q", key, got, want)
		}
	}
}

// TestEveryDeskToneIsOneOfTheFour checks that a page may switch on the
// tone without a default case: only ok, attention, blocked and muted are
// ever handed out.
func TestEveryDeskToneIsOneOfTheFour(t *testing.T) {
	tones := map[string]bool{
		"ok":        true,
		"attention": true,
		"blocked":   true,
		"muted":     true,
	}
	states := []string{"", "unknown", "  ready  ", "BUILDING"}
	for _, state := range states {
		if _, tone := deskSnapshotStatus(state); !tones[tone] {
			t.Errorf("deskSnapshotStatus(%q) tone = %q, want one of ok, attention, blocked, muted", state, tone)
		}
		if _, tone := deskMethodStatus(state); !tones[tone] {
			t.Errorf("deskMethodStatus(%q) tone = %q, want one of ok, attention, blocked, muted", state, tone)
		}
		if tone := deskActionTone(state); !tones[tone] {
			t.Errorf("deskActionTone(%q) tone = %q, want one of ok, attention, blocked, muted", state, tone)
		}
	}
}
