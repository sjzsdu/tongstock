package desktop

import (
	"fmt"

	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// upstream is the TDX service the per-stock reads share. It is nil in the
// cache-only fallback, where those reads are explicitly unavailable.
func (f *Facade) upstream() (*tdx.Service, error) {
	if f.engine.Data == nil {
		return nil, fmt.Errorf("离线模式只提供本地缓存；该功能需要联网后重启桌面端")
	}
	return f.engine.Data, nil
}
