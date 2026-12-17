import type { Category, ConversationSummary, Intent, Ticket } from '../conversation';

export type { User } from '../auth';

export interface FAQ {
  id: string;
  question: string;
  answer: string;
  category: Category;
  keywords: string[];
  similar_questions: string[];
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface FAQInput {
  question: string;
  answer: string;
  category: Category;
  keywords: string[];
  similar_questions: string[];
  is_active: boolean;
}

export interface FAQResult {
  faq: FAQ;
  indexed: boolean;
  warning?: string;
}

export interface Meta {
  app_name: string;
  llm_mode: string;
  llm_model?: string;
  embedding_mode: string;
  embedding_model?: string;
  embedding_dim: number;
  retrieval_top_k: number;
  retrieval_min_score: number;
  demo_data: boolean;
}

export interface TrendPoint {
  date: string;
  conversations: number;
  handoffs: number;
  ratings: number;
  avg_rating: number;
  good_ratings: number;
}

export interface IntentStat {
  intent: Intent;
  count: number;
  avg_rating: number;
  ratings: number;
  good_ratings: number;
  satisfaction_rate: number;
  handoffs: number;
}

export interface CountStat {
  key: string;
  count: number;
}

export interface Totals {
  conversations: number;
  messages: number;
  customers: number;
  faqs: number;
  today_conversations: number;
  handoff_count: number;
  auto_resolved_count: number;
  auto_resolution_rate: number;
  handoff_rate: number;
  avg_rating: number;
  rating_count: number;
  good_rating_count: number;
  satisfaction_rate: number;
  pending_handoffs: number;
  active_handoffs: number;
}

export interface Overview {
  range_days: number;
  totals: Totals;
  trend: TrendPoint[];
  intent_distribution: IntentStat[];
  rating_distribution: CountStat[];
  status_distribution: CountStat[];
  recent_conversations: ConversationSummary[];
}

export interface RatingComment {
  id: string;
  conversation_id: string;
  conversation_title: string;
  intent: Intent;
  user_name: string;
  score: number;
  comment: string;
  created_at: string;
}

export interface SatisfactionOverview {
  range_days: number;
  avg_rating: number;
  rating_count: number;
  good_rating_count: number;
  bad_rating_count: number;
  satisfaction_rate: number;
  coverage_rate: number;
  rated_conversations: number;
  total_conversations: number;
  trend: TrendPoint[];
  distribution: CountStat[];
  by_intent: IntentStat[];
  recent_comments: RatingComment[];
}

export interface TicketSummary extends Ticket {
  user_name: string;
  user_email?: string;
  user_is_guest: boolean;
  conversation_title: string;
  conversation_intent: Intent;
  message_count: number;
  last_message: string;
  conversation_updated_at: string;
}

export interface AdminConversationList {
  items: ConversationSummary[];
  total: number;
  page: number;
  page_size: number;
}

export interface ConversationFilters {
  intent?: string;
  status?: string;
  rating?: string;
  q?: string;
  from?: string;
  to?: string;
  page?: number;
  page_size?: number;
}
