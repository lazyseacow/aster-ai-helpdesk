BEGIN;

ALTER TABLE public.channel_integrations
    ADD COLUMN connection_mode text DEFAULT 'http'::text NOT NULL,
    ADD COLUMN provider_app_id text DEFAULT ''::text NOT NULL,
    ADD CONSTRAINT channel_integrations_connection_mode_check CHECK (connection_mode = ANY (ARRAY['http'::text, 'stream'::text]));

COMMIT;
