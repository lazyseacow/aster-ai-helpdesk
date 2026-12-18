import type { Category, ConversationSummary, Intent, ServiceProfile, Ticket } from '../conversation';
import type { User } from '../auth';

export type { User } from '../auth';

export interface FAQ {
  id: string;
  question: string;
  answer: string;
  category: Category;
  keywords: string[];
  similar_questions: string[];
  is_active: boolean;
  version: number;
  source_url?: string;
  valid_until?: string | null;
  is_expired?: boolean;
  created_at: string;
  updated_at: string;
}

export interface FAQRevision {
  id: string;
  faq_id?: string;
  version: number;
  question: string;
  answer: string;
  category: Category;
  keywords: string[];
  similar_questions: string[];
  is_active: boolean;
  source_url?: string;
  valid_until?: string | null;
  status: 'draft' | 'published' | 'archived';
  note: string;
  created_by?: string;
  created_at: string;
  published_at?: string;
}

export interface ImportFAQResult {
  drafts: number;
  published: number;
  updated: number;
  revision_ids: string[];
  errors: { row: number; message: string }[];
}

export interface AdminUser extends User {
  admin_role?: AdminRole;
  disabled_at?: string | null;
  permissions?: string[];
}

export type AdminRole = 'owner' | 'admin' | 'supervisor' | 'agent' | 'analyst';

export interface AuditLog {
  id: string;
  actor_id?: string;
  actor_name: string;
  actor_role: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  http_method?: string;
  http_path?: string;
  status_code: number;
  ip?: string;
  request_id?: string;
  created_at: string;
}

export interface APIKey {
  id: string;
  name: string;
  prefix: string;
  scopes: string[];
  created_by?: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
  key?: string;
}

export interface Webhook {
  id: string;
  name: string;
  url: string;
  events: string[];
  is_active: boolean;
  created_by?: string;
  created_at: string;
  updated_at: string;
  signing_secret?: string;
}

export interface WebhookDelivery {
  id: string;
  webhook_id: string;
  event_id: string;
  event_type: string;
  status: string;
  attempts: number;
  response_status: number;
  last_error: string;
  created_at: string;
  delivered_at?: string | null;
}

export interface ChannelIntegration {
  id: string;
  name: string;
  channel_type: 'email' | 'im' | 'webhook' | 'dingtalk' | 'feishu' | 'wecom';
  reply_url?: string;
  connection_mode?: 'http' | 'stream';
  provider_app_id?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface ChannelCreated {
  channel: ChannelIntegration;
  secret: string;
  inbound_url: string;
  signing: string;
}

export interface TeamMember {
  user_id: string;
  name: string;
  email?: string;
  admin_role: string;
}

export interface Team {
  id: string;
  name: string;
  slug: string;
  description: string;
  is_active: boolean;
  members: TeamMember[];
  created_at: string;
  updated_at: string;
}

export interface SLAPolicy {
  id: string;
  name: string;
  first_response_minutes: number;
  resolution_minutes: number;
  is_default: boolean;
  updated_at: string;
}

export interface Widget {
  id: string;
  name: string;
  public_key: string;
  allowed_origins: string[];
  greeting: string;
  is_active: boolean;
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface EvaluationSummary {
  cases: number;
  top_k: number;
  hit_rate: number;
  recall: number;
  mrr: number;
  min_hit_rate: number;
  passed: boolean;
  results: {
    query: string;
    expected_faq_ids: string[];
    ranked_faq_ids: string[];
    hit: boolean;
    recall: number;
    reciprocal_rank: number;
  }[];
}

export interface FAQInput {
  question: string;
  answer: string;
  category: Category;
  keywords: string[];
  similar_questions: string[];
  is_active: boolean;
  source_url?: string;
  valid_until?: string | null;
}

export interface ProfileRevision {
  id: string;
  version: number;
  profile: ServiceProfile;
  action: 'initial' | 'updated' | 'reset' | 'rolled_back';
  note: string;
  created_by?: string;
  created_by_name?: string;
  created_at: string;
}

export interface FAQResult {
  faq: FAQ;
  indexed: boolean;
  warning?: string;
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

export interface UsageDay {
  date: string;
  model_messages: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  estimated_cost_usd: number;
}

export interface UsageOverview {
  range_days: number;
  model_messages: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  estimated_cost_usd: number;
  avg_first_token_ms: number;
  avg_answer_ms: number;
  daily: UsageDay[];
  models: {
    model: string;
    model_messages: number;
    prompt_tokens: number;
    completion_tokens: number;
    total_tokens: number;
    estimated_cost_usd: number;
  }[];
}

export interface DocumentChunk {
  id: string;
  document_id: string;
  ordinal: number;
  heading: string;
  content: string;
  char_count: number;
  faq_id?: string;
  created_at: string;
}

export interface DocumentWarning {
  code: 'expired' | 'too_short' | 'duplicate_source' | 'similar_faq' | string;
  message: string;
  chunk_id?: string;
  faq_id?: string;
  score?: number;
}

export interface KnowledgeDocument {
  id: string;
  group_id: string;
  version: number;
  title: string;
  source_type: 'text' | 'url';
  source_url?: string;
  raw_content?: string;
  category: Category;
  chunk_size: number;
  chunk_overlap: number;
  valid_until?: string | null;
  status: 'draft' | 'published' | 'archived';
  note: string;
  created_by?: string;
  created_at: string;
  updated_at: string;
  published_at?: string | null;
  chunk_count?: number;
  chunks?: DocumentChunk[];
  warnings?: DocumentWarning[];
}

export interface KnowledgeDocumentInput {
  title: string;
  source_type: 'text' | 'url';
  source_url?: string;
  content?: string;
  category: Category;
  chunk_size: number;
  chunk_overlap: number;
  valid_until?: string | null;
  note?: string;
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
