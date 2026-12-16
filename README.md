# Laravel AI Budget for Laravel Go

Cost tracking and spending limits for AI calls in [Laravel Go](https://laravel.com/go) apps.

Laravel Go has no AI SDK yet, so your app calls this package around each AI request: `Check` before it, `Record` after it. Every recorded call is stored in an `ai_usages` table with its tokens and its cost in USD, and `Check` refuses calls once a budget is spent.

- Works with any AI client: you report the tokens, the package does the rest
- Prices for common OpenAI, Anthropic, Gemini, xAI, Mistral, DeepSeek and Voyage models built in
- A global budget and a per-owner budget (user, team, tenant, anything you can name as a string)
- `BudgetExceeded` renders as `429 Too Many Requests` on its own
- The pricing and period logic has no framework imports and is unit tested

> **Status:** written against Laravel Go v0.3.0 from its docs. The pricing and period code is tested; the framework code has not been compiled yet, because it needs Go 1.27.

## Contents

- [Requirements](#requirements)
- [Installation](#installation)
- [How it works](#how-it-works)
- [Configuration](#configuration)
  - [Budgets](#budgets)
  - [Prices](#prices)
- [Usage](#usage)
  - [Checking and recording a call](#checking-and-recording-a-call)
  - [Reporting tokens](#reporting-tokens)
  - [Handling a spent budget](#handling-a-spent-budget)
  - [Choosing who pays](#choosing-who-pays)
  - [Checking spend](#checking-spend)
  - [Querying usage](#querying-usage)
- [API reference](#api-reference)
- [The `ai_usages` table](#the-ai_usages-table)
- [How cost is calculated](#how-cost-is-calculated)
- [Known limits](#known-limits)
- [Testing](#testing)
- [License](#license)

## Requirements

| | Version |
|---|---|
| Go | 1.27 or later |
| Laravel Go (`go.laravel.com`) | 0.3.0 |

## Installation

```bash
go get github.com/hardiksolanki/laravel-ai-budget-go
```

For a local copy, run this in your app instead:

```bash
go work init . ../laravel-ai-budget-go
```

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

Registering the package adds its migration to your app's, so `migrate` creates the `ai_usages` table:

```bash
laravel migrate
```

## How it works

When the app boots, the package reads its limits from `.env`, starts from the built-in price list, runs any configure functions you passed to `New`, and registers itself as a service.

In a handler:

1. **`Check`** sums what has been spent in the current period and returns a `*BudgetExceeded` if the global budget or the owner's budget is reached. Return it before calling the provider and nothing is billed.
2. Your app calls its AI client.
3. **`Record`** works out the cost from the price list and inserts one row into `ai_usages`.

## Configuration

### Budgets

Limits are in USD and read from `.env`. Leave a limit out, or set it to `0`, for no limit.

```ini
AI_BUDGET_GLOBAL_LIMIT=200
AI_BUDGET_GLOBAL_PERIOD=month
AI_BUDGET_OWNER_LIMIT=2
AI_BUDGET_OWNER_PERIOD=day
```

| Variable | Default | Meaning |
|---|---|---|
| `AI_BUDGET_GLOBAL_LIMIT` | `0` (no limit) | USD the whole app may spend per period |
| `AI_BUDGET_GLOBAL_PERIOD` | `month` | `day`, `week`, `month` or `year` |
| `AI_BUDGET_OWNER_LIMIT` | `0` (no limit) | USD each owner may spend per period |
| `AI_BUDGET_OWNER_PERIOD` | `month` | `day`, `week`, `month` or `year` |

Periods are calendar periods in UTC, not rolling windows: `day` starts at midnight UTC, `week` on Monday, `month` on the 1st, `year` on 1 January. Any other period name is rejected with an error.

You can also set limits in code. A configure function runs after `.env` is read, so it wins:

```go
aibudget.New(func(cfg *aibudget.Config) {
	cfg.OwnerLimit = 5
	cfg.OwnerPeriod = aibudget.Week
})
```

### Prices

Prices are USD per **million** tokens, keyed by the model name you send to the provider. A zero `CacheRead` or `CacheWrite` falls back to `Input`.

```go
type Price struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}
```

The package ships prices for these models, read from each provider's pricing page on 2026-12-15 at standard pay-as-you-go, short-prompt rates. Prices change: check them before you rely on them.

| Provider | Models |
|---|---|
| OpenAI | `gpt-6.2-sol`, `gpt-6-luna`, `gpt-6.2-astra`, `text-embedding-3-small` |
| Anthropic | `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-opus-5-5`, `claude-fable-5-2` (cache writes at the 5-minute rate) |
| Google Gemini | `gemini-4-hydrogen`, `gemini-4-carbon`, `gemini-3.1-flash-lite`, `gemini-embedding-2` |
| xAI | `grok-4.7`, `grok-4.20-non-reasoning` |
| Mistral | `mistral-large-4-0`, `mistral-small-2603`, `mistral-embed-2312` |
| DeepSeek | `deepseek-flash`, `deepseek-v4-pro` (peak-hour rates) |
| Voyage AI | `voyage-4` |

Add or change prices in `New`:

```go
aibudget.New(func(cfg *aibudget.Config) {
	cfg.Prices["my-model"] = aibudget.Price{Input: 3.00, Output: 15.00, CacheRead: 0.30}
	delete(cfg.Prices, "gpt-6-luna")
})
```

Or replace the whole list:

```go
aibudget.New(func(cfg *aibudget.Config) {
	cfg.Prices = aibudget.Prices{
		"my-model": {Input: 3.00, Output: 15.00},
	}
})
```

A model with no price is still recorded, with a `NULL` cost, and does not count toward budgets. `Record` returns `ok == false` so you can log it.

## Usage

### Checking and recording a call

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
		Agent:                "support",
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

`aibudget.From(ctx)` returns the `*Budget` your application installed. It takes any `context.Context`, including a `*web.Request`, so it works in jobs and commands as well as handlers.

### Reporting tokens

`InputTokens` is **all** input tokens, including cache reads and cache writes. The package subtracts the cached ones itself. Map your client's fields to match:

| Provider reports | Set `InputTokens` to |
|---|---|
| Total input, with cached tokens counted inside it (OpenAI, Gemini) | the total |
| Uncached input separately from cache reads and writes (Anthropic) | uncached + cache reads + cache writes |

`Agent` is a free-form label (an agent, feature or endpoint name) so you can group costs later. `Owner` and `Agent` may be empty.

### Handling a spent budget

`Check` returns a `*aibudget.BudgetExceeded` once a limit is reached:

| Field | Type | Value |
|---|---|---|
| `Scope` | `string` | `"global"` or `"owner"` |
| `Limit` | `float64` | the limit in USD |
| `Spent` | `float64` | what was spent in the period, in USD |

It implements `StatusCode() int` returning `429`, so `web.Fail(err)` answers `429 Too Many Requests` with no extra code. To answer differently, test for it with `errors.As`:

```go
var exceeded *aibudget.BudgetExceeded
if err := budget.Check(r, owner); errors.As(err, &exceeded) {
	if exceeded.Scope == "owner" {
		return web.Text("You have used your AI allowance for today.")
	}
	return web.Text("AI features are paused until next month.")
} else if err != nil {
	return web.Fail(err) // a database error
}
```

`Check` can also return a database error, so always handle a non-nil error.

### Choosing who pays

The owner is any string you choose. Use a prefix so different kinds of owner never collide:

```go
owner := fmt.Sprintf("user:%d", user.ID)   // bill the user
owner := fmt.Sprintf("team:%d", team.ID)   // bill their team
owner := fmt.Sprintf("tenant:%s", tenant)  // bill a tenant
```

Pass the same owner to `Check` and `Record`. An empty owner skips the owner budget in `Check` and stores the row with a `NULL` owner, so it counts only toward the global budget.

### Checking spend

```go
budget := aibudget.From(ctx)

spent, err := budget.Spent(ctx, "user:42", aibudget.Month) // USD this user spent this month
total, err := budget.Spent(ctx, "", aibudget.Day)          // USD everyone spent today
```

Show a user what they have left:

```go
spent, err := budget.Spent(r, owner, aibudget.Day)
if err != nil {
	return web.Fail(err)
}
left := max(0, 2.00-spent)
```

### Querying usage

`ai_usages` is an ordinary table, so use the query builder for reports:

```go
// Cost per model this month, in millionths of a USD
start := aibudget.Month.Start(date.Now(ctx))

for _, model := range []string{"claude-sonnet-5-5", "gpt-6.2-sol"} {
	micros, err := db.Table("ai_usages").
		WhereGe("created_at", start).
		WhereEq("model", model).
		Sum[int64](ctx, "cost_micros")
	// ...
}
```

Or in SQL:

```sql
SELECT model, SUM(cost_micros) / 1000000.0 AS usd, SUM(input_tokens) AS input, SUM(output_tokens) AS output
FROM ai_usages
WHERE created_at >= '2026-12-01'
GROUP BY model
ORDER BY usd DESC;

-- Models being used without a price
SELECT DISTINCT model FROM ai_usages WHERE cost_micros IS NULL;
```

You can also price a call without storing it:

```go
micros, ok := aibudget.DefaultPrices().Cost(aibudget.Usage{Model: "gpt-6.2-sol", InputTokens: 1000, OutputTokens: 500})
```

## API reference

| Name | Description |
|---|---|
| `New(configure ...func(*Config)) *Budget` | Returns the package for `laravel.Options.Packages`. |
| `From(ctx) *Budget` | The `*Budget` the app installed. |
| `(*Budget).Check(ctx, owner) error` | `*BudgetExceeded` when a limit is spent, a database error, or `nil`. |
| `(*Budget).Record(ctx, Usage) (cost int64, ok bool, err error)` | Stores the call. `cost` is in millionths of a USD; `ok` is false when the model has no price. |
| `(*Budget).Spent(ctx, owner, Period) (float64, error)` | USD spent in the current period, by one owner or (with `""`) everyone. |
| `Config` | `GlobalLimit`, `GlobalPeriod`, `OwnerLimit`, `OwnerPeriod`, `Prices`. |
| `Usage` | `Owner`, `Agent`, `Provider`, `Model`, `InputTokens`, `OutputTokens`, `CacheReadInputTokens`, `CacheWriteInputTokens`. |
| `Price`, `Prices` | A model's price, and a map of model name to price. |
| `(Prices).Cost(Usage) (int64, bool)` | A call's cost in millionths of a USD, without storing it. |
| `DefaultPrices() Prices` | A fresh copy of the built-in price list. |
| `Period`: `Day`, `Week`, `Month`, `Year` | A budget period. |
| `ParsePeriod(string) (Period, error)` | Reads `day`, `week`, `month` or `year`. |
| `(Period).Start(time.Time) time.Time` | Start of the period containing the time, in UTC. |
| `BudgetExceeded` | `Scope`, `Limit`, `Spent`; renders as 429. |

## The `ai_usages` table

| Column | Type | Notes |
|---|---|---|
| `id` | big integer | |
| `owner` | string, nullable | who paid, e.g. `user:42` |
| `agent` | string, nullable | your label for the agent or feature |
| `provider` | string | e.g. `anthropic` |
| `model` | string | the model name you reported |
| `input_tokens` | big integer | includes cached tokens |
| `output_tokens` | big integer | |
| `cache_read_input_tokens` | big integer | `0` when not reported |
| `cache_write_input_tokens` | big integer | `0` when not reported |
| `cost_micros` | big integer, nullable | millionths of a USD; `NULL` when the model has no price |
| `created_at` | timestamp | |

Indexes: `created_at`, and `(owner, created_at)` for per-owner sums.

Cost is stored as a whole number of millionths of a dollar so sums do not drift. Divide by `1_000_000` for USD.

## How cost is calculated

```
cost_micros = max(input_tokens − cache_read − cache_write, 0) × Input
            + cache_read    × CacheRead  (or Input when 0)
            + cache_write   × CacheWrite (or Input when 0)
            + output_tokens × Output
```

Prices are USD per million tokens, so tokens × price gives millionths of a USD directly. The result is rounded to the nearest micro-dollar.

Example: 1,000 input tokens (400 of them cache reads) and 500 output tokens on `gpt-6.2-sol` (input 2.00, cache read 0.10, output 10.00):

```
600 × 2.00 + 400 × 0.10 + 500 × 10.00 = 6,240 micros = $0.00624
```

## Known limits

- **Soft limits.** Budgets are checked before a call, without a lock. The call that crosses the limit still completes, and calls running at the same moment can each pass the check. Expect a small overshoot, not a hard cap.
- **Only what you record counts.** A call you don't `Record`, or one that fails before you record it, is not counted.
- **Flat token prices.** Long-prompt tiers, off-peak discounts, and per-image or per-second pricing are not counted.
- **One query per check.** Each `Check` runs one `SUM` query per active budget. The indexes keep it cheap; cache the total if it shows up in profiles.
- **UTC and USD only.** Periods reset in UTC, and prices and limits are in one currency.

## Testing

```bash
go test ./...
```

The tests cover cost calculation (cached and uncached tokens, unpriced models, the cache-price fallback) and period boundaries (UTC conversion, Monday weeks across month ends, invalid periods). They need no database.

## License

Released under the MIT License. See [LICENSE](LICENSE).
