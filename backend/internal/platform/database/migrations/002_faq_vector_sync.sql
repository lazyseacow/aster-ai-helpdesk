-- 002_faq_vector_sync.sql — FAQ 向量索引双写一致性（事务性 Outbox + 索引指纹）
-- PostgreSQL 的 faqs 表是唯一事实源；每次 FAQ 写操作在同一事务中写入 outbox 任务，
-- 后台 worker 按 outbox 重试同步 Qdrant，Reconcile 定期比对并修复漂移。

-- 每个 FAQ 仅保留一条待同步任务（多次写入合并为最新状态）；删除 FAQ 时保留墓碑任务。
CREATE TABLE IF NOT EXISTS faq_vector_outbox (
    faq_id        UUID PRIMARY KEY,
    op            TEXT        NOT NULL CHECK (op IN ('upsert', 'delete')),
    revision      BIGINT      NOT NULL DEFAULT 1,
    attempts      INT         NOT NULL DEFAULT 0,
    next_retry_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error    TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS faq_vector_outbox_due_idx ON faq_vector_outbox (next_retry_at);

-- 记录当前向量集合对应的 Embedding 管线指纹（provider:model:dim:collection），
-- 指纹变化时即使集合维度相同也会触发全量重建，避免新旧向量混用。
CREATE TABLE IF NOT EXISTS faq_index_state (
    id          INT PRIMARY KEY CHECK (id = 1),
    fingerprint TEXT        NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
