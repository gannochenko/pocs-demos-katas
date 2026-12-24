CREATE TABLE IF NOT EXISTS webhook_events (
  id bigserial PRIMARY KEY,
  event_id text NOT NULL UNIQUE,
  entity_id text NOT NULL,
  event_type text NOT NULL,
  event_timestamp timestamptz NOT NULL,
  payload jsonb NOT NULL,
  status text NOT NULL DEFAULT 'pending',  -- pending | done | dead
  attempts int NOT NULL DEFAULT 0,
  last_error text,
  available_at timestamptz NOT NULL,       -- ordering window and retry pauses
  received_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz
);

CREATE INDEX IF NOT EXISTS webhook_events_pending_idx
  ON webhook_events (entity_id, event_timestamp, event_id) WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS webhook_events_processed_idx
  ON webhook_events (processed_at) WHERE status <> 'pending';

CREATE TABLE IF NOT EXISTS orders (
  id text PRIMARY KEY,
  status text NOT NULL,
  total_cents bigint NOT NULL DEFAULT 0,
  paid_cents bigint NOT NULL DEFAULT 0,
  refunded_cents bigint NOT NULL DEFAULT 0,
  last_event_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now()
);
