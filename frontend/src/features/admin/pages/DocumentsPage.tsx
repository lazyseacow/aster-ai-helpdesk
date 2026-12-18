import { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, FileText, GitBranch, Pencil, Plus, RefreshCw, Send } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { KnowledgeDocument, KnowledgeDocumentInput } from '../types';
import type { Category } from '../../conversation';
import { CATEGORY_LIST } from '../../conversation';
import { formatDateTime } from '../../../shared/lib/format';
import { useToast } from '../../../shared/providers/ToastContext';
import { Modal, Spinner } from '../../../shared/ui/Modal';
import { AdminPageHeader, EmptyState, LoadingBlock, SectionCard } from '../components/AdminUI';

interface FormState {
  title: string;
  sourceType: 'text' | 'url';
  sourceUrl: string;
  content: string;
  category: Category;
  chunkSize: string;
  chunkOverlap: string;
  validUntil: string;
  note: string;
}

const EMPTY_FORM: FormState = {
  title: '',
  sourceType: 'text',
  sourceUrl: '',
  content: '',
  category: 'general',
  chunkSize: '600',
  chunkOverlap: '80',
  validUntil: '',
  note: '',
};

const STATUS_LABEL: Record<KnowledgeDocument['status'], string> = {
  draft: '草稿',
  published: '已发布',
  archived: '已归档',
};

const STATUS_CLASS: Record<KnowledgeDocument['status'], string> = {
  draft: 'bg-amber-50 text-amber-700',
  published: 'bg-brand-50 text-brand-700',
  archived: 'bg-sand-100 text-ink-400',
};

function toDateTimeLocal(value?: string | null): string {
  if (!value) return '';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function DocumentsPage() {
  const toast = useToast();
  const [documents, setDocuments] = useState<KnowledgeDocument[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [selected, setSelected] = useState<KnowledgeDocument | null>(null);
  const [loading, setLoading] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingId, setEditingId] = useState('');
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [versioning, setVersioning] = useState(false);

  const loadDetail = useCallback(async (id: string) => {
    if (!id) {
      setSelected(null);
      return;
    }
    setDetailLoading(true);
    try {
      const res = await adminApi.knowledgeDocument(id);
      setSelected(res.document);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载来源文档详情失败');
    } finally {
      setDetailLoading(false);
    }
  }, [toast]);

  const loadList = useCallback(async (silent = false) => {
    if (silent) setRefreshing(true);
    else setLoading(true);
    try {
      const res = await adminApi.knowledgeDocuments();
      const items = res.items || [];
      setDocuments(items);
      setSelectedId((current) => (current && items.some((d) => d.id === current) ? current : items[0]?.id || ''));
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载来源文档失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [toast]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  useEffect(() => {
    if (selectedId) void loadDetail(selectedId);
    else setSelected(null);
  }, [selectedId, loadDetail]);

  function openCreate() {
    setEditingId('');
    setForm(EMPTY_FORM);
    setFormError('');
    setModalOpen(true);
  }

  function openEdit() {
    if (!selected) return;
    setEditingId(selected.id);
    setForm({
      title: selected.title,
      sourceType: selected.source_type,
      sourceUrl: selected.source_url || '',
      content: selected.raw_content || '',
      category: selected.category || 'general',
      chunkSize: String(selected.chunk_size),
      chunkOverlap: String(selected.chunk_overlap),
      validUntil: toDateTimeLocal(selected.valid_until),
      note: selected.note || '',
    });
    setFormError('');
    setModalOpen(true);
  }

  async function save() {
    const title = form.title.trim();
    const content = form.content.trim();
    if (!title) {
      setFormError('请填写来源标题');
      return;
    }
    if (form.sourceType === 'url' && !form.sourceUrl.trim()) {
      setFormError('网页来源需要填写 URL');
      return;
    }
    if (form.sourceType === 'text' && !content) {
      setFormError('请粘贴文档文本');
      return;
    }
    const chunkSize = Number(form.chunkSize);
    const chunkOverlap = Number(form.chunkOverlap);
    if (!Number.isInteger(chunkSize) || chunkSize < 100 || chunkSize > 2000) {
      setFormError('分块大小需为 100–2000 的整数');
      return;
    }
    if (!Number.isInteger(chunkOverlap) || chunkOverlap < 0 || chunkOverlap >= chunkSize) {
      setFormError('分块重叠需为非负整数且小于分块大小');
      return;
    }
    const input: KnowledgeDocumentInput = {
      title,
      source_type: form.sourceType,
      source_url: form.sourceUrl.trim() || undefined,
      content: content || undefined,
      category: form.category,
      chunk_size: chunkSize,
      chunk_overlap: chunkOverlap,
      valid_until: form.validUntil ? new Date(form.validUntil).toISOString() : null,
      note: form.note.trim(),
    };
    setFormError('');
    setSaving(true);
    try {
      const res = editingId
        ? await adminApi.updateKnowledgeDocument(editingId, input)
        : await adminApi.createKnowledgeDocument(input);
      setModalOpen(false);
      setSelectedId(res.document.id);
      setSelected(res.document);
      await loadList(true);
      toast.success(editingId ? '草稿已更新并重新生成分块预览' : '来源文档已保存为草稿并生成分块预览');
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : '保存来源文档失败');
    } finally {
      setSaving(false);
    }
  }

  async function publish() {
    if (!selected) return;
    if (!window.confirm(`发布《${selected.title}》版本 ${selected.version}？\n同组旧版本会归档，其知识条目将停用，新分块生成可检索、带来源的引用。`)) return;
    setPublishing(true);
    try {
      const res = await adminApi.publishKnowledgeDocument(selected.id);
      toast.success(`已发布 ${res.faqs.length} 个分块，生成 ${res.faqs.length} 条可引用知识`);
      setSelected(res.document);
      await loadList(true);
      await loadDetail(res.document.id);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '发布来源文档失败');
    } finally {
      setPublishing(false);
    }
  }

  async function createVersion() {
    if (!selected) return;
    setVersioning(true);
    try {
      const res = await adminApi.newKnowledgeDocumentVersion(selected.id);
      toast.success(`已创建版本 ${res.document.version} 草稿，旧发布版本保持在线直到新版本发布`);
      setSelectedId(res.document.id);
      setSelected(res.document);
      await loadList(true);
      await loadDetail(res.document.id);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建新版本失败');
    } finally {
      setVersioning(false);
    }
  }

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="来源文档"
        actions={
          <>
            <button type="button" className="btn-outline btn-sm px-3 py-2" onClick={() => void loadList(true)} disabled={refreshing || loading}>
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              刷新
            </button>
            <button type="button" className="btn-primary btn-sm px-3.5 py-2" onClick={openCreate}>
              <Plus className="h-4 w-4" />
              导入来源
            </button>
          </>
        }
      />

      <p className="text-[12px] leading-relaxed text-ink-400">
        支持粘贴 Markdown/纯文本或由服务端安全抓取静态网页（不执行 JavaScript、不跟随重定向、默认拒绝私网/回环）。审核发布后每个分块成为可检索知识并保留来源 URL 与有效期；冲突提示为词面相似度信号，不自动判定重复。
      </p>

      {loading && documents.length === 0 ? (
        <div className="card"><LoadingBlock label="加载来源文档…" /></div>
      ) : documents.length === 0 ? (
        <div className="card"><EmptyState icon={FileText} title="还没有来源文档" action={<button type="button" onClick={openCreate} className="btn-primary btn-sm"><Plus className="h-4 w-4" />导入第一份来源</button>} /></div>
      ) : (
        <div className="grid gap-5 xl:grid-cols-[360px_1fr]">
          <div className="space-y-2">
            {documents.map((doc) => (
              <button
                key={doc.id}
                type="button"
                onClick={() => setSelectedId(doc.id)}
                className={`w-full rounded-2xl border p-4 text-left transition ${selectedId === doc.id ? 'border-brand-300 bg-brand-50/50' : 'border-sand-200 bg-paper hover:border-sand-300'}`}
              >
                <div className="flex items-start justify-between gap-2">
                  <span className="min-w-0 flex-1 text-[13px] font-semibold text-ink">{doc.title}</span>
                  <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${STATUS_CLASS[doc.status]}`}>{STATUS_LABEL[doc.status]}</span>
                </div>
                <p className="mt-1.5 text-[11px] text-ink-400">
                  版本 {doc.version} · {doc.source_type === 'url' ? '网页' : '文本'} · 更新于 {formatDateTime(doc.updated_at)}
                </p>
                {doc.source_url && <p className="mt-0.5 truncate font-mono text-[10px] text-ink-300">{doc.source_url}</p>}
              </button>
            ))}
          </div>

          <div className="min-w-0 space-y-4">
            {detailLoading && !selected ? (
              <div className="card"><LoadingBlock label="加载文档详情…" /></div>
            ) : selected ? (
              <>
                <SectionCard
                  title={`${selected.title} · v${selected.version}`}
                  right={
                    <div className="flex flex-wrap items-center gap-2">
                      {selected.status === 'draft' && (
                        <>
                          <button type="button" className="btn-outline btn-sm px-3 py-2" onClick={openEdit}>
                            <Pencil className="h-3.5 w-3.5" />
                            编辑草稿
                          </button>
                          <button type="button" className="btn-primary btn-sm px-3 py-2" onClick={() => void publish()} disabled={publishing}>
                            {publishing ? <Spinner className="h-3.5 w-3.5" /> : <Send className="h-3.5 w-3.5" />}
                            审核发布
                          </button>
                        </>
                      )}
                      {selected.status !== 'draft' && (
                        <button type="button" className="btn-outline btn-sm px-3 py-2" onClick={() => void createVersion()} disabled={versioning}>
                          {versioning ? <Spinner className="h-3.5 w-3.5" /> : <GitBranch className="h-3.5 w-3.5" />}
                          创建新版本草稿
                        </button>
                      )}
                    </div>
                  }
                >
                  <div className="flex flex-wrap gap-x-5 gap-y-1.5 text-[11.5px] text-ink-400">
                    <span>状态：<b className="text-ink">{STATUS_LABEL[selected.status]}</b></span>
                    <span>分类：<b className="text-ink">{selected.category}</b></span>
                    <span>分块：{selected.chunk_size} / 重叠 {selected.chunk_overlap}</span>
                    {selected.valid_until && <span>有效期至 {formatDateTime(selected.valid_until)}</span>}
                    {selected.source_url && <span className="font-mono">来源：{selected.source_url}</span>}
                  </div>
                  {selected.note && <p className="mt-2 text-[11.5px] text-ink-400">备注：{selected.note}</p>}
                </SectionCard>

                {(selected.warnings?.length || 0) > 0 && (
                  <div className="rounded-2xl border border-amber-200 bg-amber-50 p-4">
                    <p className="flex items-center gap-2 text-[12px] font-bold text-amber-800"><AlertTriangle className="h-4 w-4" />冲突与治理提示（不自动阻断发布）</p>
                    <ul className="mt-2 space-y-1.5 text-[11.5px] leading-relaxed text-amber-800">
                      {selected.warnings?.map((w, i) => <li key={`${w.code}-${w.chunk_id || i}-${i}`}>· {w.message}</li>)}
                    </ul>
                  </div>
                )}

                <div className="space-y-3">
                  {(selected.chunks || []).map((chunk) => (
                    <div key={chunk.id} className="card p-4">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-ink-400">
                        <span className="font-semibold text-ink">分块 #{chunk.ordinal + 1}{chunk.heading ? ` · ${chunk.heading}` : ''}</span>
                        <span>{chunk.char_count} 字符 · {chunk.id.slice(0, 8)}{chunk.faq_id ? ` · FAQ ${chunk.faq_id.slice(0, 8)}` : ''}</span>
                      </div>
                      <p className="mt-2 whitespace-pre-wrap text-[12.5px] leading-relaxed text-ink-500">{chunk.content}</p>
                    </div>
                  ))}
                </div>
              </>
            ) : (
              <div className="card"><EmptyState title="选择左侧文档查看分块预览" /></div>
            )}
          </div>
        </div>
      )}

      <Modal
        open={modalOpen}
        onClose={() => { if (!saving) setModalOpen(false); }}
        size="lg"
        title={editingId ? '编辑来源文档草稿' : '导入来源文档'}
        footer={
          <>
            <button type="button" className="btn-outline" onClick={() => setModalOpen(false)} disabled={saving}>取消</button>
            <button type="button" className="btn-primary" onClick={() => void save()} disabled={saving}>
              {saving && <Spinner />}
              {saving ? '正在保存并生成分块…' : editingId ? '保存草稿' : '生成分块预览'}
            </button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="doc-title">标题</label>
              <input id="doc-title" className="input" value={form.title} onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))} maxLength={200} />
            </div>
            <div>
              <label className="label" htmlFor="doc-source-type">来源类型</label>
              <select id="doc-source-type" className="input" value={form.sourceType} onChange={(e) => setForm((f) => ({ ...f, sourceType: e.target.value as 'text' | 'url' }))}>
                <option value="text">粘贴文本 / Markdown</option>
                <option value="url">网页 URL</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="doc-category">知识分类</label>
              <select id="doc-category" className="input" value={form.category} onChange={(e) => setForm((f) => ({ ...f, category: e.target.value as Category }))}>
                {Array.from(new Set([...CATEGORY_LIST, form.category])).map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="doc-valid-until">有效期至（本地时间，留空长期有效）</label>
              <input id="doc-valid-until" type="datetime-local" className="input" value={form.validUntil} onChange={(e) => setForm((f) => ({ ...f, validUntil: e.target.value }))} />
            </div>
            {form.sourceType === 'url' && (
              <div className="sm:col-span-2">
                <label className="label" htmlFor="doc-source-url">来源 URL</label>
                <input id="doc-source-url" type="url" className="input font-mono" placeholder="https://example.com/policy" value={form.sourceUrl} onChange={(e) => setForm((f) => ({ ...f, sourceUrl: e.target.value }))} maxLength={500} />
                <p className="mt-1 text-[11px] text-ink-400">内容留空时由服务端抓取；JS 动态页面请改为粘贴文本。</p>
              </div>
            )}
            <div>
              <label className="label" htmlFor="doc-chunk-size">分块大小（100–2000 字符）</label>
              <input id="doc-chunk-size" type="number" min={100} max={2000} className="input" value={form.chunkSize} onChange={(e) => setForm((f) => ({ ...f, chunkSize: e.target.value }))} />
            </div>
            <div>
              <label className="label" htmlFor="doc-chunk-overlap">分块重叠（字符）</label>
              <input id="doc-chunk-overlap" type="number" min={0} max={1999} className="input" value={form.chunkOverlap} onChange={(e) => setForm((f) => ({ ...f, chunkOverlap: e.target.value }))} />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="doc-content">{form.sourceType === 'url' ? '粘贴文本内容（可选，覆盖自动抓取）' : '文档文本 / Markdown'}</label>
            <textarea id="doc-content" className="input min-h-[220px] resize-y font-mono text-[12px] leading-relaxed" placeholder={'# 退款政策\n\n## 申请时限\n请在签收后 7 个工作日内提交申请……'} value={form.content} onChange={(e) => setForm((f) => ({ ...f, content: e.target.value }))} />
          </div>
          <div>
            <label className="label" htmlFor="doc-note">备注（可选，最多 200 字）</label>
            <input id="doc-note" className="input" value={form.note} onChange={(e) => setForm((f) => ({ ...f, note: e.target.value }))} maxLength={200} />
          </div>
          {formError && <div className="rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5 text-xs font-semibold leading-relaxed text-coral-600">{formError}</div>}
        </div>
      </Modal>
    </div>
  );
}
