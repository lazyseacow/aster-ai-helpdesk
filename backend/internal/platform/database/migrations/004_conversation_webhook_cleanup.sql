BEGIN;

-- Webhook outboxes copy the conversation_id into their JSON payload. They have
-- no FK to conversations, so delete queued/historical copies whenever a
-- conversation is deleted (including through customer account deletion).
CREATE OR REPLACE FUNCTION public.aster_purge_webhook_deliveries_for_conversation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM public.webhook_deliveries
    WHERE payload->>'conversation_id' = OLD.id::text;
    RETURN OLD;
END;
$$;

CREATE TRIGGER aster_conversation_webhook_cleanup
    AFTER DELETE ON public.conversations
    FOR EACH ROW
    EXECUTE FUNCTION public.aster_purge_webhook_deliveries_for_conversation();

COMMIT;
