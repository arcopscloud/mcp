import http from 'k6/http';
import { check } from 'k6';

export const options = {
  vus: 20,
  duration: '15s',
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<200'],
  },
};

const BASE_URL = __ENV.MCP_URL || 'http://127.0.0.1:8084/mcp';

const HEADERS = {
  'Content-Type': 'application/json',
  'Accept': 'application/json, text/event-stream',
};

export default function () {
  // Rotate synthetic IP header per VU so ingress limiter tests steady-state throughput cleanly
  const headers = Object.assign({}, HEADERS, {
    'CF-Connecting-IP': `10.0.0.${__VU}`,
  });

  const listPayload = JSON.stringify({
    jsonrpc: '2.0',
    id: 1,
    method: 'tools/list',
    params: {},
  });

  const r1 = http.post(BASE_URL, listPayload, { headers });
  check(r1, {
    'tools/list 200': (r) => r.status === 200,
    'contains arcops_db_query': (r) => r.body && r.body.includes('arcops_db_query'),
  });

  const docsPayload = JSON.stringify({
    jsonrpc: '2.0',
    id: 2,
    method: 'tools/call',
    params: { name: 'arcops_get_docs', arguments: { topic: 'docs' } },
  });

  const r2 = http.post(BASE_URL, docsPayload, { headers });
  check(r2, {
    'arcops_get_docs 200': (r) => r.status === 200,
  });
}

