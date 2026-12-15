package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAiUsagesTable(ctx context.Context) error {
	return schema.Create(ctx, "ai_usages", func(table *schema.Blueprint) {
		table.ID()
		table.String("owner").Nullable()
		table.String("agent").Nullable()
		table.String("provider")
		table.String("model")
		table.BigInteger("input_tokens")
		table.BigInteger("output_tokens")
		table.BigInteger("cache_read_input_tokens")
		table.BigInteger("cache_write_input_tokens")
		table.BigInteger("cost_micros").Nullable() // millionths of a USD
		table.Timestamp("created_at")

		table.Index("created_at")
		table.Index("owner", "created_at")
	})
}
