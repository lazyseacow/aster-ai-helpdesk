BEGIN;

CREATE TABLE public.knowledge_documents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    group_id uuid NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    title text NOT NULL,
    source_type text DEFAULT 'text'::text NOT NULL,
    source_url text DEFAULT ''::text NOT NULL,
    raw_content text NOT NULL,
    category text DEFAULT 'general'::text NOT NULL,
    chunk_size integer DEFAULT 600 NOT NULL,
    chunk_overlap integer DEFAULT 80 NOT NULL,
    valid_until timestamp with time zone,
    status text DEFAULT 'draft'::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    published_at timestamp with time zone,
    CONSTRAINT knowledge_documents_pkey PRIMARY KEY (id),
    CONSTRAINT knowledge_documents_group_version_key UNIQUE (group_id, version),
    CONSTRAINT knowledge_documents_source_type_check CHECK ((source_type = ANY (ARRAY['text'::text, 'url'::text]))),
    CONSTRAINT knowledge_documents_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'archived'::text]))),
    CONSTRAINT knowledge_documents_version_check CHECK (version > 0),
    CONSTRAINT knowledge_documents_chunk_size_check CHECK (chunk_size >= 100 AND chunk_size <= 2000),
    CONSTRAINT knowledge_documents_chunk_overlap_check CHECK (chunk_overlap >= 0 AND chunk_overlap < chunk_size),
    CONSTRAINT knowledge_documents_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL
);

CREATE INDEX knowledge_documents_group_idx ON public.knowledge_documents USING btree (group_id, version DESC);
CREATE INDEX knowledge_documents_status_idx ON public.knowledge_documents USING btree (status, created_at DESC);

CREATE TABLE public.knowledge_chunks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_id uuid NOT NULL,
    ordinal integer NOT NULL,
    heading text DEFAULT ''::text NOT NULL,
    content text NOT NULL,
    char_count integer NOT NULL,
    faq_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT knowledge_chunks_pkey PRIMARY KEY (id),
    CONSTRAINT knowledge_chunks_document_ordinal_key UNIQUE (document_id, ordinal),
    CONSTRAINT knowledge_chunks_ordinal_check CHECK (ordinal >= 0),
    CONSTRAINT knowledge_chunks_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.knowledge_documents(id) ON DELETE CASCADE
);

ALTER TABLE public.faqs
    ADD COLUMN document_id uuid,
    ADD COLUMN chunk_id uuid,
    ADD COLUMN source_title text DEFAULT ''::text NOT NULL,
    ADD CONSTRAINT faqs_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.knowledge_documents(id) ON DELETE SET NULL,
    ADD CONSTRAINT faqs_chunk_id_fkey FOREIGN KEY (chunk_id) REFERENCES public.knowledge_chunks(id) ON DELETE SET NULL;

CREATE INDEX faqs_document_idx ON public.faqs USING btree (document_id) WHERE (document_id IS NOT NULL);

ALTER TABLE public.knowledge_chunks
    ADD CONSTRAINT knowledge_chunks_faq_id_fkey FOREIGN KEY (faq_id) REFERENCES public.faqs(id) ON DELETE SET NULL;

COMMIT;
