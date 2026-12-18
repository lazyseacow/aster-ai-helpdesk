import { useCallback, useEffect, useState } from 'react';
import { KeyRound, ShieldCheck, UserPlus, UsersRound } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { AdminRole, AdminUser, AuditLog, SLAPolicy, Team } from '../types';
import { useAdminAuth } from '../AdminAuthContext';
import { useToast } from '../../../shared/providers/ToastContext';
import { formatDateTime } from '../../../shared/lib/format';
import { AdminPageHeader, EmptyState, LoadingBlock, SectionCard } from '../components/AdminUI';

const ROLE_LABELS: Record<AdminRole, string> = {
  owner: '所有者',
  admin: '管理员',
  supervisor: '客服主管',
  agent: '客服专员',
  analyst: '数据分析',
};

const ROLES: AdminRole[] = ['owner', 'admin', 'supervisor', 'agent', 'analyst'];

export function TeamPage() {
  const toast = useToast();
  const { user: me } = useAdminAuth();
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState({ name: '', email: '', password: '', admin_role: 'agent' as AdminRole });
  const [drafts, setDrafts] = useState<Record<string, { admin_role: AdminRole; disabled: boolean }>>({});
  const [savingId, setSavingId] = useState('');
  const [teams, setTeams] = useState<Team[]>([]);
  const [sla, setSla] = useState<SLAPolicy | null>(null);
  const [teamForm, setTeamForm] = useState({ name: '', slug: '', description: '' });
  const [slaForm, setSlaForm] = useState({ name: '默认 SLA', first_response_minutes: 60, resolution_minutes: 240 });
  const [memberPick, setMemberPick] = useState<Record<string, string>>({});
  const [teamBusy, setTeamBusy] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const permissions = me?.permissions || [];
      const canTeams = permissions.includes('handoff:manage') || permissions.includes('settings:manage');
      const canSla = permissions.includes('conversation:read') || permissions.includes('settings:manage');
      const [team, audit, teamList, slaRes] = await Promise.all([
        permissions.includes('admin:manage') ? adminApi.users() : Promise.resolve({ items: [] as AdminUser[], total: 0 }),
        permissions.includes('audit:read') ? adminApi.auditLogs({ limit: 80 }) : Promise.resolve({ items: [] as AuditLog[], total: 0 }),
        canTeams ? adminApi.teams() : Promise.resolve({ items: [] as Team[], total: 0 }),
        canSla ? adminApi.slaPolicy() : Promise.resolve({ sla: null }),
      ]);
      setUsers(team.items || []);
      setLogs(audit.items || []);
      setTeams(teamList.items || []);
      const nextSla = slaRes.sla || null;
      setSla(nextSla);
      if (nextSla) {
        setSlaForm({ name: nextSla.name, first_response_minutes: nextSla.first_response_minutes, resolution_minutes: nextSla.resolution_minutes });
      }
      const next: Record<string, { admin_role: AdminRole; disabled: boolean }> = {};
      (team.items || []).forEach((u) => {
        next[u.id] = { admin_role: (u.admin_role || 'agent') as AdminRole, disabled: Boolean(u.disabled_at) };
      });
      setDrafts(next);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载团队与审计记录失败');
    } finally {
      setLoading(false);
    }
  }, [me?.permissions, toast]);

  useEffect(() => {
    load();
  }, [load]);

  async function handleCreate() {
    if (!form.name.trim() || !form.email.trim() || !form.password) {
      toast.error('请填写姓名、邮箱和初始密码');
      return;
    }
    setCreating(true);
    try {
      await adminApi.createUser(form);
      toast.success('管理员已创建，请通过安全渠道交付初始密码');
      setForm({ name: '', email: '', password: '', admin_role: 'agent' });
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建管理员失败');
    } finally {
      setCreating(false);
    }
  }

  async function handleSave(target: AdminUser) {
    const draft = drafts[target.id];
    if (!draft) return;
    setSavingId(target.id);
    try {
      await adminApi.updateUser(target.id, draft);
      toast.success('角色与状态已更新');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '更新失败');
    } finally {
      setSavingId('');
    }
  }

  async function handleResetPassword(target: AdminUser) {
    const password = window.prompt(`为「${target.name}」设置新的临时密码（8–72 位，含字母和数字）`);
    if (!password) return;
    try {
      await adminApi.resetUserPassword(target.id, password);
      toast.success('密码已重置，该管理员的全部会话已失效');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '重置密码失败');
    }
  }

  async function handleCreateTeam() {
    if (!teamForm.name.trim() || !teamForm.slug.trim()) {
      toast.error('请填写团队名称与 slug');
      return;
    }
    setTeamBusy('create');
    try {
      await adminApi.createTeam({ name: teamForm.name.trim(), slug: teamForm.slug.trim(), description: teamForm.description.trim(), is_active: true });
      setTeamForm({ name: '', slug: '', description: '' });
      toast.success('团队已创建');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建团队失败');
    } finally {
      setTeamBusy('');
    }
  }

  async function handleAddTeamMember(teamId: string) {
    const userId = memberPick[teamId];
    if (!userId) {
      toast.error('请选择要加入团队的管理员');
      return;
    }
    setTeamBusy(teamId);
    try {
      await adminApi.addTeamMember(teamId, userId);
      setMemberPick({ ...memberPick, [teamId]: '' });
      toast.success('团队成员已添加');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '添加团队成员失败');
    } finally {
      setTeamBusy('');
    }
  }

  async function handleRemoveTeamMember(teamId: string, userId: string) {
    setTeamBusy(teamId);
    try {
      await adminApi.removeTeamMember(teamId, userId);
      toast.success('团队成员已移除');
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '移除团队成员失败');
    } finally {
      setTeamBusy('');
    }
  }

  async function handleSaveSla() {
    setTeamBusy('sla');
    try {
      const res = await adminApi.updateSlaPolicy({
        name: slaForm.name.trim() || '默认 SLA',
        first_response_minutes: Number(slaForm.first_response_minutes),
        resolution_minutes: Number(slaForm.resolution_minutes),
      });
      setSla(res.sla);
      toast.success('默认 SLA 已更新，新工单将使用新时限');
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '更新 SLA 失败');
    } finally {
      setTeamBusy('');
    }
  }

  const permissions = me?.permissions || [];
  const canManageSettings = permissions.includes('settings:manage');
  const canSeeTeams = canManageSettings || permissions.includes('handoff:manage');

  return (
    <div className="space-y-5">
      <AdminPageHeader title="团队与审计" />

      <SectionCard title={<span className="inline-flex items-center gap-2"><ShieldCheck className="h-4 w-4" />管理员与角色</span>}>
        <div className="grid gap-3 rounded-xl border border-sand-200 bg-sand-50 p-3 md:grid-cols-[1fr_1.2fr_1fr_0.9fr_auto]">
          <input className="input py-2" placeholder="姓名" aria-label="新管理员姓名" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          <input className="input py-2" placeholder="邮箱" aria-label="新管理员邮箱" type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          <input className="input py-2" placeholder="初始密码（至少 8 位）" aria-label="初始密码" type="password" autoComplete="new-password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
          <select className="input py-2" aria-label="新管理员角色" value={form.admin_role} onChange={(e) => setForm({ ...form, admin_role: e.target.value as AdminRole })}>
            {ROLES.map((r) => <option key={r} value={r}>{ROLE_LABELS[r]}</option>)}
          </select>
          <button type="button" className="btn-primary" onClick={handleCreate} disabled={creating}>
            <UserPlus className="h-4 w-4" />{creating ? '创建中…' : '添加管理员'}
          </button>
        </div>

        {loading && users.length === 0 ? (
          <LoadingBlock label="加载管理员…" />
        ) : (
          <div className="mt-4 divide-y divide-sand-200/70">
            {users.map((u) => {
              const isSelf = u.id === me?.id;
              const draft = drafts[u.id] || { admin_role: (u.admin_role || 'agent') as AdminRole, disabled: Boolean(u.disabled_at) };
              return (
                <div key={u.id} className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center">
                  <div className="min-w-0 flex-1">
                    <p className="text-[13px] font-semibold text-ink">{u.name}{isSelf ? '（当前账号）' : ''}</p>
                    <p className="mt-0.5 font-mono text-[10.5px] text-ink-400">{u.email}</p>
                  </div>
                  <select
                    className="input w-auto py-1.5 text-[12px]"
                    aria-label={`${u.name} 的角色`}
                    disabled={isSelf}
                    value={draft.admin_role}
                    onChange={(e) => setDrafts({ ...drafts, [u.id]: { ...draft, admin_role: e.target.value as AdminRole } })}
                  >
                    {ROLES.map((r) => <option key={r} value={r}>{ROLE_LABELS[r]}</option>)}
                  </select>
                  <label className="inline-flex items-center gap-1.5 text-[11px] text-ink-400">
                    <input
                      type="checkbox"
                      disabled={isSelf}
                      checked={draft.disabled}
                      onChange={(e) => setDrafts({ ...drafts, [u.id]: { ...draft, disabled: e.target.checked } })}
                    />
                    停用
                  </label>
                  <div className="flex items-center gap-1.5">
                    {!isSelf && (
                      <>
                        <button type="button" className="btn-outline btn-sm" disabled={savingId === u.id} onClick={() => handleSave(u)}>保存</button>
                        <button type="button" className="btn-outline btn-sm px-2" title="重置密码" aria-label={`重置 ${u.name} 的密码`} onClick={() => handleResetPassword(u)}>
                          <KeyRound className="h-3.5 w-3.5" />
                        </button>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
        <p className="mt-3 text-[11px] leading-relaxed text-ink-400">
          所有者可管理管理员；管理员可管理知识、工单与集成；主管可发布知识；客服专员只能处理对话与工单；数据分析为只读。任何管理员都不能停用自己，也不能移除最后一位可用所有者。
        </p>
      </SectionCard>

      {canSeeTeams && (
        <SectionCard title={<span className="inline-flex items-center gap-2"><UsersRound className="h-4 w-4" />人工团队与 SLA</span>}>
          <div className="grid gap-2 rounded-xl border border-sand-200 bg-sand-50 p-3 md:grid-cols-[1fr_0.7fr_0.7fr_auto] md:items-end">
            <div>
              <label className="label" htmlFor="sla-name">SLA 名称</label>
              <input id="sla-name" className="input py-2" value={slaForm.name} disabled={!canManageSettings} onChange={(e) => setSlaForm({ ...slaForm, name: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="sla-first">首次响应（分钟）</label>
              <input id="sla-first" type="number" min={1} max={10080} className="input py-2" value={slaForm.first_response_minutes} disabled={!canManageSettings} onChange={(e) => setSlaForm({ ...slaForm, first_response_minutes: Number(e.target.value) })} />
            </div>
            <div>
              <label className="label" htmlFor="sla-resolution">解决时限（分钟）</label>
              <input id="sla-resolution" type="number" min={1} max={43200} className="input py-2" value={slaForm.resolution_minutes} disabled={!canManageSettings} onChange={(e) => setSlaForm({ ...slaForm, resolution_minutes: Number(e.target.value) })} />
            </div>
            {canManageSettings ? (
              <button type="button" className="btn-primary btn-sm" onClick={handleSaveSla} disabled={teamBusy === 'sla'}>{teamBusy === 'sla' ? '保存中…' : '保存 SLA'}</button>
            ) : <span className="text-[10.5px] text-ink-400">仅 owner/admin 可修改</span>}
          </div>
          <p className="mt-2 text-[10.5px] leading-relaxed text-ink-400">
            {sla ? `当前默认策略：首响 ${sla.first_response_minutes} 分钟 / 解决 ${sla.resolution_minutes} 分钟。` : '当前角色可查看团队，但无 SLA 读取权限。'}
            更新后仅影响新建/重开的工单；逾期阶段会通过 sla.breached Webhook 通知一次。
          </p>
          {canManageSettings && (
            <div className="mt-3 grid gap-2 rounded-xl border border-sand-200 p-3 md:grid-cols-[1fr_0.8fr_1.2fr_auto]">
              <input className="input py-2" placeholder="团队名称" aria-label="团队名称" value={teamForm.name} onChange={(e) => setTeamForm({ ...teamForm, name: e.target.value })} />
              <input className="input py-2 font-mono text-[11.5px]" placeholder="slug，如 tier1" aria-label="团队 slug" value={teamForm.slug} onChange={(e) => setTeamForm({ ...teamForm, slug: e.target.value })} />
              <input className="input py-2" placeholder="描述（可选）" aria-label="团队描述" value={teamForm.description} onChange={(e) => setTeamForm({ ...teamForm, description: e.target.value })} />
              <button type="button" className="btn-primary btn-sm" onClick={handleCreateTeam} disabled={teamBusy === 'create'}>{teamBusy === 'create' ? '创建中…' : '创建团队'}</button>
            </div>
          )}
          {teams.length === 0 ? (
            <EmptyState title="尚未创建人工团队" />
          ) : (
            <div className="mt-3 space-y-2">
              {teams.map((team) => {
                const candidates = users.filter((u) => !team.members.some((m) => m.user_id === u.id));
                return (
                  <div key={team.id} className="rounded-xl border border-sand-200 p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-[12.5px] font-semibold text-ink">{team.name}</p>
                      <span className="font-mono text-[10px] text-ink-400">{team.slug}</span>
                      <span className={`text-[10px] ${team.is_active ? 'text-brand-600' : 'text-ink-400'}`}>{team.is_active ? '启用' : '停用'}</span>
                      {team.description && <span className="text-[11px] text-ink-400">{team.description}</span>}
                    </div>
                    <div className="mt-2 flex flex-wrap items-center gap-1.5">
                      {team.members.length === 0 && <span className="text-[10.5px] text-ink-400">暂无成员</span>}
                      {team.members.map((m) => (
                        <span key={m.user_id} className="inline-flex items-center gap-1 rounded-full border border-sand-200 bg-paper px-2 py-0.5 text-[10.5px] text-ink-500">
                          {m.name}
                          {canManageSettings && (
                            <button type="button" className="text-ink-300 hover:text-coral-600" aria-label={`移除 ${m.name}`} disabled={teamBusy === team.id} onClick={() => handleRemoveTeamMember(team.id, m.user_id)}>×</button>
                          )}
                        </span>
                      ))}
                    </div>
                    {canManageSettings && (
                      <div className="mt-2 flex flex-wrap items-center gap-2">
                        <select className="input w-auto py-1.5 text-[11.5px]" aria-label={`${team.name} 添加成员`} value={memberPick[team.id] || ''} onChange={(e) => setMemberPick({ ...memberPick, [team.id]: e.target.value })}>
                          <option value="">选择管理员…</option>
                          {candidates.map((u) => <option key={u.id} value={u.id}>{u.name}（{u.admin_role}）</option>)}
                        </select>
                        <button type="button" className="btn-outline btn-sm" disabled={teamBusy === team.id || !memberPick[team.id]} onClick={() => handleAddTeamMember(team.id)}>添加成员</button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </SectionCard>
      )}

      <SectionCard
        title="审计日志"
        right={<span className="font-mono text-[10.5px] text-ink-400">最近 {logs.length} 条管理写操作</span>}
      >
        {loading && logs.length === 0 ? (
          <LoadingBlock label="加载审计日志…" />
        ) : logs.length === 0 ? (
          <EmptyState title="暂无审计记录" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px] text-left text-[11.5px]">
              <thead className="border-b border-sand-200 font-mono text-[10px] uppercase tracking-wide text-ink-400">
                <tr>
                  <th className="py-2 pr-3 font-medium">时间</th>
                  <th className="py-2 pr-3 font-medium">操作者</th>
                  <th className="py-2 pr-3 font-medium">动作</th>
                  <th className="py-2 pr-3 font-medium">结果</th>
                  <th className="py-2 font-medium">请求 ID</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-sand-200/60">
                {logs.map((log) => (
                  <tr key={log.id} className="text-ink-500">
                    <td className="whitespace-nowrap py-2 pr-3 font-mono text-[10.5px] text-ink-400">{formatDateTime(log.created_at)}</td>
                    <td className="py-2 pr-3"><span className="text-ink">{log.actor_name || '系统'}</span><span className="ml-1 font-mono text-[10px] text-ink-300">{log.actor_role}</span></td>
                    <td className="py-2 pr-3 font-mono text-[10.5px]">{log.action}</td>
                    <td className="py-2 pr-3 font-mono"><span className={log.status_code >= 400 ? 'text-coral-600' : 'text-brand-600'}>{log.status_code || '-'}</span></td>
                    <td className="py-2 font-mono text-[10px] text-ink-300">{log.request_id || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </SectionCard>
    </div>
  );
}
