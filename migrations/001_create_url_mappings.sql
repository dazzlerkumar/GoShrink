CREATE TABLE url_mappings (
    id          BIGINT NOT NULL,
    short_code  VARCHAR(10) NOT NULL,
    long_url    TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ,
    click_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (short_code, created_at)
) PARTITION BY RANGE (created_at);

-- Create initial partition for current year
CREATE TABLE url_mappings_2026
    PARTITION OF url_mappings
    FOR VALUES FROM ('2026-01-01') TO ('2027-01-01');

CREATE INDEX idx_short_code ON url_mappings (short_code);