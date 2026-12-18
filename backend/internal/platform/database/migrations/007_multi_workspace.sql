BEGIN;

CREATE TABLE public.workspaces (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workspaces_pkey PRIMARY KEY (id),
    CONSTRAINT workspaces_slug_key UNIQUE (slug)
);

INSERT INTO public.workspaces (id, slug, name)
VALUES ('00000000-0000-4000-8000-000000000001', 'default', '默认工作区')
ON CONFLICT (id) DO NOTHING;

-- The current workspace is a per-connection setting set by the application
-- pool wrapper. Missing setting falls back to the migrated legacy workspace so
-- startup seeds and background housekeeping remain backward compatible. RLS
-- policies additionally allow app.bypass_rls=on only for deliberate system
-- bootstrap/auth lookups across workspaces.
CREATE OR REPLACE FUNCTION public.app_current_workspace() RETURNS uuid
LANGUAGE sql STABLE
AS $$
    SELECT COALESCE(
        NULLIF(current_setting('app.workspace_id', true), '')::uuid,
        '00000000-0000-4000-8000-000000000001'::uuid
    )
$$;

DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'users', 'auth_sessions', 'conversations', 'messages', 'handoff_tickets',
        'ratings', 'faqs', 'faq_revisions', 'faq_vector_outbox', 'faq_index_state',
        'service_profile', 'service_profile_revisions', 'audit_logs', 'api_keys',
        'webhooks', 'webhook_deliveries', 'widgets', 'knowledge_documents', 'knowledge_chunks'
    ]
    LOOP
        EXECUTE format(
            'ALTER TABLE public.%I ADD COLUMN workspace_id uuid NOT NULL DEFAULT public.app_current_workspace() REFERENCES public.workspaces(id)',
            t
        );
        EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY %I ON public.%I FOR ALL USING (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'') WITH CHECK (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'')',
            t || '_workspace_isolation', t
        );
    END LOOP;
END $$;

ALTER TABLE public.service_profile DROP CONSTRAINT service_profile_pkey;
ALTER TABLE public.service_profile ADD CONSTRAINT service_profile_pkey PRIMARY KEY (workspace_id, id);

ALTER TABLE public.faq_index_state DROP CONSTRAINT faq_index_state_pkey;
ALTER TABLE public.faq_index_state ADD CONSTRAINT faq_index_state_pkey PRIMARY KEY (workspace_id, id);

ALTER TABLE public.service_profile_revisions DROP CONSTRAINT service_profile_revisions_version_key;
ALTER TABLE public.service_profile_revisions ADD CONSTRAINT service_profile_revisions_workspace_version_key UNIQUE (workspace_id, version);

DROP INDEX public.users_email_lower_uidx;
CREATE UNIQUE INDEX users_email_lower_uidx ON public.users USING btree (workspace_id, lower(email))
    WHERE (email IS NOT NULL);

CREATE INDEX conversations_workspace_updated_idx ON public.conversations USING btree (workspace_id, updated_at DESC);
CREATE INDEX conversations_workspace_user_updated_idx ON public.conversations USING btree (workspace_id, user_id, updated_at DESC);
CREATE INDEX messages_workspace_conversation_seq_idx ON public.messages USING btree (workspace_id, conversation_id, seq);
CREATE INDEX faqs_workspace_active_idx ON public.faqs USING btree (workspace_id, is_active, valid_until);
CREATE INDEX audit_logs_workspace_created_idx ON public.audit_logs USING btree (workspace_id, created_at DESC);
CREATE INDEX webhook_deliveries_workspace_due_idx ON public.webhook_deliveries USING btree (workspace_id, status, next_attempt_at);
CREATE INDEX faq_vector_outbox_workspace_due_idx ON public.faq_vector_outbox USING btree (workspace_id, next_retry_at);

COMMIT;
