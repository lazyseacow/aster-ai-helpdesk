#!/usr/bin/env node
/**
 * Backup/restore drill for a Compose-managed PostgreSQL service.
 *
 * It dumps the live database into memory (never a plaintext repo file), creates
 * a uniquely named scratch database, restores the dump, compares row counts for
 * every application table, and always drops the scratch database.
 *
 * Usage:
 *   node scripts/verify-backup-restore.mjs
 * Optional env: ASTER_COMPOSE_FILES=docker-compose.yml,docker-compose.dev.yml
 *               ASTER_POSTGRES_SERVICE=postgres
 *
 * Run only against a disposable staging/CI stack: the dump remains in memory
 * and contains the source database's data while the drill is running.
 */
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const composeFiles = (process.env.ASTER_COMPOSE_FILES || 'docker-compose.yml,docker-compose.dev.yml')
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean);
const service = process.env.ASTER_POSTGRES_SERVICE || 'postgres';
const composeArgs = ['compose', ...composeFiles.flatMap((file) => ['-f', file])];
const restoreDB = `aster_restore_${Date.now()}`;
const TABLE_MAX_BYTES = 256 * 1024 * 1024;

const TABLES = [
  'workspaces',
  'users',
  'auth_sessions',
  'conversations',
  'messages',
  'ratings',
  'handoff_tickets',
  'faqs',
  'faq_revisions',
  'knowledge_documents',
  'knowledge_chunks',
  'faq_vector_outbox',
  'faq_index_state',
  'service_profile',
  'service_profile_revisions',
  'audit_logs',
  'api_keys',
  'webhooks',
  'webhook_deliveries',
  'widgets',
  'data_exports',
  'teams',
  'team_members',
  'sla_policies',
  'channel_integrations',
  'channel_identities',
  'channel_threads',
  'channel_messages',
  'channel_outbox',
  'schema_migrations',
];

function runCompose(args, { input, binary = false } = {}) {
  const result = spawnSync('docker', [...composeArgs, ...args], {
    cwd: root,
    input,
    encoding: binary ? undefined : 'utf8',
    maxBuffer: TABLE_MAX_BYTES,
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    const stderr = Buffer.isBuffer(result.stderr) ? result.stderr.toString('utf8') : result.stderr || '';
    throw new Error(`docker compose ${args.slice(0, 3).join(' ')} 失败（exit ${result.status}）：${stderr.trim().slice(0, 800)}`);
  }
  return result.stdout;
}

function execSQL(sql, database = '') {
  // database is either generated (safe identifier) or empty to use POSTGRES_DB.
  const dbExpr = database || '$POSTGRES_DB';
  return runCompose(
    ['exec', '-T', service, 'sh', '-c', `psql -U "$POSTGRES_USER" -d "${dbExpr}" -At -v ON_ERROR_STOP=1`],
    { input: sql },
  ).trim();
}

function tableCounts() {
  const sql = TABLES.map((table) => `SELECT '${table}|' || count(*) FROM public.${table}`).join(' UNION ALL ') + ';';
  return execSQL(sql).split(/\r?\n/).filter(Boolean).sort();
}

function restoredTableCounts() {
  const sql = TABLES.map((table) => `SELECT '${table}|' || count(*) FROM public.${table}`).join(' UNION ALL ') + ';';
  return execSQL(sql, restoreDB).split(/\r?\n/).filter(Boolean).sort();
}

let created = false;
try {
  console.log(`▶ Aster 备份恢复演练：scratch database = ${restoreDB}`);
  runCompose(['exec', '-T', service, 'sh', '-c', `createdb -U "$POSTGRES_USER" '${restoreDB}'`]);
  created = true;

  const dump = runCompose([
    'exec', '-T', service, 'sh', '-c',
    'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom --no-owner --no-privileges',
  ], { binary: true });
  if (!Buffer.isBuffer(dump) || dump.length === 0) throw new Error('pg_dump 返回空内容');
  console.log(`  dump bytes=${dump.length}`);

  runCompose([
    'exec', '-T', service, 'sh', '-c',
    `pg_restore -U "$POSTGRES_USER" -d '${restoreDB}' --no-owner --no-privileges --exit-on-error`,
  ], { input: dump });

  const sourceCounts = tableCounts();
  const restoredCounts = restoredTableCounts();
  const source = new Map(sourceCounts.map((line) => line.split('|')));
  const restored = new Map(restoredCounts.map((line) => line.split('|')));
  const mismatches = [];
  for (const table of TABLES) {
    if (source.get(table) !== restored.get(table)) {
      mismatches.push(`${table}: source=${source.get(table) ?? 'missing'} restored=${restored.get(table) ?? 'missing'}`);
    }
  }
  if (mismatches.length > 0) {
    throw new Error(`恢复后行数不一致：\n - ${mismatches.join('\n - ')}`);
  }
  const totalRows = [...restored.values()].reduce((sum, n) => sum + Number(n), 0);
  console.log(`  ✓ ${TABLES.length} 张表行数一致，合计 ${totalRows} 行；schema_migrations=${restored.get('schema_migrations')}`);
  console.log('  ✓ 备份恢复演练通过（scratch database 已自动清理）');
} catch (err) {
  console.error(`备份恢复演练失败：${err instanceof Error ? err.message : String(err)}`);
  process.exitCode = 1;
} finally {
  if (created) {
    try {
      runCompose(['exec', '-T', service, 'sh', '-c', `dropdb -U "$POSTGRES_USER" --if-exists '${restoreDB}'`]);
    } catch (err) {
      console.error(`清理 scratch database ${restoreDB} 失败：${err instanceof Error ? err.message : String(err)}`);
      process.exitCode = 1;
    }
  }
}
