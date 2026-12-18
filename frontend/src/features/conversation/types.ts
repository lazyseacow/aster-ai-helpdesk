export type Intent = string;
export type ConversationStatus = 'active' | 'handoff_pending' | 'human' | 'resolved';
export type Role = 'user' | 'assistant' | 'agent' | 'system';
export type Category = string;

export interface ProfileIntent {
  key: string;
  label: string;
  description: string;
  keywords?: string[];
}

export interface ProfileCategory {
  key: string;
  label: string;
  description: string;
}

export interface ServiceProfile {
  brand_name: string;
  assistant_name: string;
  service_scope: string;
  welcome_message: string;
  placeholder: string;
  quick_questions: string[];
  intents: ProfileIntent[];
  categories: ProfileCategory[];
  system_guidance?: string;
  updated_at?: string;
}

export interface MetaResponse {
  app_name: string;
  llm_mode: string;
  llm_model?: string;
  embedding_mode: string;
  embedding_model?: string;
  embedding_dim: number;
  retrieval_top_k: number;
  retrieval_min_score: number;
  demo_data: boolean;
  profile: ServiceProfile;
}

export interface RetrievalRef {
  faq_id: string;
  question: string;
  score: number;
  category?: string;
  version?: number;
  answer_excerpt?: string;
  document_id?: string;
  chunk_id?: string;
  source_title?: string;
  source_url?: string;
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
  team_id?: string | null;
  team_name?: string;
  priority?: 'low' | 'normal' | 'high' | 'urgent';
  sla_policy_id?: string | null;
  first_response_due_at?: string | null;
  resolution_due_at?: string | null;
  first_response_breached?: boolean;
  resolution_breached?: boolean;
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
