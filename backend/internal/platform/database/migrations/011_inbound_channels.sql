BEGIN;

CREATE TABLE public.channel_integrations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    name text NOT NULL,
    channel_type text DEFAULT 'email'::text NOT NULL,
    secret text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_integrations_pkey PRIMARY KEY (id),
    CONSTRAINT channel_integrations_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id),
    CONSTRAINT channel_integrations_type_check CHECK (channel_type = ANY (ARRAY['email'::text, 'im'::text, 'webhook'::text])),
    CONSTRAINT channel_integrations_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT channel_integrations_name_check CHECK (char_length(name) BETWEEN 1 AND 80)
);
CREATE INDEX channel_integrations_workspace_idx ON public.channel_integrations USING btree (workspace_id, created_at DESC);

CREATE TABLE public.channel_identities (
    channel_id uuid NOT NULL,
    external_user_id text NOT NULL,
    user_id uuid NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_identities_pkey PRIMARY KEY (channel_id, external_user_id),
    CONSTRAINT channel_identities_channel_id_fkey FOREIGN KEY (channel_id) REFERENCES public.channel_integrations(id) ON DELETE CASCADE,
    CONSTRAINT channel_identities_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT channel_identities_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id)
);

CREATE TABLE public.channel_threads (
    channel_id uuid NOT NULL,
    external_conversation_id text NOT NULL,
    conversation_id uuid NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_threads_pkey PRIMARY KEY (channel_id, external_conversation_id),
    CONSTRAINT channel_threads_channel_id_fkey FOREIGN KEY (channel_id) REFERENCES public.channel_integrations(id) ON DELETE CASCADE,
    CONSTRAINT channel_threads_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE,
    CONSTRAINT channel_threads_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id)
);
CREATE INDEX channel_threads_conversation_idx ON public.channel_threads USING btree (conversation_id);

CREATE TABLE public.channel_messages (
    channel_id uuid NOT NULL,
    external_message_id text NOT NULL,
    message_id uuid,
    conversation_id uuid NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_messages_pkey PRIMARY KEY (channel_id, external_message_id),
    CONSTRAINT channel_messages_channel_id_fkey FOREIGN KEY (channel_id) REFERENCES public.channel_integrations(id) ON DELETE CASCADE,
    CONSTRAINT channel_messages_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.messages(id) ON DELETE SET NULL,
    CONSTRAINT channel_messages_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE,
    CONSTRAINT channel_messages_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id)
);
CREATE INDEX channel_messages_conversation_idx ON public.channel_messages USING btree (conversation_id);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['channel_integrations', 'channel_identities', 'channel_threads', 'channel_messages'] LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON public.%I FOR ALL USING (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'') WITH CHECK (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'')', t || '_workspace_isolation', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON public.%I TO aster_app', t);
  END LOOP;
END $$;

COMMIT;
