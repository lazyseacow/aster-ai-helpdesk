BEGIN;

ALTER TABLE public.channel_integrations
    ADD COLUMN provider_verify_token text DEFAULT ''::text NOT NULL,
    ADD COLUMN provider_encrypt_key text DEFAULT ''::text NOT NULL,
    ADD COLUMN provider_corp_id text DEFAULT ''::text NOT NULL;

COMMIT;
