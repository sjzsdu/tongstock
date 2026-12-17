package signalstate_test

import (
	"testing"

	"github.com/sjzsdu/tongstock/pkg/signalstate"
)

// TestMetadataLabelsCoverFrozenDirectionTable 是 UI 契约的反向断言：后端必须为四维四态
// 都下发文案与配色 —— 一旦漏配，CLI/桌面端只能渲染空白。
func TestMetadataLabelsCoverFrozenDirectionTable(t *testing.T) {
	for _, meta := range signalstate.Metadata() {
		if len(meta.States) != 4 {
			t.Fatalf("dim %s 下发了 %d 个状态元数据，应为 4 个", meta.Dim, len(meta.States))
		}
		for _, state := range meta.States {
			if state.Label == "" || state.Color == "" {
				t.Fatalf("dim %s state %s 缺少 label/color", meta.Dim, state.State)
			}
		}
	}
}
