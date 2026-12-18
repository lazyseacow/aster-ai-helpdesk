BEGIN;

-- Remove enterprise-IM provider-specific records and columns. Generic signed
-- channel inbound/outbound (email/im/webhook types) stays intact.
DELETE FROM public.channel_integrations
WHERE channel_type IN ('dingtalk', 'feishu', 'wecom') OR connection_mode = 'stream';

ALTER TABLE public.channel_integrations DROP CONSTRAINT IF EXISTS channel_integrations_connection_mode_check;
ALTER TABLE public.channel_integrations DROP CONSTRAINT IF EXISTS channel_integrations_type_check;
ALTER TABLE public.channel_integrations
    DROP COLUMN IF EXISTS connection_mode,
    DROP COLUMN IF EXISTS provider_app_id,
    DROP COLUMN IF EXISTS provider_secret,
    DROP COLUMN IF EXISTS provider_verify_token,
    DROP COLUMN IF EXISTS provider_encrypt_key,
    DROP COLUMN IF EXISTS provider_corp_id;
ALTER TABLE public.channel_integrations
    ADD CONSTRAINT channel_integrations_type_check CHECK (channel_type = ANY (ARRAY['email'::text, 'im'::text, 'webhook'::text]));

COMMIT;
