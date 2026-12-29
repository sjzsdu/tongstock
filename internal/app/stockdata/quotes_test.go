package stockdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// quoteBatchFunc is a provider that answers a batch of quotes the way the TDX
// server does: one call for the whole list.
type quoteBatchFunc func(context.Context, []string) (map[string]*protocol.QuoteItem, SyncMetadata, error)

func (fn quoteBatchFunc) Sync(ctx context.Context, request SyncRequest) (Dataset, SyncMetadata, error) {
	return Dataset{}, SyncMetadata{}, errors.New("single-code sync must not be called")
}

func (fn quoteBatchFunc) SyncQuotes(ctx context.Context, codes []string) (map[string]*protocol.QuoteItem, SyncMetadata, error) {
	return fn(ctx, codes)
}

func newQuoteService(t *testing.T, provider Provider) (*Service, *SQLiteRepository) {
	t.Helper()
	_, repository := testRepository(t)
	now := time.Date(2026, 12, 29, 10, 30, 0, 0, time.Local)
	service, err := NewService(repository, provider, NewMarketFreshnessPolicy(WeekdayCalendar{}, time.Local), fixedClock{now})
	if err != nil {
		t.Fatal(err)
	}
	return service, repository
}

// TestRefreshQuotesRecordsTheBatchInTheSnapshot checks that one upstream call
// answers the whole list: the codes are deduplicated and the figures land in the
// local snapshot every reader shares, so the rows can be read without a network
// call of their own.
func TestRefreshQuotesRecordsTheBatchInTheSnapshot(t *testing.T) {
	var asked []string
	service, _ := newQuoteService(t, quoteBatchFunc(func(_ context.Context, codes []string) (map[string]*protocol.QuoteItem, SyncMetadata, error) {
		asked = codes
		return map[string]*protocol.QuoteItem{
			"600519": {Code: "600519", Price: 1700.5, LastClose: 1688.5, Amount: 9999},
			"000001": {Code: "000001", Price: 12.3, LastClose: 12.0, Amount: 1234},
		}, SyncMetadata{SourceUpdatedAt: time.Date(2026, 12, 29, 10, 29, 55, 0, time.Local), Quality: "validated"}, nil
	}))
	result, err := service.RefreshQuotes(context.Background(), []string{"600519", "sh000001", "600519.SH"})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || asked[0] != "600519" || asked[1] != "000001" {
		t.Fatalf("the batch asked for %v, want the two codes once each", asked)
	}
	if len(result.Refreshed) != 2 || result.FailedCount() != 0 {
		t.Fatalf("refreshed %v, failed %v", result.Refreshed, result.Failed)
	}
	quotes := service.CachedQuotes(context.Background(), []string{"600519", "000001"})
	if got := quotes["600519"].Quote.Price; got != 1700.5 {
		t.Errorf("the snapshot holds %v for 600519, want the price the market gave", got)
	}
	if quotes["600519"].AsOf.IsZero() {
		t.Error("the snapshot does not say when the market gave the figures")
	}
}

// TestRefreshQuotesKeepsTheEarlierFiguresOfAZeroQuote checks that a suspended
// security, which comes back with no price, does not overwrite the last real
// figures with a zero: it is reported as not refreshed and the row keeps what
// it had.
func TestRefreshQuotesKeepsTheEarlierFiguresOfAZeroQuote(t *testing.T) {
	service, repository := newQuoteService(t, quoteBatchFunc(func(context.Context, []string) (map[string]*protocol.QuoteItem, SyncMetadata, error) {
		return map[string]*protocol.QuoteItem{
			"600519": {Code: "600519", Price: 0},
			"000001": {Code: "000001", Price: 12.3, LastClose: 12.0},
		}, SyncMetadata{SourceUpdatedAt: time.Now(), Quality: "validated"}, nil
	}))
	spec := QuoteSpec("600519")
	if err := repository.SaveSynced(context.Background(), spec,
		Dataset{Quote: &protocol.QuoteItem{Code: "600519", Price: 1650, LastClose: 1640}},
		SyncMetadata{SourceUpdatedAt: time.Now().Add(-time.Hour), Quality: "validated"}); err != nil {
		t.Fatal(err)
	}
	result, err := service.RefreshQuotes(context.Background(), []string{"600519", "000001"})
	if err != nil {
		t.Fatal(err)
	}
	if _, reported := result.Failed["600519"]; !reported {
		t.Errorf("the zero quote of 600519 was not reported: %v", result.Failed)
	}
	quotes := service.CachedQuotes(context.Background(), []string{"600519"})
	if got := quotes["600519"].Quote.Price; got != 1650 {
		t.Errorf("the snapshot holds %v for 600519, want the earlier 1650 kept", got)
	}
}

// TestRefreshQuotesSaysWhenNothingCameBack checks that a batch the upstream had
// no usable quote for fails instead of reporting an empty success, so the page
// can say the figures on screen are the older ones.
func TestRefreshQuotesSaysWhenNothingCameBack(t *testing.T) {
	service, _ := newQuoteService(t, quoteBatchFunc(func(context.Context, []string) (map[string]*protocol.QuoteItem, SyncMetadata, error) {
		return map[string]*protocol.QuoteItem{}, SyncMetadata{}, nil
	}))
	if _, err := service.RefreshQuotes(context.Background(), []string{"600519"}); err == nil {
		t.Fatal("a batch with no quote reported success")
	}
}

// TestCachedQuotesLeavesOutWhatTheSnapshotDoesNotHave checks that a code with no
// snapshot is absent from the answer: the caller can then tell the figures it
// has from the ones it has to ask for.
func TestCachedQuotesLeavesOutWhatTheSnapshotDoesNotHave(t *testing.T) {
	service, _ := newQuoteService(t, quoteBatchFunc(func(context.Context, []string) (map[string]*protocol.QuoteItem, SyncMetadata, error) {
		return nil, SyncMetadata{}, errors.New("no network")
	}))
	quotes := service.CachedQuotes(context.Background(), []string{"600519", "000001"})
	if len(quotes) != 0 {
		t.Errorf("an empty snapshot answered for %v", quotes)
	}
}
