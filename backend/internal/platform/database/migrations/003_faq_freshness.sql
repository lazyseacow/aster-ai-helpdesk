BEGIN;

-- Source provenance and validity are optional add-ons. Existing FAQs keep
-- working unchanged (empty source, no expiry) after this migration.
ALTER TABLE public.faqs
    ADD COLUMN source_url text NOT NULL DEFAULT '',
    ADD COLUMN valid_until timestamp with time zone;

ALTER TABLE public.faq_revisions
    ADD COLUMN source_url text NOT NULL DEFAULT '',
    ADD COLUMN valid_until timestamp with time zone;

CREATE INDEX faqs_retrieval_freshness_idx
    ON public.faqs USING btree (is_active, valid_until);

COMMIT;
