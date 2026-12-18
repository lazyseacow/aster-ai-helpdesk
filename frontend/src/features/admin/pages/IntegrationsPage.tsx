import { useCallback, useEffect, useState } from 'react';
import { Copy, Inbox, KeyRound, MessageSquare, Plus, Webhook as WebhookIcon } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { APIKey, ChannelIntegration, Webhook, WebhookDelivery, Widget } from '../types';
import { useToast } from '../../../shared/providers/ToastContext';
import { formatDateTime } from '../../../shared/lib/format';
import { AdminPageHeader, EmptyState, LoadingBlock, SectionCard } from '../components/AdminUI';

const SCOPES = [
  { value: 'knowledge:read', label: '读取 FAQ 知识库' },
  { value: 'conversations:read', label: '读取对话记录' },
  { value: 'analytics:read', label: '读取运营总览' },
];
const EVENTS = ['conversation.updated', 'message.created', 'faq.published', 'sla.breached'];

function toggle(list: string[], value: string): string[] {
  return list.includes(value) ? list.filter((x) => x !== value) : [...list, value];
}

export function IntegrationsPage() {
  const toast = useToast();
  const [loading, setLoading] = useState(true);
  const [keys, setKeys] = useState<APIKey[]>([]);
  const [hooks, setHooks] = useState<Webhook[]>([]);
  const [deliveries, setDeliveries] = useState<WebhookDelivery[]>([]);
  const [widgets, setWidgets] = useState<Widget[]>([]);
  const [channels, setChannels] = useState<ChannelIntegration[]>([]);

  const [keyName, setKeyName] = useState('');
  const [keyScopes, setKeyScopes] = useState<string[]>(['knowledge:read']);
  const [newKey, setNewKey] = useState('');
  const [hookName, setHookName] = useState('');
  const [hookUrl, setHookUrl] = useState('');
  const [hookEvents, setHookEvents] = useState<string[]>(['conversation.updated']);
  const [newHookSecret, setNewHookSecret] = useState('');
  const [widgetName, setWidgetName] = useState('');
  const [widgetOrigins, setWidgetOrigins] = useState('');
  const [widgetGreeting, setWidgetGreeting] = useState('您好，请问有什么可以帮您？');
  const [channelName, setChannelName] = useState('');
  const [channelType, setChannelType] = useState<'email' | 'im' | 'webhook' | 'dingtalk' | 'feishu' | 'wecom'>('email');
  const [channelReplyUrl, setChannelReplyUrl] = useState('');
  const [providerSecret, setProviderSecret] = useState('');
  const [verifyToken, setVerifyToken] = useState('');
  const [encryptKey, setEncryptKey] = useState('');
  const [corpId, setCorpId] = useState('');
  const [connectionMode, setConnectionMode] = useState<'http' | 'stream'>('http');
  const [providerAppID, setProviderAppID] = useState('');
  const [newChannel, setNewChannel] = useState<{ secret: string; inbound_url: string } | null>(null);
  const [busy, setBusy] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [k, h, d, w, c] = await Promise.all([
        adminApi.apiKeys(),
        adminApi.webhooks(),
        adminApi.webhookDeliveries({ limit: 30 }),
        adminApi.widgets(),
        adminApi.channels(),
      ]);
      setKeys(k.items || []);
      setHooks(h.items || []);
      setDeliveries(d.items || []);
      setWidgets(w.items || []);
      setChannels(c.items || []);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载集成配置失败');
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    load();
  }, [load]);

  async function copy(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast.success(`${label}已复制`);
    } catch {
      toast.info('浏览器未允许自动复制，请手动选择文本复制');
    }
  }

  async function handleCreateKey() {
    if (!keyName.trim() || keyScopes.length === 0) {
      toast.error('请填写名称并至少选择一项权限');
      return;
    }
    setBusy('key');
    try {
      const created = await adminApi.createApiKey({ name: keyName, scopes: keyScopes });
      setNewKey(created.key || '');
      setKeyName('');
      toast.success('API Key 已创建，完整密钥只显示这一次');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建 API Key 失败');
    } finally {
      setBusy('');
    }
  }

  async function handleCreateHook() {
    if (!hookName.trim() || !hookUrl.trim() || hookEvents.length === 0) {
      toast.error('请填写名称、地址并至少选择一个事件');
      return;
    }
    setBusy('hook');
    try {
      const created = await adminApi.createWebhook({ name: hookName, url: hookUrl, events: hookEvents });
      setNewHookSecret(created.signing_secret || '');
      setHookName('');
      setHookUrl('');
      toast.success('Webhook 已创建，签名密钥只显示这一次');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建 Webhook 失败');
    } finally {
      setBusy('');
    }
  }

  async function handleCreateWidget() {
    if (!widgetName.trim() || !widgetOrigins.trim()) {
      toast.error('请填写组件名称和至少一个来源域名');
      return;
    }
    setBusy('widget');
    try {
      const origins = widgetOrigins.split(/\n|,/).map((s) => s.trim()).filter(Boolean);
      await adminApi.createWidget({ name: widgetName, allowed_origins: origins, greeting: widgetGreeting, is_active: true });
      setWidgetName('');
      toast.success('网站组件已创建');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建网站组件失败');
    } finally {
      setBusy('');
    }
  }

  async function handleCreateChannel() {
    if (!channelName.trim()) {
      toast.error('请填写渠道名称');
      return;
    }
    setBusy('channel');
    try {
      const created = await adminApi.createChannel({ name: channelName, channel_type: channelType, reply_url: channelReplyUrl.trim(), provider_secret: providerSecret.trim(), provider_verify_token: verifyToken.trim(), provider_encrypt_key: encryptKey.trim(), provider_corp_id: corpId.trim(), connection_mode: connectionMode, provider_app_id: providerAppID.trim() });
      setNewChannel({ secret: created.secret, inbound_url: created.inbound_url });
      setChannelName('');
      setChannelReplyUrl('');
      setProviderSecret('');
      setVerifyToken('');
      setEncryptKey('');
      setCorpId('');
      setProviderAppID('');
      toast.success('入站渠道已创建，签名密钥只显示这一次');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建渠道失败');
    } finally {
      setBusy('');
    }
  }

  async function handleToggleWidget(w: Widget) {
    try {
      await adminApi.updateWidget(w.id, {
        name: w.name,
        allowed_origins: w.allowed_origins,
        greeting: w.greeting,
        is_active: !w.is_active,
      });
      toast.success(w.is_active ? '组件已停用' : '组件已启用');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '更新组件失败');
    }
  }

  return (
    <div className="space-y-5">
      <AdminPageHeader title="集成与 API" />

      <SectionCard title={<span className="inline-flex items-center gap-2"><KeyRound className="h-4 w-4" />API Key</span>}>
        <div className="flex flex-col gap-3 rounded-xl border border-sand-200 bg-sand-50 p-3 lg:flex-row lg:items-center">
          <input className="input py-2 lg:w-[240px]" placeholder="例如：数据平台只读" aria-label="API Key 名称" value={keyName} onChange={(e) => setKeyName(e.target.value)} />
          <div className="flex flex-wrap gap-3">
            {SCOPES.map((s) => (
              <label key={s.value} className="inline-flex items-center gap-1.5 text-[11.5px] text-ink-500">
                <input type="checkbox" checked={keyScopes.includes(s.value)} onChange={() => setKeyScopes(toggle(keyScopes, s.value))} />
                {s.label}
              </label>
            ))}
          </div>
          <button type="button" className="btn-primary btn-sm lg:ml-auto" onClick={handleCreateKey} disabled={busy === 'key'}>
            <Plus className="h-3.5 w-3.5" />{busy === 'key' ? '创建中…' : '创建 Key'}
          </button>
        </div>
        {newKey && (
          <div className="mt-3 rounded-xl border border-brand-200 bg-brand-50 p-3">
            <p className="text-[11px] font-semibold text-brand-700">请立即保存，关闭页面后无法再次查看完整 Key：</p>
            <div className="mt-2 flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded-lg bg-paper px-2 py-1.5 font-mono text-[11px] text-ink">{newKey}</code>
              <button type="button" className="btn-outline btn-sm" onClick={() => copy(newKey, 'API Key')}><Copy className="h-3.5 w-3.5" />复制</button>
            </div>
            <p className="mt-2 font-mono text-[10.5px] text-ink-400">GET /api/v1/faqs · Header: X-API-Key</p>
          </div>
        )}
        {loading && keys.length === 0 ? <LoadingBlock label="加载 API Key…" /> : keys.length === 0 ? <EmptyState title="尚未创建 API Key" /> : (
          <div className="mt-3 space-y-2">
            {keys.map((k) => (
              <div key={k.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-sand-200 px-3 py-2.5">
                <div className="min-w-0 flex-1">
                  <p className="text-[12.5px] font-semibold text-ink">{k.name} <span className="ml-1 font-mono text-[10.5px] font-normal text-ink-400">{k.prefix}…</span></p>
                  <p className="mt-0.5 text-[10.5px] text-ink-400">{k.scopes.join(' · ')} · {k.last_used_at ? `最近使用 ${formatDateTime(k.last_used_at)}` : '尚未使用'}</p>
                </div>
                {k.revoked_at ? <span className="text-[10.5px] text-coral-600">已吊销</span> : (
                  <button type="button" className="btn-outline btn-sm" onClick={async () => {
                    if (!window.confirm(`吊销 API Key「${k.name}」？依赖它的调用会立即失败。`)) return;
                    try { await adminApi.revokeApiKey(k.id); toast.success('API Key 已吊销'); await load(); } catch (err) { toast.error(err instanceof ApiError ? err.message : '吊销失败'); }
                  }}>吊销</button>
                )}
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard title={<span className="inline-flex items-center gap-2"><WebhookIcon className="h-4 w-4" />Webhook</span>}>
        <div className="grid gap-2 rounded-xl border border-sand-200 bg-sand-50 p-3 md:grid-cols-[1fr_1.5fr]">
          <input className="input py-2" placeholder="例如：工单同步" aria-label="Webhook 名称" value={hookName} onChange={(e) => setHookName(e.target.value)} />
          <input className="input py-2 font-mono text-[11.5px]" placeholder="https://hooks.example.com/aster" aria-label="Webhook 地址" value={hookUrl} onChange={(e) => setHookUrl(e.target.value)} />
          <div className="flex flex-wrap gap-3 md:col-span-2">
            {EVENTS.map((e) => (
              <label key={e} className="inline-flex items-center gap-1.5 font-mono text-[11px] text-ink-500">
                <input type="checkbox" checked={hookEvents.includes(e)} onChange={() => setHookEvents(toggle(hookEvents, e))} />
                {e}
              </label>
            ))}
            <button type="button" className="btn-primary btn-sm ml-auto" onClick={handleCreateHook} disabled={busy === 'hook'}>
              <Plus className="h-3.5 w-3.5" />{busy === 'hook' ? '创建中…' : '创建 Webhook'}
            </button>
          </div>
        </div>
        <p className="mt-2 text-[10.5px] leading-relaxed text-ink-400">默认拒绝回环、内网和链路本地地址，且不跟随重定向。签名头：X-Aster-Signature，计算方式为 HMAC-SHA256(secret, timestamp + "." + body)。</p>
        {newHookSecret && (
          <div className="mt-3 rounded-xl border border-brand-200 bg-brand-50 p-3">
            <p className="text-[11px] font-semibold text-brand-700">签名密钥只显示这一次：</p>
            <div className="mt-2 flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded-lg bg-paper px-2 py-1.5 font-mono text-[11px]">{newHookSecret}</code>
              <button type="button" className="btn-outline btn-sm" onClick={() => copy(newHookSecret, '签名密钥')}><Copy className="h-3.5 w-3.5" />复制</button>
            </div>
          </div>
        )}
        {hooks.length > 0 && (
          <div className="mt-3 space-y-2">
            {hooks.map((h) => (
              <div key={h.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-sand-200 px-3 py-2.5">
                <div className="min-w-0 flex-1">
                  <p className="text-[12.5px] font-semibold text-ink">{h.name} <span className="ml-1 text-[10px] font-normal text-ink-400">{h.is_active ? '启用' : '停用'}</span></p>
                  <p className="mt-0.5 truncate font-mono text-[10.5px] text-ink-400">{h.url} · {h.events.join(', ')}</p>
                </div>
                <button type="button" className="btn-outline btn-sm" onClick={async () => {
                  if (!window.confirm(`删除 Webhook「${h.name}」？`)) return;
                  try { await adminApi.deleteWebhook(h.id); toast.success('Webhook 已删除'); await load(); } catch (err) { toast.error(err instanceof ApiError ? err.message : '删除失败'); }
                }}>删除</button>
              </div>
            ))}
          </div>
        )}
        {deliveries.length > 0 && (
          <div className="mt-4 max-h-[220px] overflow-y-auto rounded-xl border border-sand-200">
            <table className="w-full text-left text-[10.5px]">
              <thead className="sticky top-0 bg-paper font-mono text-ink-400"><tr><th className="px-2 py-1.5 font-medium">事件</th><th className="px-2 py-1.5 font-medium">状态</th><th className="px-2 py-1.5 font-medium">尝试</th><th className="px-2 py-1.5 font-medium">响应</th><th className="px-2 py-1.5 font-medium">时间</th></tr></thead>
              <tbody className="divide-y divide-sand-200/60">
                {deliveries.map((d) => (
                  <tr key={d.id} className="text-ink-500">
                    <td className="px-2 py-1.5 font-mono">{d.event_type}</td>
                    <td className={`px-2 py-1.5 font-mono ${d.status === 'success' ? 'text-brand-600' : d.status === 'failed' ? 'text-coral-600' : 'text-ink-400'}`}>{d.status}</td>
                    <td className="px-2 py-1.5 font-mono">{d.attempts}</td>
                    <td className="px-2 py-1.5 font-mono">{d.response_status || '-'}</td>
                    <td className="px-2 py-1.5 font-mono text-ink-400">{formatDateTime(d.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </SectionCard>

      <SectionCard title={<span className="inline-flex items-center gap-2"><Inbox className="h-4 w-4" />邮件 / 企业 IM 入站渠道</span>}>
        <div className="flex flex-col gap-2 rounded-xl border border-sand-200 bg-sand-50 p-3 md:flex-row md:items-center">
          <input className="input py-2 md:flex-1" placeholder="例如：客服邮箱网关" aria-label="入站渠道名称" value={channelName} onChange={(e) => setChannelName(e.target.value)} />
          <select className="input w-full py-2 md:w-[150px]" aria-label="渠道类型" value={channelType} onChange={(e) => setChannelType(e.target.value as 'email' | 'im' | 'webhook' | 'dingtalk' | 'feishu' | 'wecom')}>
            <option value="email">邮件 Email</option>
            <option value="im">企业 IM</option>
            <option value="dingtalk">钉钉机器人</option>
            <option value="feishu">飞书机器人</option>
            <option value="wecom">企业微信机器人</option>
            <option value="webhook">Webhook 网关</option>
          </select>
          <input className="input py-2 font-mono text-[11.5px] md:w-[260px]" placeholder="回复回调 URL（可选）" aria-label="回复回调地址" value={channelReplyUrl} onChange={(e) => setChannelReplyUrl(e.target.value)} />
          {(channelType === 'dingtalk' || channelType === 'feishu') && (
            <input className="input py-2 md:w-[210px]" type="password" autoComplete="off" placeholder="机器人签名 Secret（可选）" aria-label="机器人签名密钥" value={providerSecret} onChange={(e) => setProviderSecret(e.target.value)} />
          )}
          {(channelType === 'dingtalk' || channelType === 'feishu' || channelType === 'wecom') && (
            <>
              <select className="input py-2 md:w-[150px]" aria-label="连接方式" value={connectionMode} onChange={(e) => setConnectionMode(e.target.value as 'http' | 'stream')}>
                <option value="http">HTTP 回调/机器人</option>
                <option value="stream">WebSocket/Stream 长连接</option>
              </select>
              {connectionMode === 'stream' && (
                <input className="input py-2 md:w-[230px]" placeholder="AppID / ClientID / BotID" aria-label="长连接 AppID" value={providerAppID} onChange={(e) => setProviderAppID(e.target.value)} />
              )}
              <input className="input py-2 md:w-[190px]" placeholder="事件回调 Verify Token" aria-label="事件回调验证 Token" value={verifyToken} onChange={(e) => setVerifyToken(e.target.value)} />
              <input className="input py-2 md:w-[210px]" placeholder="事件加密 Key / EncodingAESKey" aria-label="事件加密密钥" value={encryptKey} onChange={(e) => setEncryptKey(e.target.value)} />
              <input className="input py-2 md:w-[170px]" placeholder="CorpID（企微可选）" aria-label="CorpID" value={corpId} onChange={(e) => setCorpId(e.target.value)} />
            </>
          )}
          <button type="button" className="btn-primary btn-sm" onClick={handleCreateChannel} disabled={busy === 'channel'}>
            <Plus className="h-3.5 w-3.5" />{busy === 'channel' ? '创建中…' : '创建渠道'}
          </button>
        </div>
        <p className="mt-2 text-[10.5px] leading-relaxed text-ink-400">
          外部邮件/IM 网关向入站地址 POST 签名 JSON；同一外部消息 ID 重放不会重复建消息/工单，外部线程映射到内部会话后直接进入人工队列并按默认 SLA 计时。填写回复回调 URL 后，人工回复会以同样签名头 POST 给通用网关；选择钉钉/飞书/企微机器人时，`reply_url` 填官方群机器人 Webhook URL，系统按对应官方文本协议与加签规则发送（钉钉/飞书可选填机器人签名 Secret）。事件回调还支持 `/api/channels/inbound/[id]/dingtalk`、`/feishu`、`/wecom`（飞书/企微加密事件需填 Verify Token、Encrypt Key；企微另填 EncodingAESKey 与 CorpID）。选择 WebSocket/Stream 长连接时，填写 AppID/ClientID/BotID 与 Secret（provider_secret），由官方 SDK/长连接客户端主动收消息；长连接模式不发 HTTP 入站回调。默认拒绝内网/回环目标，5 次失败后停止重试。
        </p>
        {newChannel && (
          <div className="mt-3 space-y-2 rounded-xl border border-brand-200 bg-brand-50 p-3">
            <p className="text-[11px] font-semibold text-brand-700">签名密钥只显示这一次，请立即保存：</p>
            <div className="flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded-lg bg-paper px-2 py-1.5 font-mono text-[11px]">{newChannel.secret}</code>
              <button type="button" className="btn-outline btn-sm" onClick={() => copy(newChannel.secret, '渠道签名密钥')}><Copy className="h-3.5 w-3.5" />复制</button>
            </div>
            <div className="flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded-lg bg-paper px-2 py-1.5 font-mono text-[11px]">{window.location.origin}{newChannel.inbound_url}</code>
              <button type="button" className="btn-outline btn-sm" onClick={() => copy(`${window.location.origin}${newChannel.inbound_url}`, '入站地址')}><Copy className="h-3.5 w-3.5" />复制</button>
            </div>
            <p className="font-mono text-[10px] text-ink-400">Headers: X-Aster-Timestamp=unix_seconds · X-Aster-Signature=hex(HMAC-SHA256(secret, timestamp + "." + raw_body))</p>
          </div>
        )}
        {loading && channels.length === 0 ? <LoadingBlock label="加载入站渠道…" /> : channels.length === 0 ? <EmptyState title="尚未创建入站渠道" /> : (
          <div className="mt-3 space-y-2">
            {channels.map((c) => (
              <div key={c.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-sand-200 px-3 py-2.5">
                <div className="min-w-0 flex-1">
                  <p className="text-[12.5px] font-semibold text-ink">{c.name} <span className="ml-1 font-mono text-[10px] font-normal text-ink-400">{c.channel_type}</span></p>
                  <p className="mt-0.5 truncate font-mono text-[10.5px] text-ink-400">{c.id}{c.reply_url ? ` · 回复回调 ${c.reply_url}` : ' · 仅入站'} · {formatDateTime(c.created_at)}</p>
                </div>
                <span className={`text-[10.5px] ${c.is_active ? 'text-brand-600' : 'text-ink-400'}`}>{c.is_active ? '启用' : '停用'}</span>
                <button type="button" className="btn-outline btn-sm" onClick={async () => {
                  if (!window.confirm(`删除入站渠道「${c.name}」？后续入站请求会被拒绝，映射与去重记录会一并删除。`)) return;
                  try { await adminApi.deleteChannel(c.id); setNewChannel(null); toast.success('入站渠道已删除'); await load(); } catch (err) { toast.error(err instanceof ApiError ? err.message : '删除失败'); }
                }}>删除</button>
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard title={<span className="inline-flex items-center gap-2"><MessageSquare className="h-4 w-4" />网站嵌入组件</span>}>
        <div className="grid gap-2 rounded-xl border border-sand-200 bg-sand-50 p-3 md:grid-cols-[1fr_1.2fr_1fr]">
          <input className="input py-2" placeholder="例如：官网帮助中心" aria-label="组件名称" value={widgetName} onChange={(e) => setWidgetName(e.target.value)} />
          <textarea className="input min-h-[42px] py-2 font-mono text-[11px]" placeholder="允许嵌入的网站来源，每行一个&#10;https://www.example.com" aria-label="允许的来源" value={widgetOrigins} onChange={(e) => setWidgetOrigins(e.target.value)} />
          <input className="input py-2" placeholder="欢迎语" aria-label="欢迎语" value={widgetGreeting} onChange={(e) => setWidgetGreeting(e.target.value)} />
          <button type="button" className="btn-primary btn-sm md:col-span-3 md:justify-self-start" onClick={handleCreateWidget} disabled={busy === 'widget'}>
            <Plus className="h-3.5 w-3.5" />{busy === 'widget' ? '创建中…' : '创建网站组件'}
          </button>
        </div>
        <p className="mt-2 text-[10.5px] leading-relaxed text-ink-400">访客会在独立 iframe 中获得仅能访问嵌入对话接口的短期会话；不会获得客户账号权限，也不会复用已登录客户 Cookie。</p>
        {loading && widgets.length === 0 ? <LoadingBlock label="加载嵌入组件…" /> : widgets.length === 0 ? <EmptyState title="尚未创建网站组件" /> : (
          <div className="mt-3 space-y-2.5">
            {widgets.map((w) => {
              const snippet = `<script src="${window.location.origin}/embed.js" data-aster-key="${w.public_key}"></script>`;
              return (
                <div key={w.id} className="rounded-xl border border-sand-200 p-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="text-[12.5px] font-semibold text-ink">{w.name}</p>
                    <span className={`text-[10px] ${w.is_active ? 'text-brand-600' : 'text-ink-400'}`}>{w.is_active ? '启用' : '停用'}</span>
                    <span className="ml-auto font-mono text-[10px] text-ink-400">{w.allowed_origins.join(' · ')}</span>
                  </div>
                  <div className="mt-2 flex items-center gap-2 rounded-lg bg-sand-50 px-2.5 py-2">
                    <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-[10.5px] text-ink-500">{snippet}</code>
                    <button type="button" className="btn-outline btn-sm shrink-0" onClick={() => copy(snippet, '嵌入代码')}><Copy className="h-3 w-3" />复制</button>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    <button type="button" className="btn-outline btn-sm" onClick={() => handleToggleWidget(w)}>{w.is_active ? '停用' : '启用'}</button>
                    <button type="button" className="btn-outline btn-sm" onClick={async () => {
                      if (!window.confirm(`删除嵌入组件「${w.name}」？现有访客会话将无法继续使用。`)) return;
                      try { await adminApi.deleteWidget(w.id); toast.success('组件已删除'); await load(); } catch (err) { toast.error(err instanceof ApiError ? err.message : '删除失败'); }
                    }}>删除</button>
                    <span className="ml-auto font-mono text-[10px] text-ink-300">{w.public_key}</span>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </SectionCard>
    </div>
  );
}
