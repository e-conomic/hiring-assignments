'use strict';

function positiveInteger(value, name) {
  const parsed = Number(value);

  if (!Number.isInteger(parsed) || parsed <= 0) {
    throw new Error(`${name} must be a positive integer`);
  }

  return parsed;
}

function loadConfig(env = process.env) {
  const documentServiceUrl = new URL(
    env.DOCUMENT_SERVICE_URL || 'http://localhost:3000',
  );

  if (!['http:', 'https:'].includes(documentServiceUrl.protocol)) {
    throw new Error('DOCUMENT_SERVICE_URL must use HTTP or HTTPS');
  }

  return Object.freeze({
    port: positiveInteger(env.PORT || '8080', 'PORT'),
    documentServiceUrl,
    upstreamTimeoutMs: positiveInteger(
      env.UPSTREAM_TIMEOUT_MS || '5000',
      'UPSTREAM_TIMEOUT_MS',
    ),
    logLevel: env.LOG_LEVEL || 'info',
    shutdownTimeoutMs: positiveInteger(
      env.SHUTDOWN_TIMEOUT_MS || '10000',
      'SHUTDOWN_TIMEOUT_MS',
    ),
  });
}

module.exports = { loadConfig };
