BEGIN;

ALTER TABLE public.channel_integrations
    DROP CONSTRAINT channel_integrations_type_check;
ALTER TABLE public.channel_integrations
    ADD CONSTRAINT channel_integrations_type_check CHECK (channel_type = ANY (ARRAY['email'::text, 'im'::text, 'webhook'::text, 'dingtalk'::text, 'feishu'::text, 'wecom'::text]));
ALTER TABLE public.channel_integrations
    ADD COLUMN provider_secret text DEFAULT ''::text NOT NULL;

COMMIT;
