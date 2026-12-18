BEGIN;

ALTER TABLE public.conversations
    ADD COLUMN legal_hold boolean DEFAULT false NOT NULL,
    ADD COLUMN legal_hold_reason text DEFAULT ''::text NOT NULL,
    ADD COLUMN legal_hold_at timestamp with time zone;

ALTER TABLE public.audit_logs
    ADD COLUMN legal_hold boolean DEFAULT false NOT NULL,
    ADD COLUMN legal_hold_reason text DEFAULT ''::text NOT NULL;

CREATE TABLE public.data_exports (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    user_id uuid NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    payload jsonb,
    error_message text DEFAULT ''::text NOT NULL,
    download_token_hash text DEFAULT ''::text NOT NULL,
    download_token_expires_at timestamp with time zone,
    expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    completed_at timestamp with time zone,
    CONSTRAINT data_exports_pkey PRIMARY KEY (id),
    CONSTRAINT data_exports_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'processing'::text, 'completed'::text, 'failed'::text, 'expired'::text]))),
    CONSTRAINT data_exports_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT data_exports_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id)
);

CREATE INDEX data_exports_user_created_idx ON public.data_exports USING btree (workspace_id, user_id, created_at DESC);
CREATE INDEX data_exports_pending_idx ON public.data_exports USING btree (workspace_id, status, created_at);
CREATE UNIQUE INDEX data_exports_token_idx ON public.data_exports USING btree (download_token_hash)
    WHERE (download_token_hash <> ''::text);

ALTER TABLE public.data_exports ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.data_exports FORCE ROW LEVEL SECURITY;
CREATE POLICY data_exports_workspace_isolation ON public.data_exports FOR ALL
    USING (workspace_id = public.app_current_workspace() OR current_setting('app.bypass_rls', true) = 'on')
    WITH CHECK (workspace_id = public.app_current_workspace() OR current_setting('app.bypass_rls', true) = 'on');
GRANT SELECT, INSERT, UPDATE, DELETE ON public.data_exports TO aster_app;

COMMIT;
