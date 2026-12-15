# Laravel AI Budget for Laravel Go

Cost tracking and spending limits for AI calls in [Laravel Go](https://laravel.com/go) apps.

Laravel Go has no AI SDK yet, so your app calls this package around each AI request: `Check` before it, `Record` after it. Every call is stored in an `ai_usages` table with its tokens and cost, and `Check` refuses calls once a budget is spent.

> **Status:** written against Laravel Go v0.3.0 from its docs. The pricing and period code is tested; the framework code has not been compiled yet, because it needs Go 1.27.

## Install

```bash
go get github.com/hardiksolanki/laravel-ai-budget-go
```

For a local copy, run `go work init . ../laravel-ai-budget-go` in your app instead.

List the package in `bootstrap/app.go`:

```go
import aibudget "github.com/hardiksolanki/laravel-ai-budget-go"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{aibudget.New()},
		// ...
	}
}
```

Create the table:

```bash
laravel migrate
```

## Configure

Limits are in USD and read from `.env`. Leave a limit out (or set 0) for no limit. Periods are `day`, `week` (from Monday), `month` or `year`, in UTC.

```ini
AI_BUDGET_GLOBAL_LIMIT=200
AI_BUDGET_GLOBAL_PERIOD=month
AI_BUDGET_OWNER_LIMIT=2
AI_BUDGET_OWNER_PERIOD=day
```

The package ships prices for common OpenAI, Anthropic, Gemini, xAI, Mistral, DeepSeek and Voyage models, read from the providers' pricing pages on 2026-12-15. Check them before relying on them. Add or change prices in `New`:

```go
aibudget.New(func(cfg *aibudget.Config) {
	cfg.Prices["my-model"] = aibudget.Price{Input: 3.00, Output: 15.00, CacheRead: 0.30}
})
```

A model with no price is still recorded, but with no cost, so it does not count toward budgets.

## Use

```go
func Ask(r *web.Request) *web.Response {
	user := r.User[models.User]()
	owner := fmt.Sprintf("user:%d", user.ID)
	budget := aibudget.From(r)

	// A *BudgetExceeded renders as 429 Too Many Requests.
	if err := budget.Check(r, owner); err != nil {
		return web.Fail(err)
	}

	reply, err := callYourAIClient(r)
	if err != nil {
		return web.Fail(err)
	}

	if _, _, err := budget.Record(r, aibudget.Usage{
		Owner:                owner,
		Provider:             "anthropic",
		Model:                "claude-sonnet-5-5",
		InputTokens:          reply.InputTokens,
		OutputTokens:         reply.OutputTokens,
		CacheReadInputTokens: reply.CacheReadTokens,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Text(reply.Text)
}
```

`InputTokens` is all input tokens, including cache reads and writes. Map your client's fields to match.

Check spending:

```go
spent, err := aibudget.From(ctx).Spent(ctx, "user:42", aibudget.Month) // USD this user spent this month
total, err := aibudget.From(ctx).Spent(ctx, "", aibudget.Day)          // USD everyone spent today
```

## Limits

- Budgets are checked before a call, so the call that crosses the limit still completes.
- Prices are flat token prices. Long-prompt tiers, off-peak discounts, and per-image or per-second pricing are not counted.
- Calls you don't `Record` are not counted.

## Test

```bash
go test ./...
```
