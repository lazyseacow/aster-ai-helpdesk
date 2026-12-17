-- 001_init.sql — Aster 智能客服核心数据模型
-- 所有主键使用 UUID；时间字段统一使用 TIMESTAMPTZ（UTC 存储，展示时按 APP_TIMEZONE 聚合）。

CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name          TEXT        NOT NULL,
    email         TEXT,
    password_hash TEXT,
    role          TEXT        NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin')),
    is_guest      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_uidx
    ON users (lower(email)) WHERE email IS NOT NULL;

CREATE TABLE IF NOT EXISTS conversations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title             TEXT        NOT NULL DEFAULT '新对话',
    intent            TEXT        NOT NULL DEFAULT 'other'
                      CHECK (intent IN ('refund', 'order_query', 'tech_support', 'other')),
    intent_confidence DOUBLE PRECISION NOT NULL DEFAULT 0,
    status            TEXT        NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'handoff_pending', 'human', 'resolved')),
    handoff_reason    TEXT,
    handoff_at        TIMESTAMPTZ,
    resolved_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS conversations_user_updated_idx ON conversations (user_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS conversations_intent_idx ON conversations (intent);
CREATE INDEX IF NOT EXISTS conversations_status_idx ON conversations (status);
CREATE INDEX IF NOT EXISTS conversations_updated_idx ON conversations (updated_at DESC);
CREATE INDEX IF NOT EXISTS conversations_created_idx ON conversations (created_at);

CREATE TABLE IF NOT EXISTS messages (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seq               BIGINT      GENERATED ALWAYS AS IDENTITY,
    conversation_id   UUID        NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    role              TEXT        NOT NULL CHECK (role IN ('user', 'assistant', 'agent', 'system')),
    content           TEXT        NOT NULL,
    intent            TEXT,
    intent_confidence DOUBLE PRECISION,
    retrieval         JSONB       NOT NULL DEFAULT '[]'::jsonb,
    handoff           BOOLEAN     NOT NULL DEFAULT FALSE,
    latency_ms        INTEGER     NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS messages_conversation_seq_idx ON messages (conversation_id, seq);
CREATE INDEX IF NOT EXISTS messages_created_idx ON messages (created_at);

CREATE TABLE IF NOT EXISTS faqs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question          TEXT        NOT NULL,
    answer            TEXT        NOT NULL,
    category          TEXT        NOT NULL DEFAULT 'general'
                      CHECK (category IN ('refund', 'order_query', 'tech_support', 'general')),
    keywords          TEXT[]      NOT NULL DEFAULT '{}',
    similar_questions TEXT[]      NOT NULL DEFAULT '{}',
    is_active         BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS faqs_active_idx ON faqs (is_active);

CREATE TABLE IF NOT EXISTS handoff_tickets (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id    UUID        NOT NULL UNIQUE REFERENCES conversations (id) ON DELETE CASCADE,
    user_id            UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reason             TEXT        NOT NULL DEFAULT 'out_of_scope',
    status             TEXT        NOT NULL DEFAULT 'waiting'
                       CHECK (status IN ('waiting', 'active', 'resolved')),
    assigned_to        UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    first_response_at  TIMESTAMPTZ,
    resolved_at        TIMESTAMPTZ,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS handoff_tickets_status_idx ON handoff_tickets (status, created_at);
CREATE INDEX IF NOT EXISTS handoff_tickets_user_idx ON handoff_tickets (user_id);

CREATE TABLE IF NOT EXISTS ratings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID        NOT NULL UNIQUE REFERENCES conversations (id) ON DELETE CASCADE,
    user_id         UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    score           INTEGER     NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment         TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ratings_created_idx ON ratings (created_at);
CREATE INDEX IF NOT EXISTS ratings_score_idx ON ratings (score);
