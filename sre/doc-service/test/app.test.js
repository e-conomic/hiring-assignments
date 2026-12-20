'use strict';

const assert = require('node:assert/strict');
const { after, before, beforeEach, test } = require('node:test');
const { createApp } = require('../src/app');

const silentLogger = {
  info() {},
  warn() {},
  error() {},
};

let server;
let baseUrl;
let upstreamCalls;
let fetchBehavior;

before(async () => {
  const app = createApp({
    documentServiceUrl: 'http://upstream.test',
    upstreamTimeoutMs: 30,
    logger: silentLogger,
    fetchImpl: (...args) => {
      upstreamCalls.push(args);
      return fetchBehavior(...args);
    },
  });

  await new Promise((resolve) => {
    server = app.listen(0, '127.0.0.1', resolve);
  });
  baseUrl = `http://127.0.0.1:${server.address().port}`;
});

after(async () => {
  await new Promise((resolve, reject) => {
    server.close((error) => (error ? reject(error) : resolve()));
  });
});

beforeEach(() => {
  upstreamCalls = [];
  fetchBehavior = async () =>
    new Response('pdf contents', {
      status: 200,
      headers: { 'Content-Type': 'application/pdf' },
    });
});

test('GET /health returns service health', async () => {
  const response = await fetch(`${baseUrl}/health`);

  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { status: 'ok' });
  assert.ok(response.headers.get('x-request-id'));
  assert.equal(upstreamCalls.length, 0);
});

test('GET /:id returns the upstream PDF with its MIME type', async () => {
  const document = Buffer.from([0x25, 0x50, 0x44, 0x46, 0x00, 0xff]);
  fetchBehavior = async () =>
    new Response(document, {
      status: 200,
      headers: { 'Content-Type': 'application/pdf; charset=binary' },
    });

  const response = await fetch(`${baseUrl}/529852`);

  assert.equal(response.status, 200);
  assert.equal(response.headers.get('content-type'), 'application/pdf');
  assert.equal(response.headers.get('x-content-type-options'), 'nosniff');
  assert.deepEqual(Buffer.from(await response.arrayBuffer()), document);
  assert.equal(upstreamCalls.length, 1);
  assert.equal(String(upstreamCalls[0][0]), 'http://upstream.test/529852');
  assert.equal(
    upstreamCalls[0][1].headers.Accept,
    'application/pdf, image/png',
  );
});

test('GET /:id returns PNG content', async () => {
  fetchBehavior = async () =>
    new Response('png contents', {
      status: 200,
      headers: { 'Content-Type': 'image/png' },
    });

  const response = await fetch(`${baseUrl}/1`);

  assert.equal(response.status, 200);
  assert.equal(response.headers.get('content-type'), 'image/png');
  assert.equal(await response.text(), 'png contents');
});

test('GET /:id rejects an invalid ID without calling upstream', async () => {
  const response = await fetch(`${baseUrl}/not-a-number`);

  assert.equal(response.status, 400);
  assert.equal((await response.json()).error.code, 'INVALID_DOCUMENT_ID');
  assert.equal(upstreamCalls.length, 0);
});

test('GET /:id maps an upstream 404 to document not found', async () => {
  fetchBehavior = async () => new Response('missing', { status: 404 });

  const response = await fetch(`${baseUrl}/123`);

  assert.equal(response.status, 404);
  assert.equal((await response.json()).error.code, 'DOCUMENT_NOT_FOUND');
});

test('GET /:id fails safely when upstream returns an error', async () => {
  fetchBehavior = async () => new Response('unavailable', { status: 503 });

  const response = await fetch(`${baseUrl}/123`);

  assert.equal(response.status, 502);
  assert.equal((await response.json()).error.code, 'UPSTREAM_ERROR');
});

test('GET /:id fails safely when upstream cannot be reached', async () => {
  fetchBehavior = async () => {
    throw new Error('connection refused');
  };

  const response = await fetch(`${baseUrl}/123`);

  assert.equal(response.status, 502);
  assert.equal((await response.json()).error.code, 'UPSTREAM_UNAVAILABLE');
});

test('GET /:id returns 504 when the upstream request times out', async () => {
  fetchBehavior = async (url, { signal }) =>
    new Promise((resolve, reject) => {
      signal.addEventListener('abort', () => reject(new Error('aborted')), {
        once: true,
      });
    });

  const response = await fetch(`${baseUrl}/123`);

  assert.equal(response.status, 504);
  assert.equal((await response.json()).error.code, 'UPSTREAM_TIMEOUT');
});

test('GET /:id rejects an unsupported upstream MIME type', async () => {
  fetchBehavior = async () =>
    new Response('<html>not a document</html>', {
      status: 200,
      headers: { 'Content-Type': 'text/html' },
    });

  const response = await fetch(`${baseUrl}/123`);

  assert.equal(response.status, 502);
  assert.equal((await response.json()).error.code, 'UPSTREAM_INVALID_RESPONSE');
});

test('GET /metrics exposes Prometheus runtime and HTTP metrics', async () => {
  await fetch(`${baseUrl}/123`);

  const response = await fetch(`${baseUrl}/metrics`);
  const body = await response.text();

  assert.equal(response.status, 200);
  assert.match(response.headers.get('content-type'), /^text\/plain/);
  assert.match(body, /doc_service_process_cpu_user_seconds_total/);
  assert.match(body, /doc_service_http_requests_total/);
  assert.match(body, /doc_service_http_request_duration_seconds/);
  assert.ok(body.includes('route="/:id"'));
  assert.ok(!body.includes('route="/123"'));
});

test('unknown endpoints return a JSON 404', async () => {
  const response = await fetch(`${baseUrl}/documents/123`);

  assert.equal(response.status, 404);
  assert.equal((await response.json()).error.code, 'NOT_FOUND');
});
