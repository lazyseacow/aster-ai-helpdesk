import { useEffect, useState } from 'react';
import { History, RotateCcw, Save } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { ProfileRevision } from '../types';
import type { ProfileCategory, ProfileIntent, ServiceProfile } from '../../conversation';
import { configureProfile } from '../../conversation';
import { useToast } from '../../../shared/providers/ToastContext';
import { AdminPageHeader, LoadingBlock, SectionCard } from '../components/AdminUI';

const EMPTY: ServiceProfile = {
  brand_name: '',
  assistant_name: '',
  service_scope: '',
  welcome_message: '',
  placeholder: '',
  quick_questions: [],
  intents: [],
  categories: [],
  system_guidance: '',
};

const ACTION_LABEL: Record<ProfileRevision['action'], string> = {
  initial: '初始化',
  updated: '保存发布',
  reset: '恢复默认',
  rolled_back: '回滚',
};

export function ServiceProfilePage() {
  const toast = useToast();
  const [profile, setProfile] = useState<ServiceProfile>(EMPTY);
  const [quickText, setQuickText] = useState('');
  const [intentsText, setIntentsText] = useState('[]');
  const [categoriesText, setCategoriesText] = useState('[]');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [note, setNote] = useState('');
  const [revisions, setRevisions] = useState<ProfileRevision[]>([]);
  const [rollingBack, setRollingBack] = useState<number | null>(null);

  function apply(p: ServiceProfile) {
    setProfile(p);
    setQuickText((p.quick_questions || []).join('\n'));
    setIntentsText(JSON.stringify(p.intents || [], null, 2));
    setCategoriesText(JSON.stringify(p.categories || [], null, 2));
    configureProfile(p);
  }

  async function loadRevisions() {
    try {
      const res = await adminApi.profileRevisions({ limit: 20 });
      setRevisions(res.items);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载配置版本历史失败');
    }
  }

  useEffect(() => {
    adminApi
      .getProfile()
      .then(({ profile: p }) => apply(p))
      .catch((err) => toast.error(err instanceof ApiError ? err.message : '加载服务配置失败'))
      .finally(() => setLoading(false));
    void loadRevisions();
    // loadRevisions is intentionally scoped to this page and toast is stable.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [toast]);

  async function save() {
    let intents: ProfileIntent[];
    let categories: ProfileCategory[];
    try {
      intents = JSON.parse(intentsText) as ProfileIntent[];
      categories = JSON.parse(categoriesText) as ProfileCategory[];
      if (!Array.isArray(intents) || !Array.isArray(categories)) throw new Error('意图和分类必须为 JSON 数组');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'JSON 格式不正确');
      return;
    }
    setSaving(true);
    try {
      const res = await adminApi.updateProfile(
        {
          ...profile,
          quick_questions: quickText.split('\n').map((s) => s.trim()).filter(Boolean),
          intents,
          categories,
        },
        note,
      );
      apply(res.profile);
      setNote('');
      await loadRevisions();
      toast.success(`服务画像已保存为版本 ${res.revision?.version ?? '新版本'}，新的对话与分类立即生效`);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '保存服务配置失败');
    } finally {
      setSaving(false);
    }
  }

  async function reset() {
    if (!window.confirm('恢复为通用默认服务画像？当前自定义意图、分类和提示词将被替换。')) return;
    try {
      const res = await adminApi.resetProfile();
      apply(res.profile);
      setNote('');
      await loadRevisions();
      toast.success('已恢复通用默认配置');
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '恢复默认配置失败');
    }
  }

  async function rollback(revision: ProfileRevision) {
    if (
      !window.confirm(
        `将服务画像回滚到版本 ${revision.version}？\n当前配置会被该版本替换，历史版本会保留；回滚本身会生成一个新版本。`,
      )
    ) {
      return;
    }
    setRollingBack(revision.version);
    try {
      const res = await adminApi.rollbackProfile(revision.version, note || `在管理界面回滚到版本 ${revision.version}`);
      apply(res.profile);
      setNote('');
      await loadRevisions();
      toast.success(`已回滚到版本 ${revision.version}，并记录为版本 ${res.revision.version}`);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '回滚服务配置失败');
    } finally {
      setRollingBack(null);
    }
  }

  if (loading) return <LoadingBlock label="加载服务画像…" />;

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="服务配置"
        actions={
          <>
            <button type="button" className="btn-outline btn-sm px-3 py-2" onClick={reset}>
              <RotateCcw className="h-3.5 w-3.5" />
              恢复通用默认
            </button>
            <button type="button" className="btn-primary btn-sm px-3 py-2" onClick={save} disabled={saving}>
              <Save className="h-3.5 w-3.5" />
              {saving ? '保存中…' : '保存配置'}
            </button>
          </>
        }
      />

      <SectionCard title="变更说明">
        <label className="label" htmlFor="profile-note">本次发布的说明（可选，最多 200 字）</label>
        <input
          id="profile-note"
          className="input"
          maxLength={200}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="例如：上线新版退货政策意图，并收窄业务范围"
        />
        <p className="mt-2 text-[11px] leading-relaxed text-ink-400">
          每次保存、恢复默认或回滚都会记录不可变的完整画像快照、操作者与时间，便于按版本排查和回滚。
        </p>
      </SectionCard>

      <SectionCard title="品牌与对话入口">
        <div className="grid gap-4 md:grid-cols-2">
          <div>
            <label className="label" htmlFor="brand-name">品牌名称</label>
            <input id="brand-name" className="input" value={profile.brand_name} onChange={(e) => setProfile({ ...profile, brand_name: e.target.value })} />
          </div>
          <div>
            <label className="label" htmlFor="assistant-name">智能助手名称</label>
            <input id="assistant-name" className="input" value={profile.assistant_name} onChange={(e) => setProfile({ ...profile, assistant_name: e.target.value })} />
          </div>
          <div className="md:col-span-2">
            <label className="label" htmlFor="service-scope">业务范围说明（用于生成模型提示词）</label>
            <input id="service-scope" className="input" value={profile.service_scope} onChange={(e) => setProfile({ ...profile, service_scope: e.target.value })} placeholder="例如：面向中小企业的一站式财税服务平台，覆盖开户、记账与报税咨询" />
          </div>
          <div className="md:col-span-2">
            <label className="label" htmlFor="welcome-message">欢迎语</label>
            <textarea id="welcome-message" className="input min-h-[84px] resize-y" value={profile.welcome_message} onChange={(e) => setProfile({ ...profile, welcome_message: e.target.value })} />
          </div>
          <div>
            <label className="label" htmlFor="placeholder">输入框提示语</label>
            <input id="placeholder" className="input" value={profile.placeholder} onChange={(e) => setProfile({ ...profile, placeholder: e.target.value })} />
          </div>
          <div>
            <label className="label" htmlFor="quick-questions">快捷问题（每行一个，最多 8 个）</label>
            <textarea id="quick-questions" className="input min-h-[84px] resize-y" value={quickText} onChange={(e) => setQuickText(e.target.value)} />
          </div>
          <div className="md:col-span-2">
            <label className="label" htmlFor="system-guidance">业务补充规则（只提交给模型，不公开展示）</label>
            <textarea id="system-guidance" className="input min-h-[120px] resize-y" value={profile.system_guidance || ''} onChange={(e) => setProfile({ ...profile, system_guidance: e.target.value })} placeholder="例如：涉及个人账户、资金或医疗诊断时必须转人工；不得给出具体投资建议；需引用最新生效条款。" />
            <p className="mt-2 text-[11px] leading-relaxed text-ink-400">补充规则会附加到回答模型的系统提示词中，不能覆盖“只能依据已发布知识回答、不编造个人数据”的基础约束。</p>
          </div>
        </div>
      </SectionCard>

      <SectionCard title="版本历史与回滚">
        <p className="mb-3 flex items-start gap-2 text-[11.5px] leading-relaxed text-ink-400">
          <History className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          回滚会复制所选历史快照并生成新版本，不会删除之后的版本。仅展示最近 20 个版本。
        </p>
        {revisions.length === 0 ? (
          <p className="text-[12px] text-ink-400">暂无版本记录。</p>
        ) : (
          <div className="space-y-2">
            {revisions.map((revision, index) => (
              <div
                key={revision.id}
                className="flex flex-col gap-2 rounded-lg border border-line px-3 py-2.5 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2 text-[12.5px] font-medium text-ink-800">
                    <span>版本 {revision.version}</span>
                    {index === 0 && (
                      <span className="inline-flex items-center rounded-full bg-brand-50 px-2 py-0.5 text-[10px] font-medium text-brand-700">
                        当前
                      </span>
                    )}
                    <span className="inline-flex items-center rounded-full bg-sand-100 px-2 py-0.5 text-[10px] font-medium text-ink-500">
                      {ACTION_LABEL[revision.action]}
                    </span>
                    <span className="font-normal text-ink-400">
                      {revision.created_by_name || '系统'} · {new Date(revision.created_at).toLocaleString('zh-CN')}
                    </span>
                  </div>
                  <p className="mt-1 truncate text-[11.5px] text-ink-500" title={revision.note || ''}>
                    {revision.note || '未填写变更说明'}
                  </p>
                </div>
                {index > 0 && (
                  <button
                    type="button"
                    className="btn-outline btn-sm shrink-0 px-3 py-1.5"
                    disabled={rollingBack !== null}
                    onClick={() => void rollback(revision)}
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    {rollingBack === revision.version ? '回滚中…' : '回滚到此版本'}
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard title="意图配置">
        <p className="mb-3 text-[11.5px] leading-relaxed text-ink-400">
          每个意图包含 <code>key</code>、<code>label</code>、<code>description</code> 和可选 <code>keywords</code>（便于离线规则引擎与快路径）。<code>key</code> 使用小写 slug，必须保留 <code>other</code> 作为兜底。修改 key 不会自动迁移历史会话中的旧值。
        </p>
        <textarea
          className="input min-h-[260px] w-full resize-y font-mono text-[11.5px] leading-relaxed"
          spellCheck={false}
          aria-label="意图 JSON"
          value={intentsText}
          onChange={(e) => setIntentsText(e.target.value)}
        />
      </SectionCard>

      <SectionCard title="知识分类">
        <p className="mb-3 text-[11.5px] leading-relaxed text-ink-400">
          分类用于 FAQ 管理与筛选，每个分类包含 <code>key</code>、<code>label</code>、<code>description</code>；必须保留 <code>general</code>。意图与分类是两套独立 taxonomy，检索不再假设二者 key 相同。
        </p>
        <textarea
          className="input min-h-[200px] w-full resize-y font-mono text-[11.5px] leading-relaxed"
          spellCheck={false}
          aria-label="分类 JSON"
          value={categoriesText}
          onChange={(e) => setCategoriesText(e.target.value)}
        />
      </SectionCard>
    </div>
  );
}
