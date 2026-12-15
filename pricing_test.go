package aibudget

import (
	"testing"
	"time"
)

func TestCostSplitsCachedAndUncachedTokens(t *testing.T) {
	usage := Usage{Model: "gpt-6.2-sol", InputTokens: 1000, OutputTokens: 500, CacheReadInputTokens: 400}

	// 600 × $2 + 400 × $0.10 + 500 × $10, per million tokens = 6,240 millionths of a USD.
	if got, ok := DefaultPrices().Cost(usage); !ok || got != 6240 {
		t.Fatalf("Cost = %d, %v; want 6240, true", got, ok)
	}

	usage.Model = "unpriced"
	if _, ok := DefaultPrices().Cost(usage); ok {
		t.Fatal("an unpriced model should have no cost")
	}

	// No cache price: cache reads are charged at the input price.
	usage.Model = "mine"
	if got, _ := (Prices{"mine": {Input: 1, Output: 1}}).Cost(usage); got != 1500 {
		t.Fatalf("Cost = %d; want 1500", got)
	}
}

func TestPeriodsStartAtUTCBoundaries(t *testing.T) {
	// 2026-12-15 is a Tuesday. The input is in another zone on purpose.
	now := time.Date(2026, 12, 15, 20, 0, 0, 0, time.FixedZone("IST", 5*3600+1800)) // 14:30 UTC

	cases := map[Period]string{
		Day:   "2026-12-15T00:00:00Z",
		Week:  "2026-12-14T00:00:00Z",
		Month: "2026-12-01T00:00:00Z",
		Year:  "2026-01-01T00:00:00Z",
	}
	for period, want := range cases {
		if got := period.Start(now).Format(time.RFC3339); got != want {
			t.Errorf("%s start = %s; want %s", period, got, want)
		}
	}

	// A Monday and a Sunday both land on that Monday; a Sunday that starts a month crosses back.
	for _, day := range []int{14, 20} {
		if got := Week.Start(time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC)).Day(); got != 14 {
			t.Errorf("week of Dec %d starts on %d; want 14", day, got)
		}
	}
	if got := Week.Start(time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)).Format("2006-01-02"); got != "2026-10-26" {
		t.Errorf("week of 2026-11-01 starts %s; want 2026-10-26", got)
	}

	if _, err := ParsePeriod("fortnight"); err == nil {
		t.Error("ParsePeriod should reject unknown periods")
	}
}
