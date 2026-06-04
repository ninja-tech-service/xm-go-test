CREATE TABLE companies (
    id                  UUID PRIMARY KEY,
    name                VARCHAR(15)  NOT NULL,
    description         VARCHAR(3000),
    amount_of_employees INTEGER      NOT NULL,
    registered          BOOLEAN      NOT NULL,
    type                VARCHAR(20)  NOT NULL
        CHECK (type IN ('Corporations', 'NonProfit', 'Cooperative', 'Sole Proprietorship')),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX companies_name_key ON companies (name);

CREATE TABLE outbox (
    id           UUID PRIMARY KEY,
    aggregate_id UUID        NOT NULL,
    event_type   TEXT        NOT NULL,
    payload      JSONB       NOT NULL,
    occurred_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);

CREATE INDEX outbox_unpublished_idx ON outbox (occurred_at) WHERE published_at IS NULL;
