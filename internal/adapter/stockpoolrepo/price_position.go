package stockpoolrepo

import (
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// PriceRange is the recent close range used to place a stock's latest price
// on a 0-100 scale: 0 means it sits at the period low, 100 at the period high.
type PriceRange struct {
	Min float64
	Max float64
	Has bool
}

// PricePositionDays is the lookback window for the "low price position" filter.
const PricePositionDays = stockinfo.DefaultPricePositionDays

// PriceRanges returns, for each requested code, the min and max close over the
// most recent PricePositionDays daily bars. Codes without enough bars are
// absent from the result. A single SQL statement with a window function keeps
// this to one round trip instead of one query per stock.
// applyPricePositions fills StockInfo.PricePosition for the requested infos when
// their recent daily bars are available. Errors are ignored: a missing range
// simply leaves the stock without a position, which then fails a pricePosition
// condition instead of poisoning the whole pool.
// ApplyPricePositions fills StockInfo.PricePosition for the requested infos when
// their recent daily bars are available.
// PricePositionDaysFromFilters collects the distinct lookback windows (in
// days) that the pricePosition conditions of a pool need, defaulting to
// PricePositionDays when a condition does not set one.
func PricePositionDaysFromFilters(filters []stockpool.StockPoolFilter) []int {
	seen := make(map[int]bool)
	var out []int
	for _, f := range filters {
		if f.Field != "pricePosition" {
			continue
		}
		d := f.Days
		if d <= 0 {
			d = PricePositionDays
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

func ApplyPricePositions(s *storage.Storage, infos []stockinfo.StockInfo, days ...int) {
	applyPricePositions(s, infos, days...)
}

func applyPricePositions(s *storage.Storage, infos []stockinfo.StockInfo, days ...int) {
	needed := make(map[int]bool)
	for _, d := range days {
		if d <= 0 {
			d = PricePositionDays
		}
		needed[d] = true
	}
	if len(needed) == 0 {
		needed[PricePositionDays] = true
	}
	codes := make([]string, 0, len(infos))
	for i := range infos {
		codes = append(codes, infos[i].Code)
	}
	for d := range needed {
		ranges, err := PriceRanges(s, codes, d)
		if err != nil {
			continue
		}
		for i := range infos {
			if infos[i].PricePositions == nil {
				infos[i].PricePositions = make(map[int]float64)
			}
			if r, ok := ranges[infos[i].Code]; ok && r.Has && r.Max > r.Min {
				pos := (infos[i].Price - r.Min) / (r.Max - r.Min) * 100
				if pos < 0 {
					pos = 0
				}
				if pos > 100 {
					pos = 100
				}
				infos[i].PricePositions[d] = pos
				if d == PricePositionDays {
					infos[i].PricePosition = pos
					infos[i].HasPricePosition = true
				}
			}
		}
	}
}

func ph(s *storage.Storage, n int) string {
	if s != nil && s.Dialect() == storage.Postgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func PriceRanges(s *storage.Storage, codes []string, days int) (map[string]PriceRange, error) {
	out := make(map[string]PriceRange, len(codes))
	if s == nil || len(codes) == 0 {
		return out, nil
	}
	if days <= 0 {
		days = PricePositionDays
	}

	placeholders := make([]string, 0, len(codes))
	args := make([]interface{}, 0, len(codes)+1)
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		placeholders = append(placeholders, ph(s, len(args)+1))
		args = append(args, code)
	}
	if len(placeholders) == 0 {
		return out, nil
	}
	args = append(args, days)

	query := fmt.Sprintf(`
		SELECT code, MIN(close), MAX(close)
		FROM (
			SELECT code, close,
				ROW_NUMBER() OVER (PARTITION BY code ORDER BY date DESC) AS rn
			FROM kline_latest
			WHERE ktype = 9 AND code IN (%s)
		)
		WHERE rn <= %s
		GROUP BY code
	`, strings.Join(placeholders, ","), ph(s, len(args)))

	rows, err := s.DB().Query(query, args...)
	if err != nil {
		return out, fmt.Errorf("price ranges: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var code string
		var min, max float64
		if err := rows.Scan(&code, &min, &max); err != nil {
			return out, fmt.Errorf("price ranges scan: %w", err)
		}
		if max > min {
			out[code] = PriceRange{Min: min, Max: max, Has: true}
		}
	}
	return out, rows.Err()
}
