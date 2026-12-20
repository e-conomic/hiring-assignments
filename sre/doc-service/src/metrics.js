'use strict';

const {
  Counter,
  Histogram,
  Registry,
  collectDefaultMetrics,
} = require('@prometheus-io/client');

function createMetrics() {
  const registry = new Registry();

  collectDefaultMetrics({
    register: registry,
    prefix: 'doc_service_',
  });

  const requestsTotal = new Counter({
    name: 'doc_service_http_requests_total',
    help: 'Total number of completed HTTP requests.',
    labelNames: ['method', 'route', 'status_code'],
    registers: [registry],
  });

  const requestDurationSeconds = new Histogram({
    name: 'doc_service_http_request_duration_seconds',
    help: 'Duration of completed HTTP requests in seconds.',
    labelNames: ['method', 'route', 'status_code'],
    registers: [registry],
  });

  return { registry, requestsTotal, requestDurationSeconds };
}

module.exports = { createMetrics };
