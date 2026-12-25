package db

import (
	"context"

	"github.com/jmoiron/sqlx"
)

// Migrate brings existing tables up to date. Every step is safe to run repeatedly.
func Migrate(ctx context.Context, db *sqlx.DB) error {
	// Dollar orders buy small fractions of a share, so shares need 6 decimals.
	// Changing the type rewrites the table, so only do it once.
	_, err := db.ExecContext(ctx, `
		DO $$
		DECLARE t text;
		BEGIN
			FOR t IN
				SELECT table_name FROM information_schema.columns
				WHERE table_schema = current_schema() AND column_name = 'quantity' AND numeric_scale < 6
				  AND table_name IN ('holdings', 'trades', 'pending_orders')
			LOOP
				EXECUTE format('ALTER TABLE %I ALTER COLUMN quantity TYPE NUMERIC(19,6)', t);
			END LOOP;
		END $$`)
	if err != nil {
		return err
	}
	// Set on orders placed in dollars; their quantity is 0 until they are filled
	_, err = db.ExecContext(ctx, `ALTER TABLE pending_orders ADD COLUMN IF NOT EXISTS amount NUMERIC(19,2)`)
	return err
}
