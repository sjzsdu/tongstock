package stockdata

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// quoteBatchSize bounds how many codes one upstream call asks for: the
// protocol carries the count in a 16-bit field and a watchlist is far below
// this, so the bound only keeps a caller from handing in the whole market.
const quoteBatchSize = 200

// QuoteBatchProvider is the half of a Provider that fetches the quotes of
// many securities in one upstream call. A provider without it still serves
// every single-code read; a batch refresh then fails and the caller keeps the
// figures it had.
type QuoteBatchProvider interface {
	SyncQuotes(ctx context.Context, codes []string) (map[string]*protocol.QuoteItem, SyncMetadata, error)
}

// QuoteRecord is one quote of the local snapshot: the figures the market last
// gave and when it gave them.
type QuoteRecord struct {
	Quote *protocol.QuoteItem
	AsOf  time.Time
}

// QuoteRefresh is what one refresh of a batch of quotes did: the codes whose
// snapshot now carries the market's figures, and why the others do not.
type QuoteRefresh struct {
	Refreshed []string
	Failed    map[string]string
	AsOf      time.Time
}

// FailedCount is how many codes the upstream had no usable quote for.
func (r QuoteRefresh) FailedCount() int { return len(r.Failed) }

// RefreshQuotes fetches the quotes of codes upstream in one call and records
// each in the local snapshot, so that every reader — the list pages included —
// shows the same figures afterwards without a network call of its own. The
// codes keep the order they were asked in; a code the upstream had nothing for
// is reported and its earlier figures stay where they are, because a missing
// quote is not a price of zero.
func (s *Service) RefreshQuotes(ctx context.Context, codes []string) (QuoteRefresh, error) {
	clean := normalizeQuoteCodes(codes)
	if len(clean) == 0 {
		return QuoteRefresh{}, &Error{Code: ErrInvalidRequest, Op: "validate", Err: errors.New("没有要刷新的证券代码")}
	}
	if len(clean) > quoteBatchSize {
		clean = clean[:quoteBatchSize]
	}
	batch, ok := s.provider.(QuoteBatchProvider)
	if !ok {
		return QuoteRefresh{}, &Error{Code: ErrUpstream, Op: "provider_sync", Err: errors.New("当前数据源不支持批量行情")}
	}
	items, metadata, err := batch.SyncQuotes(ctx, clean)
	if err != nil {
		code := ErrUpstream
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			code = ErrUpstreamTimeout
		}
		return QuoteRefresh{}, &Error{Code: code, Op: "provider_sync", Err: err}
	}
	if metadata.SourceUpdatedAt.IsZero() {
		metadata.SourceUpdatedAt = s.clock.Now()
	}
	out := QuoteRefresh{Failed: make(map[string]string, len(clean))}
	for _, code := range clean {
		item := items[code]
		if item == nil || item.Code == "" {
			out.Failed[code] = "上游没有返回该证券的行情"
			continue
		}
		if item.Price <= 0 {
			// A suspended security can come back with no price. Recording it
			// would overwrite the last real figures with a zero.
			out.Failed[code] = "上游返回的现价为 0"
			continue
		}
		spec := QuoteSpec(code)
		if err := validateDataset(spec, Dataset{Quote: item}, TimeRange{}, false); err != nil {
			out.Failed[code] = err.Error()
			continue
		}
		if err := s.repository.SaveSynced(ctx, spec, Dataset{Quote: item}, metadata); err != nil {
			out.Failed[code] = err.Error()
			continue
		}
		out.Refreshed = append(out.Refreshed, code)
	}
	out.AsOf = metadata.SourceUpdatedAt
	if len(out.Refreshed) == 0 {
		return out, &Error{Code: ErrUpstream, Op: "provider_sync", Err: errors.New("上游没有返回任何可用行情")}
	}
	return out, nil
}

// CachedQuotes reads the quotes the local snapshot holds for codes, without an
// upstream call: the figures the last refresh recorded, and when. A code with
// no snapshot is left out, so the caller can tell a quote it has from one it
// has to ask for.
func (s *Service) CachedQuotes(ctx context.Context, codes []string) map[string]QuoteRecord {
	clean := normalizeQuoteCodes(codes)
	out := make(map[string]QuoteRecord, len(clean))
	for _, code := range clean {
		spec := QuoteSpec(code)
		coverage, err := s.repository.InspectCoverage(ctx, spec)
		if err != nil || !coverage.Exists {
			continue
		}
		dataset, err := s.repository.Query(ctx, spec)
		if err != nil || dataset.Quote == nil {
			continue
		}
		out[code] = QuoteRecord{Quote: dataset.Quote, AsOf: coverage.SourceUpdatedAt}
	}
	return out
}

// normalizeQuoteCodes trims the codes, drops the market prefix and the
// duplicates, and keeps the order they were asked in: the same code written
// sh600519, 600519.SH or 600519 is one security, and one snapshot row.
func normalizeQuoteCodes(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		code = normalizeSecurityCode(strings.TrimSpace(code))
		if idx := strings.IndexAny(code, ".~/"); idx > 0 {
			code = code[:idx]
		}
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

// QuoteTimeOf is how a quote's time is written beside the figures it carries:
// the clock while that quote is the market's, the date and the clock once it is
// only the last session's.
func QuoteTimeOf(asOf time.Time, now time.Time) string {
	if asOf.IsZero() {
		return ""
	}
	asOf = asOf.In(now.Location())
	if asOf.Format("20060102") == now.Format("20060102") {
		return asOf.Format("15:04:05")
	}
	return asOf.Format("01-02 15:04")
}
