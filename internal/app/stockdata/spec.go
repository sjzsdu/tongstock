package stockdata

import (
	"strings"

	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// MarketForCode infers the sub-market for a security code. Both the CLI and
// the desktop app must build identical DataSpecs so they share one freshness
// decision, watermark record and diagnostics entry for the same code.
//
// "SH" / "SZ" / "BJ" come from the 6 / 0,3 / 8,4 prefixes; anything else
// falls back to "CN-A", matching the CLI's historical behaviour.
func MarketForCode(code string) string {
	c := strings.TrimSpace(code)
	switch {
	case strings.HasPrefix(c, "6"):
		return "SH"
	case strings.HasPrefix(c, "0") || strings.HasPrefix(c, "3"):
		return "SZ"
	case strings.HasPrefix(c, "8") || strings.HasPrefix(c, "4"):
		return "BJ"
	}
	return "CN-A"
}

// QuoteSpec builds the canonical quote read spec.
func QuoteSpec(code string) DataSpec {
	return DataSpec{Type: DataQuote, Market: MarketForCode(code), Code: code}
}

// FinanceSpec builds the canonical finance snapshot read spec.
func FinanceSpec(code string) DataSpec {
	return DataSpec{Type: DataFinance, Market: MarketForCode(code), Code: code}
}

// DayKlineSpec builds the canonical daily K-line spec. KType is mandatory:
// an empty KType makes validateRequest reject the request outright.
func DayKlineSpec(code string) DataSpec {
	return DataSpec{
		Type: DataKline, Market: MarketForCode(code), Code: code,
		Granularity: "day", KType: tdx.ParseKlineType("day"),
	}
}
