BEGIN;

CREATE TABLE public.teams (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    name text NOT NULL,
    slug text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT teams_pkey PRIMARY KEY (id),
    CONSTRAINT teams_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id),
    CONSTRAINT teams_name_check CHECK (char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT teams_slug_check CHECK (slug ~ '^[a-z][a-z0-9-]{1,31}$')
);
CREATE UNIQUE INDEX teams_workspace_slug_uidx ON public.teams USING btree (workspace_id, lower(slug));

CREATE TABLE public.team_members (
    team_id uuid NOT NULL,
    user_id uuid NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT team_members_pkey PRIMARY KEY (team_id, user_id),
    CONSTRAINT team_members_team_id_fkey FOREIGN KEY (team_id) REFERENCES public.teams(id) ON DELETE CASCADE,
    CONSTRAINT team_members_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT team_members_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id)
);
CREATE INDEX team_members_workspace_user_idx ON public.team_members USING btree (workspace_id, user_id);

CREATE TABLE public.sla_policies (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT public.app_current_workspace() NOT NULL,
    name text DEFAULT '默认 SLA'::text NOT NULL,
    first_response_minutes integer DEFAULT 60 NOT NULL,
    resolution_minutes integer DEFAULT 240 NOT NULL,
    is_default boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sla_policies_pkey PRIMARY KEY (id),
    CONSTRAINT sla_policies_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id),
    CONSTRAINT sla_policies_minutes_check CHECK (first_response_minutes > 0 AND resolution_minutes > 0)
);
CREATE UNIQUE INDEX sla_policies_one_default_idx ON public.sla_policies USING btree (workspace_id) WHERE is_default;

INSERT INTO public.sla_policies (workspace_id, name, first_response_minutes, resolution_minutes, is_default)
SELECT id, '默认 SLA', 60, 240, TRUE FROM public.workspaces
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION public.app_seed_workspace_sla() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO public.sla_policies (workspace_id, name, first_response_minutes, resolution_minutes, is_default)
    VALUES (NEW.id, '默认 SLA', 60, 240, TRUE)
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
CREATE TRIGGER app_workspace_seed_sla
    AFTER INSERT ON public.workspaces
    FOR EACH ROW EXECUTE FUNCTION public.app_seed_workspace_sla();

ALTER TABLE public.handoff_tickets
    ADD COLUMN team_id uuid,
    ADD COLUMN priority text DEFAULT 'normal'::text NOT NULL,
    ADD COLUMN sla_policy_id uuid,
    ADD COLUMN first_response_due_at timestamp with time zone,
    ADD COLUMN resolution_due_at timestamp with time zone,
    ADD COLUMN first_response_breach_notified_at timestamp with time zone,
    ADD COLUMN resolution_breach_notified_at timestamp with time zone,
    ADD CONSTRAINT handoff_tickets_team_id_fkey FOREIGN KEY (team_id) REFERENCES public.teams(id) ON DELETE SET NULL,
    ADD CONSTRAINT handoff_tickets_sla_policy_id_fkey FOREIGN KEY (sla_policy_id) REFERENCES public.sla_policies(id) ON DELETE SET NULL,
    ADD CONSTRAINT handoff_tickets_priority_check CHECK (priority = ANY (ARRAY['low'::text, 'normal'::text, 'high'::text, 'urgent'::text]));

-- Backfill existing tickets using each workspace's default SLA.
UPDATE public.handoff_tickets t
SET sla_policy_id = p.id,
    first_response_due_at = t.created_at + (p.first_response_minutes * interval '1 minute'),
    resolution_due_at = t.created_at + (p.resolution_minutes * interval '1 minute')
FROM public.sla_policies p
WHERE p.workspace_id = t.workspace_id AND p.is_default = TRUE
  AND t.first_response_due_at IS NULL;

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['teams', 'team_members', 'sla_policies'] LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY %I ON public.%I FOR ALL USING (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'') WITH CHECK (workspace_id = public.app_current_workspace() OR current_setting(''app.bypass_rls'', true) = ''on'')', t || '_workspace_isolation', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON public.%I TO aster_app', t);
  END LOOP;
END $$;

COMMIT;
