#!/usr/bin/env node
/**
 * Runs backend Go tests with an atomic coverage profile and enforces a minimum
 * total statement-coverage percentage. This is a floor against silent drift,
 * not a substitute for the HTTP/DB E2E suites.
 *
 * Usage: node scripts/check-go-coverage.mjs [minPercent=20]
 */
import { spawnSync } from 'node:child_process';
import { existsSync, rmSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const backend = path.join(root, 'backend');
const min = Number(process.argv[2] ?? 20);
if (!Number.isFinite(min) || min < 0 || min > 100) {
  console.error('minPercent must be 0-100');
  process.exit(2);
}
const profile = path.join(backend, 'coverage.out');
function run(args, capture = false) {
  const r = spawnSync('go', args, { cwd: backend, encoding: 'utf8', timeout: 300_000, stdio: capture ? ['ignore', 'pipe', 'pipe'] : 'inherit' });
  if (r.error) throw r.error;
  return r;
}
try {
  const test = run(['test', '-covermode=atomic', '-coverprofile=coverage.out', './...'], true);
  if (test.status !== 0) {
    process.stderr.write(test.stdout || '');
    process.stderr.write(test.stderr || '');
    throw new Error(`go test exited ${test.status}`);
  }
  const report = run(['tool', 'cover', '-func=coverage.out'], true);
  if (report.status !== 0) {
    process.stderr.write(report.stderr || '');
    throw new Error('go tool cover failed');
  }
  const lines = (report.stdout || '').trim().split(/\r?\n/).filter(Boolean);
  const last = lines[lines.length - 1] || '';
  const m = last.match(/total:\s+\(statements\)\s+([\d.]+)%/);
  if (!m) throw new Error(`could not parse coverage total from: ${last}`);
  const total = Number(m[1]);
  console.log(`Go statement coverage: ${total.toFixed(1)}% (gate ${min.toFixed(1)}%)`);
  if (total < min) throw new Error(`coverage ${total.toFixed(1)}% is below gate ${min.toFixed(1)}%`);
  console.log('Go coverage gate passed.');
} finally {
  if (existsSync(profile)) rmSync(profile, { force: true });
}
