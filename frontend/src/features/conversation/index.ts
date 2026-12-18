// Public surface of the conversation feature for other features (the admin
// console) and the app layer. Chat pages, contexts and bundles stay internal.
export * from './meta';
export { CategoryBadge, IntentBadge, StatusBadge } from './components/Badges';
export type {
  Category,
  ChatResult,
  Conversation,
  ConversationDetail,
  ConversationStatus,
  ConversationSummary,
  Intent,
  Message,
  Rating,
  RetrievalRef,
  Role,
  ServiceProfile,
  ProfileIntent,
  ProfileCategory,
  Ticket,
} from './types';
