BEGIN;

-- Provider-reported usage and stage latency persisted per assistant/handoff
-- message. Existing rows default to zero/empty; no historical values are
-- fabricated. Tokens come from the model provider, cost from operator prices.
ALTER TABLE public.messages
    ADD COLUMN prompt_tokens integer NOT NULL DEFAULT 0,
    ADD COLUMN completion_tokens integer NOT NULL DEFAULT 0,
    ADD COLUMN total_tokens integer NOT NULL DEFAULT 0,
    ADD COLUMN estimated_cost_usd double precision NOT NULL DEFAULT 0,
    ADD COLUMN model text NOT NULL DEFAULT '',
    ADD COLUMN stage_timings jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE INDEX messages_model_created_idx ON public.messages USING btree (model, created_at DESC)
    WHERE model <> '';

COMMIT;
