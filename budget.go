// Package aibudget tracks the cost of AI calls and enforces spending limits in Laravel Go apps.
//
// Laravel Go has no AI SDK, so the app calls the package around each AI request:
// Check before it, Record after it.
package aibudget

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hardiksolanki/laravel-ai-budget-go/migrations"
)

// Config is the package's settings. A limit of 0 means no limit.
type Config struct {
	// GlobalLimit is the USD the whole app may spend per GlobalPeriod. AI_BUDGET_GLOBAL_LIMIT sets it.
	GlobalLimit float64
	// GlobalPeriod is "day", "week", "month" or "year". AI_BUDGET_GLOBAL_PERIOD sets it; month unless set.
	GlobalPeriod Period
	// OwnerLimit is the USD each owner may spend per OwnerPeriod. AI_BUDGET_OWNER_LIMIT sets it.
	OwnerLimit float64
	// OwnerPeriod works like GlobalPeriod. AI_BUDGET_OWNER_PERIOD sets it.
	OwnerPeriod Period
	// Prices starts as DefaultPrices. Add or change entries in New's configure functions.
	Prices Prices
}

// Budget is the package and the service handlers use.
type Budget struct {
	configure []func(*Config)
	config    Config
}

// New returns the package. Each configure function can change its settings after they are read.
func New(configure ...func(cfg *Config)) *Budget {
	return &Budget{configure: configure}
}

// Register installs the package in an application.
func (b *Budget) Register(app *laravel.Registrar) error {
	env := app.Env()
	usd := func(s string) (float64, error) { return strconv.ParseFloat(s, 64) }

	cfg := Config{
		GlobalLimit:  env.Value("AI_BUDGET_GLOBAL_LIMIT", 0.0, usd),
		GlobalPeriod: env.Value("AI_BUDGET_GLOBAL_PERIOD", Month, ParsePeriod),
		OwnerLimit:   env.Value("AI_BUDGET_OWNER_LIMIT", 0.0, usd),
		OwnerPeriod:  env.Value("AI_BUDGET_OWNER_PERIOD", Month, ParsePeriod),
		Prices:       DefaultPrices(),
	}
	for _, configure := range b.configure {
		configure(&cfg)
	}

	// Register may run more than once, so assign rather than append.
	b.config = cfg

	app.Services(b)
	app.Migrations(migrations.All...)

	return nil
}

// From returns the Budget that ctx's application installed.
func From(ctx context.Context) *Budget {
	return laravel.ServicesOf[*Budget](ctx)
}

// BudgetExceeded is returned by Check once a limit is spent. It renders as 429 Too Many Requests.
type BudgetExceeded struct {
	Scope string // "global" or "owner"
	Limit float64
	Spent float64
}

func (e *BudgetExceeded) Error() string {
	return fmt.Sprintf("AI %s budget exceeded: spent $%.4f of $%.2f", e.Scope, e.Spent, e.Limit)
}

func (*BudgetExceeded) StatusCode() int { return http.StatusTooManyRequests }

// Check returns a *BudgetExceeded once the global budget or owner's budget is spent.
// Pass an empty owner to check only the global budget.
//
// ponytail: checked before the call and without a lock, so the call (or concurrent calls)
// that crosses the limit still goes through. Add a reservation if hard caps matter.
func (b *Budget) Check(ctx context.Context, owner string) error {
	scopes := []struct {
		name   string
		owner  string
		limit  float64
		period Period
	}{
		{"global", "", b.config.GlobalLimit, b.config.GlobalPeriod},
		{"owner", owner, b.config.OwnerLimit, b.config.OwnerPeriod},
	}

	for _, s := range scopes {
		if s.limit <= 0 || (s.name == "owner" && s.owner == "") {
			continue
		}

		spent, err := b.Spent(ctx, s.owner, s.period)
		if err != nil {
			return err
		}
		if spent >= s.limit {
			return &BudgetExceeded{Scope: s.name, Limit: s.limit, Spent: spent}
		}
	}

	return nil
}

// Record stores the call and returns its cost in millionths of a USD. ok is false when the
// model has no price; the row is stored without a cost and does not count toward budgets.
func (b *Budget) Record(ctx context.Context, u Usage) (cost int64, ok bool, err error) {
	cost, ok = b.config.Prices.Cost(u)

	var costMicros *int64
	if ok {
		costMicros = &cost
	}

	err = db.Table("ai_usages").Insert(ctx, db.Values{
		"owner":                    orNil(u.Owner),
		"agent":                    orNil(u.Agent),
		"provider":                 u.Provider,
		"model":                    u.Model,
		"input_tokens":             u.InputTokens,
		"output_tokens":            u.OutputTokens,
		"cache_read_input_tokens":  u.CacheReadInputTokens,
		"cache_write_input_tokens": u.CacheWriteInputTokens,
		"cost_micros":              costMicros,
		"created_at":               date.Now(ctx),
	})

	return cost, ok, err
}

// Spent returns the USD spent in the current period, by one owner or (with "") by everyone.
//
// ponytail: one SUM query per scope per Check. Cache the total if it shows up in profiles.
func (b *Budget) Spent(ctx context.Context, owner string, period Period) (float64, error) {
	micros, err := db.Table("ai_usages").
		WhereGe("created_at", period.Start(date.Now(ctx))).
		When(owner != "", func(q *db.Query) *db.Query {
			return q.WhereEq("owner", owner)
		}).
		Sum[int64](ctx, "cost_micros")

	return float64(micros) / 1_000_000, err
}

// orNil turns an empty string into a nil pointer, which the database stores as NULL.
func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
