package aibudget

// This file has no framework imports, so its logic can be tested with plain `go test`.

import (
	"fmt"
	"math"
	"time"
)

// Price is USD per million tokens. A zero CacheRead or CacheWrite falls back to Input.
type Price struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

// Prices maps a model name, as you send it to the provider, to its price.
type Prices map[string]Price

// Usage is one AI call, as your app reports it after the provider answers.
type Usage struct {
	// Owner is who pays, such as "user:42". Empty counts only toward the global budget.
	Owner    string
	Agent    string
	Provider string
	Model    string
	// InputTokens is all input tokens, including cache reads and writes.
	InputTokens           int64
	OutputTokens          int64
	CacheReadInputTokens  int64
	CacheWriteInputTokens int64
}

// Cost returns the call's cost in millionths of a USD, and false when the model has no price.
//
// ponytail: flat token prices only. Long-prompt tiers, off-peak rates, and per-image or
// per-second pricing are not counted.
func (p Prices) Cost(u Usage) (int64, bool) {
	price, ok := p[u.Model]
	if !ok {
		return 0, false
	}

	orInput := func(v float64) float64 {
		if v == 0 {
			return price.Input
		}
		return v
	}

	uncached := max(u.InputTokens-u.CacheReadInputTokens-u.CacheWriteInputTokens, 0)

	// tokens × USD per million tokens = millionths of a USD.
	return int64(math.Round(
		float64(uncached)*price.Input +
			float64(u.CacheReadInputTokens)*orInput(price.CacheRead) +
			float64(u.CacheWriteInputTokens)*orInput(price.CacheWrite) +
			float64(u.OutputTokens)*price.Output,
	)), true
}

// Period is the window a budget resets on, in UTC. Weeks start on Monday.
type Period string

const (
	Day   Period = "day"
	Week  Period = "week"
	Month Period = "month"
	Year  Period = "year"
)

// ParsePeriod reads "day", "week", "month" or "year".
func ParsePeriod(s string) (Period, error) {
	switch p := Period(s); p {
	case Day, Week, Month, Year:
		return p, nil
	}
	return "", fmt.Errorf("ai-budget: unknown period %q, use day, week, month or year", s)
}

// Start returns the start of the period that contains t, in UTC.
func (p Period) Start(t time.Time) time.Time {
	t = t.UTC()
	y, m, d := t.Date()

	switch p {
	case Week:
		daysSinceMonday := (int(t.Weekday()) + 6) % 7
		return time.Date(y, m, d-daysSinceMonday, 0, 0, 0, 0, time.UTC)
	case Month:
		return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	case Year:
		return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
	default:
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
}

// DefaultPrices are common models' prices, read from each provider's pricing page on
// 2026-12-15. Standard pay-as-you-go rates at the short-prompt tier. Check them before
// relying on them.
func DefaultPrices() Prices {
	return Prices{
		// OpenAI
		"gpt-6.2-sol":            {Input: 2.00, Output: 10.00, CacheRead: 0.10},
		"gpt-6-luna":             {Input: 0.10, Output: 0.50, CacheRead: 0.01},
		"gpt-6.2-astra":          {Input: 8.00, Output: 40.00, CacheRead: 0.40},
		"text-embedding-3-small": {Input: 0.02},
		// Anthropic (CacheWrite is the 5-minute rate)
		"claude-sonnet-5-5": {Input: 2.00, Output: 10.00, CacheRead: 0.10, CacheWrite: 2.50},
		"claude-haiku-5-5":  {Input: 0.10, Output: 0.50, CacheRead: 0.01, CacheWrite: 0.125},
		"claude-opus-5-5":   {Input: 4.00, Output: 20.00, CacheRead: 0.20, CacheWrite: 5.00},
		"claude-fable-5-2":  {Input: 8.00, Output: 40.00, CacheRead: 0.20, CacheWrite: 10.00},
		// Google Gemini
		"gemini-4-hydrogen":     {Input: 1.50, Output: 7.50, CacheRead: 0.075},
		"gemini-4-carbon":       {Input: 4.00, Output: 20.00, CacheRead: 0.20},
		"gemini-3.1-flash-lite": {Input: 0.25, Output: 1.50, CacheRead: 0.025},
		"gemini-embedding-2":    {Input: 0.20},
		// xAI
		"grok-4.7":                {Input: 2.00, Output: 6.00, CacheRead: 0.50},
		"grok-4.20-non-reasoning": {Input: 1.25, Output: 2.50, CacheRead: 0.20},
		// Mistral
		"mistral-large-4-0":  {Input: 0.70, Output: 2.10, CacheRead: 0.07},
		"mistral-small-2603": {Input: 0.15, Output: 0.60},
		"mistral-embed-2312": {Input: 0.10},
		// DeepSeek (peak-hour rates)
		"deepseek-flash":  {Input: 0.30, Output: 1.20, CacheRead: 0.006},
		"deepseek-v4-pro": {Input: 1.32, Output: 3.96, CacheRead: 0.044},
		// Voyage AI
		"voyage-4": {Input: 0.06},
	}
}
