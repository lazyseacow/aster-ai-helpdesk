export type Intent = 'refund' | 'order_query' | 'tech_support' | 'other';
export type ConversationStatus = 'active' | 'handoff_pending' | 'human' | 'resolved';
export type Role = 'user' | 'assistant' | 'agent' | 'system';
export type Category = 'refund' | 'order_query' | 'tech_support' | 'general';

export interface RetrievalRef {
  faq_id: string;
  question: string;
  score: number;
  category?: string;
}

export interface Message {
  id: string;
  conversation_id: string;
  role: Role;
  content: string;
  intent?: Intent | null;
  intent_confidence?: number | null;
  retrieval: RetrievalRef[];
  handoff: boolean;
  latency_ms: number;
  created_at: string;
  _pending?: boolean;
}

export interface Rating {
  id: string;
  conversation_id: string;
  user_id: string;
  score: number;
  comment: string;
  created_at: string;
  updated_at: string;
}

export interface Ticket {
  id: string;
  conversation_id: string;
  user_id: string;
  reason: string;
  status: 'waiting' | 'active' | 'resolved';
  assigned_to?: string | null;
  assigned_name?: string;
  created_at: string;
  first_response_at?: string | null;
  resolved_at?: string | null;
  updated_at: string;
}

export interface Conversation {
  id: string;
  user_id: string;
  title: string;
  intent: Intent;
  intent_confidence: number;
  status: ConversationStatus;
  handoff_reason?: string | null;
  handoff_at?: string | null;
  resolved_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ConversationDetail extends Conversation {
  messages: Message[];
  rating: Rating | null;
  ticket: Ticket | null;
}

export interface ConversationSummary extends Conversation {
  last_message: string;
  message_count: number;
  rating_score: number | null;
  rating_comment: string;
  ticket_status: string;
  ticket_id?: string;
  user_name?: string;
  user_email?: string;
  user_is_guest?: boolean;
}

export interface ChatResult {
  conversation: ConversationDetail;
  handoff: boolean;
  handoff_reason?: string;
  engine: string;
}
