-- +goose Up
CREATE TABLE prices (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticker     TEXT           NOT NULL,
    price      NUMERIC(20, 8) NOT NULL,
    fetched_at BIGINT         NOT NULL
);

CREATE INDEX idx_prices_ticker_fetched_at ON prices (ticker, fetched_at);

-- +goose Down
DROP TABLE prices;
