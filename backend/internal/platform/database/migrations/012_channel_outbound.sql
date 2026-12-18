BEGIN;

ALTER TABLE public.channel_integrations
    ADD COLUMN reply_url text DEFAULT ''::text NOT NULL;

CREATE TABLE public.channel_outbox (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    channel_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    message_id uuid,
    external_conversation_id text NOT NULL,
    external_user_id text NOT NULL,
    content text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    CONSTRAINT channel_outbox_pkey PRIMARY KEY (id),
    CONSTRAINT channel_outbox_channel_id_fkey FOREIGN KEY (channel_id) REFERENCES public.channel_integrations(id) ON DELETE CASCADE,
    CONSTRAINT channel_outbox_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE,
    CONSTRAINT channel_outbox_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.messages(id) ON DELETE SET NULL,
    CONSTRAINT channel_outbox_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id),
    CONSTRAINT channel_outbox_status_check CHECK (status = ANY (ARRAY['pending'::text, 'processing'::text, 'sent'::text, 'failed'::text]))
);
CREATE UNIQUE INDEX channel_outbox_message_uidx ON public.channel_outbox USING btree (message_id) WHERE (message_id IS NOT NULL);
CREATE INDEX channel_outbox_due_idx ON public.channel_outbox USING btree (workspace_id, status, next_attempt_at);
CREATE INDEX channel_outbox_conversation_idx ON public.channel_outbox USING btree (conversation_id);

ALTER TABLE public.channel_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.channel_outbox FORCE ROW LEVEL SECURITY;
CREATE POLICY channel_outbox_workspace_isolation ON public.channel_outbox FOR ALL
    USING (workspace_id = public.app_current_workspace() OR current_setting('app.bypass_rls', true) = 'on')
    WITH CHECK (workspace_id = public.app_current_workspace() OR current_setting('app.bypass_rls', true) = 'on');
GRANT SELECT, INSERT, UPDATE, DELETE ON public.channel_outbox TO aster_app;

COMMIT;
