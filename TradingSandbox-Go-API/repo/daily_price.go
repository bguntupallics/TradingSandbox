package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type DailyPriceRepo struct {
	db *sqlx.DB
}

func NewDailyPriceRepo(db *sqlx.DB) *DailyPriceRepo {
	return &DailyPriceRepo{db: db}
}

func (r *DailyPriceRepo) FindBySymbolAndDate(ctx context.Context, symbol string, date time.Time) (*model.DailyPrice, error) {
	var dp model.DailyPrice
	err := r.db.GetContext(ctx, &dp,
		`SELECT * FROM daily_prices WHERE symbol = $1 AND date = $2`, symbol, date)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &dp, err
}

func (r *DailyPriceRepo) FindBySymbolAndDateRange(ctx context.Context, symbol string, start, end time.Time) ([]model.DailyPrice, error) {
	var prices []model.DailyPrice
	err := r.db.SelectContext(ctx, &prices,
		`SELECT * FROM daily_prices WHERE symbol = $1 AND date >= $2 AND date <= $3 ORDER BY date ASC`,
		symbol, start, end)
	return prices, err
}

func (r *DailyPriceRepo) BatchInsert(ctx context.Context, prices []model.DailyPrice) error {
	if len(prices) == 0 {
		return nil
	}
	_, err := r.db.NamedExecContext(ctx,
		`INSERT INTO daily_prices (symbol, date, closing_price)
		 VALUES (:symbol, :date, :closing_price)
		 ON CONFLICT (symbol, date) DO UPDATE SET closing_price = EXCLUDED.closing_price`,
		prices)
	return err
}

func (r *DailyPriceRepo) DeleteBySymbol(ctx context.Context, symbol string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM daily_prices WHERE symbol = $1`, symbol)
	return err
}

func (r *DailyPriceRepo) DeleteAll(ctx context.Context) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM daily_prices`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
