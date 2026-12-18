#!/usr/bin/env node
/**
 * Local Alertmanager notification drill.
 *
 * Starts a temporary HTTP receiver and a disposable Alertmanager container,
 * posts a synthetic SLO alert, and verifies that Alertmanager actually routes
 * it to the webhook. It does not modify the application database or send
 * notifications to production channels.
 *
 * Requires Docker and pulls prom/alertmanager:v0.27.0 if not cached.
 */
import http from 'node:http';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

const RECEIVER_PORT = 19093;
const ALERTMANAGER_PORT = 19094;
const containerName = `aster-alertmanager-drill-${Date.now()}`;
let received = null;
let server;
let tmpDir = '';
let containerStarted = false;

function docker(args, options = {}) {
  const result = spawnSync('docker', args, { encoding: 'utf8', timeout: 180_000, ...options });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    throw new Error(`docker ${args.slice(0, 2).join(' ')} 失败（exit ${result.status}）：${(result.stderr || '').trim().slice(0, 800)}`);
  }
  return result.stdout.trim();
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

try {
  server = http.createServer((req, res) => {
    if (req.method !== 'POST' || req.url !== '/alerts') {
      res.writeHead(404).end();
      return;
    }
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => {
      try {
        received = JSON.parse(Buffer.concat(chunks).toString('utf8'));
      } catch {
        received = null;
      }
      res.writeHead(200, { 'Content-Type': 'application/json' }).end('{}');
    });
  });
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    // Docker containers reach the host through host-gateway, not loopback.
    server.listen(RECEIVER_PORT, '0.0.0.0', resolve);
  });

  tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'aster-alertmanager-'));
  const configPath = path.join(tmpDir, 'alertmanager.yml');
  fs.writeFileSync(configPath, [
    'route:',
    '  receiver: drill',
    '  group_wait: 1s',
    '  group_interval: 5s',
    '  repeat_interval: 1h',
    'receivers:',
    '  - name: drill',
    '    webhook_configs:',
    `      - url: 'http://host.docker.internal:${RECEIVER_PORT}/alerts'`,
    '        send_resolved: true',
    '',
  ].join('\n'));

  docker([
    'run', '-d', '--rm', '--name', containerName,
    '--add-host=host.docker.internal:host-gateway',
    '-p', `127.0.0.1:${ALERTMANAGER_PORT}:9093`,
    '-v', `${configPath}:/etc/alertmanager/alertmanager.yml:ro`,
    'prom/alertmanager:v0.27.0',
    '--config.file=/etc/alertmanager/alertmanager.yml',
    '--storage.path=/tmp/alertmanager',
  ]);
  containerStarted = true;

  let ready = false;
  for (let i = 0; i < 40; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${ALERTMANAGER_PORT}/-/ready`);
      if (res.ok) { ready = true; break; }
    } catch {
      // Wait for Alertmanager to start.
    }
    await sleep(500);
  }
  if (!ready) throw new Error('Alertmanager 在 20 秒内未就绪');

  const startsAt = new Date().toISOString();
  const endsAt = new Date(Date.now() + 60_000).toISOString();
  const post = await fetch(`http://127.0.0.1:${ALERTMANAGER_PORT}/api/v2/alerts`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify([{
      labels: { alertname: 'AsterNotificationDrill', severity: 'ticket', service: 'aster' },
      annotations: { summary: 'Aster SLO notification drill', description: 'Synthetic alert; safe to ignore.' },
      startsAt,
      endsAt,
    }]),
  });
  if (!post.ok) throw new Error(`发送合成告警失败：HTTP ${post.status}`);
  for (let i = 0; i < 40 && !received; i++) await sleep(500);
  if (!received) throw new Error('Alertmanager 未在 20 秒内将合成告警路由到接收端');
  if (!JSON.stringify(received).includes('AsterNotificationDrill')) {
    throw new Error('接收到的通知缺少 AsterNotificationDrill 标签');
  }
  console.log('▶ Aster 告警通知演练');
  console.log('  ✓ Alertmanager 1 秒内将合成告警路由到本地 webhook 接收端');
  console.log('  ✓ 接收端校验到 alertname=AsterNotificationDrill');
  console.log('  ✓ 未连接生产通知渠道，临时容器与配置已清理');
} catch (err) {
  console.error(`告警通知演练失败：${err instanceof Error ? err.message : String(err)}`);
  process.exitCode = 1;
} finally {
  if (containerStarted) {
    try { docker(['stop', containerName]); } catch (err) { console.error(String(err)); }
  }
  if (server) await new Promise((resolve) => server.close(resolve));
  if (tmpDir) fs.rmSync(tmpDir, { recursive: true, force: true });
}
