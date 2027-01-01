package desktop

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// 快速验证没有日线时要说清楚下一步，而不是报一句「缺少输入」。
func TestQualityVerifyWithoutBarsSaysWhatToDo(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	rows, err := facade.QualityVerify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if !strings.Contains(rows[0].Message, "同步日线") {
		t.Errorf("message = %q, want it to say what to do next", rows[0].Message)
	}
}

// 快速验证必须跑真实数据：两道门都要有结论，缺口要指名道姓。
func TestQualityVerifyRunsTheGatesOnRealBars(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedQualityMarket)
	rows, err := facade.QualityVerify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	var dataMessage, goldenStatus string
	for _, row := range rows {
		switch row.Name {
		case "数据质量门":
			dataMessage = row.Message
		case "回测黄金集门":
			goldenStatus = row.Status
		}
	}
	if goldenStatus != "pass" {
		t.Errorf("the backtest golden gate = %q, want pass", goldenStatus)
	}
	if !strings.Contains(dataMessage, "600000") {
		t.Errorf("message = %q, want it to name the stock that is behind", dataMessage)
	}
	if !strings.Contains(dataMessage, "抽查") {
		t.Errorf("message = %q, want it to say what was checked", dataMessage)
	}
}

// seedQualityMarket writes ten stocks over ten days; one of them stops early,
// the way a broken sync leaves it.
func seedQualityMarket(s *storage.Storage) {
	db := s.DB()
	start := time.Now().AddDate(0, 0, -10)
	latest := ""
	for i := 0; i < 10; i++ {
		date := start.AddDate(0, 0, i).Format("20060102")
		for n := 0; n < 10; n++ {
			code := fmt.Sprintf("%06d", 600000+n)
			if _, err := db.Exec(`INSERT OR IGNORE INTO stockinfo(code,name) VALUES(?,?)`, code, "测试"+code); err != nil {
				return
			}
			if n == 0 && i >= 4 {
				continue
			}
			if _, err := db.Exec(
				`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount) VALUES(?,9,?,10,11,9,10.5,1000,10500)`,
				code, date); err != nil {
				return
			}
			latest = date
		}
	}
	for n := 0; n < 10; n++ {
		code := fmt.Sprintf("%06d", 600000+n)
		last := latest
		if n == 0 {
			last = start.AddDate(0, 0, 3).Format("20060102")
		}
		_, _ = db.Exec(
			`INSERT OR REPLACE INTO kline_sync_state(code,ktype,first_date,last_date,row_count,last_sync_at,status) VALUES(?,9,?,?,?,0,'ok')`,
			code, start.Format("20060102"), last, 10)
	}
}
