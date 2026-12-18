BEGIN;

CREATE TABLE public.service_profile_revisions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    version integer NOT NULL,
    profile jsonb NOT NULL,
    action text DEFAULT 'updated'::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT service_profile_revisions_pkey PRIMARY KEY (id),
    CONSTRAINT service_profile_revisions_version_key UNIQUE (version),
    CONSTRAINT service_profile_revisions_action_check CHECK ((action = ANY (ARRAY['initial'::text, 'updated'::text, 'reset'::text, 'rolled_back'::text])))
);

CREATE INDEX service_profile_revisions_created_idx
    ON public.service_profile_revisions USING btree (created_at DESC);

ALTER TABLE ONLY public.service_profile_revisions
    ADD CONSTRAINT service_profile_revisions_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

-- Existing installations get their current live profile as version 1. Fresh
-- installations insert version 1 from profile.EnsureDefaults after migrations.
INSERT INTO public.service_profile_revisions (version, profile, action, note, created_at)
SELECT 1,
       jsonb_build_object(
           'brand_name', brand_name,
           'assistant_name', assistant_name,
           'service_scope', service_scope,
           'welcome_message', welcome_message,
           'placeholder', placeholder,
           'quick_questions', quick_questions,
           'intents', intents,
           'categories', categories,
           'system_guidance', system_guidance,
           'updated_at', updated_at
       ),
       'initial',
       '迁移时记录当前生效画像',
       updated_at
FROM public.service_profile
WHERE id = 1
  AND NOT EXISTS (SELECT 1 FROM public.service_profile_revisions);

COMMIT;
