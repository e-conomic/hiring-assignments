'use strict';

const { randomUUID } = require('node:crypto');
const { Readable } = require('node:stream');
const { pipeline } = require('node:stream/promises');
const express = require('express');
const { createLogger } = require('./logger');
const { createMetrics } = require('./metrics');

const ID_PATTERN = /^\d{1,20}$/;
const SUPPORTED_CONTENT_TYPES = new Set(['application/pdf', 'image/png']);

function httpError(statusCode, code, message, options) {
  return Object.assign(new Error(message, options), { statusCode, code });
}

function documentUrl(baseUrl, id) {
  const url = new URL(baseUrl);
  url.pathname = `${url.pathname.replace(/\/+$/, '')}/${id}`;
  url.search = '';
  url.hash = '';
  return url;
}

function createApp({
  documentServiceUrl = 'http://localhost:3000',
  upstreamTimeoutMs = 5000,
  fetchImpl = globalThis.fetch,
  logger = createLogger('info'),
} = {}) {
  if (typeof fetchImpl !== 'function') {
    throw new Error('A Fetch API implementation is required');
  }

  const app = express();
  const metrics = createMetrics();

  app.disable('x-powered-by');

  app.use((req, res, next) => {
    const start = process.hrtime.bigint();
    req.id = randomUUID();
    res.setHeader('X-Request-Id', req.id);

    res.once('finish', () => {
      const durationSeconds = Number(process.hrtime.bigint() - start) / 1e9;
      const labels = {
        method: req.method,
        route: req.route?.path || 'unmatched',
        status_code: String(res.statusCode),
      };

      metrics.requestsTotal.inc(labels);
      metrics.requestDurationSeconds.observe(labels, durationSeconds);
      logger.info(
        {
          requestId: req.id,
          method: req.method,
          path: req.originalUrl,
          statusCode: res.statusCode,
          durationMs: Math.round(durationSeconds * 1000),
        },
        'request completed',
      );
    });

    next();
  });

  app.get('/health', (req, res) => {
    res.json({ status: 'ok' });
  });

  app.get('/metrics', async (req, res, next) => {
    try {
      res.set('Content-Type', metrics.registry.contentType);
      res.send(await metrics.registry.metrics());
    } catch (error) {
      next(error);
    }
  });

  app.get('/:id', async (req, res, next) => {
    const { id } = req.params;

    if (!ID_PATTERN.test(id)) {
      next(
        httpError(
          400,
          'INVALID_DOCUMENT_ID',
          'Document ID must contain between 1 and 20 digits',
        ),
      );
      return;
    }

    const controller = new AbortController();
    let timedOut = false;
    let upstreamResponse;
    const timeout = setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, upstreamTimeoutMs);
    const abortUpstream = () => {
      if (!res.writableFinished) {
        controller.abort();
      }
    };

    res.once('close', abortUpstream);

    try {
      upstreamResponse = await fetchImpl(documentUrl(documentServiceUrl, id), {
        headers: { Accept: 'application/pdf, image/png' },
        redirect: 'error',
        signal: controller.signal,
      });

      if (!upstreamResponse.ok) {
        upstreamResponse.body?.cancel().catch(() => {});

        if (upstreamResponse.status === 404) {
          throw httpError(404, 'DOCUMENT_NOT_FOUND', 'Document not found');
        }

        throw httpError(
          502,
          'UPSTREAM_ERROR',
          'Document service returned an unsuccessful response',
        );
      }

      const contentType = upstreamResponse.headers
        .get('content-type')
        ?.split(';', 1)[0]
        .trim()
        .toLowerCase();

      if (!SUPPORTED_CONTENT_TYPES.has(contentType) || !upstreamResponse.body) {
        upstreamResponse.body?.cancel().catch(() => {});
        throw httpError(
          502,
          'UPSTREAM_INVALID_RESPONSE',
          'Document service returned an unsupported response',
        );
      }

      res.status(200);
      res.setHeader('Content-Type', contentType);
      res.setHeader('X-Content-Type-Options', 'nosniff');

      const contentLength = upstreamResponse.headers.get('content-length');
      if (contentLength) {
        res.setHeader('Content-Length', contentLength);
      }

      await pipeline(Readable.fromWeb(upstreamResponse.body), res);
    } catch (error) {
      if (res.destroyed) {
        return;
      }

      if (timedOut) {
        next(
          httpError(504, 'UPSTREAM_TIMEOUT', 'Document service timed out', {
            cause: error,
          }),
        );
        return;
      }

      if (controller.signal.aborted) {
        return;
      }

      if (error.statusCode || upstreamResponse) {
        next(error);
        return;
      }

      next(
        httpError(
          502,
          'UPSTREAM_UNAVAILABLE',
          'Document service is unavailable',
          { cause: error },
        ),
      );
    } finally {
      clearTimeout(timeout);
      res.off('close', abortUpstream);
    }
  });

  app.use((req, res) => {
    res.status(404).json({
      error: { code: 'NOT_FOUND', message: 'Endpoint not found' },
    });
  });

  app.use((error, req, res, next) => {
    const statusCode = error.statusCode || 500;
    const log = statusCode >= 500 ? logger.error : logger.warn;
    log.call(
      logger,
      { err: error, requestId: req.id },
      'request failed',
    );

    if (res.headersSent) {
      next(error);
      return;
    }

    res.status(statusCode).json({
      error: {
        code: error.code || 'INTERNAL_ERROR',
        message:
          statusCode >= 500 && !error.code
            ? 'Internal server error'
            : error.message,
      },
    });
  });

  return app;
}

module.exports = { createApp, documentUrl };
