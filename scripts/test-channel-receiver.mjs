#!/usr/bin/env node
// Tiny local-only HTTP receiver used by the channel reply E2E. It records the
// last callbacks in memory; never deploy this as an internet-facing service.
import http from 'node:http';

const received = [];
const port = Number(process.env.RECEIVER_PORT || 18090);
http
  .createServer((req, res) => {
    if (req.method === 'GET' && req.url === '/received') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ items: received }));
      return;
    }
    if (req.method === 'POST') {
      let raw = '';
      req.on('data', (chunk) => {
        raw += chunk;
        if (raw.length > 1_000_000) req.destroy();
      });
      req.on('end', () => {
        let body = null;
        try { body = JSON.parse(raw); } catch { body = raw; }
        received.push({
          path: (req.url || '').split('?')[0],
          url: req.url || '',
          timestamp: req.headers['x-aster-timestamp'] || '',
          signature: req.headers['x-aster-signature'] || '',
          event: req.headers['x-aster-event'] || '',
          raw,
          body,
        });
        const path = (req.url || '').split('?')[0];
        const reply = path === '/dingtalk' || path === '/wecom'
          ? '{"errcode":0,"errmsg":"ok"}'
          : path === '/feishu'
            ? '{"code":0,"msg":"success","data":{}}'
            : '{"ok":true}';
        res.writeHead(200, { 'Content-Type': 'application/json' });
        res.end(reply);
      });
      return;
    }
    res.writeHead(404);
    res.end();
  })
  .listen(port, '0.0.0.0', () => process.stdout.write(`receiver listening on ${port}\n`));
