'use strict';

const { createApp } = require('./app');
const { loadConfig } = require('./config');
const { createLogger } = require('./logger');

const config = loadConfig();
const logger = createLogger(config.logLevel);
const app = createApp({
  documentServiceUrl: config.documentServiceUrl,
  upstreamTimeoutMs: config.upstreamTimeoutMs,
  logger,
});

const server = app.listen(config.port, () => {
  logger.info({ port: config.port }, 'document service listening');
});

server.on('error', (error) => {
  logger.fatal({ err: error }, 'server failed to start');
  process.exit(1);
});

let shuttingDown = false;

function shutdown(signal) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  logger.info({ signal }, 'shutting down');

  const forceShutdown = setTimeout(() => {
    logger.error('graceful shutdown timed out');
    server.closeAllConnections();
    process.exit(1);
  }, config.shutdownTimeoutMs);
  forceShutdown.unref();

  server.close((error) => {
    clearTimeout(forceShutdown);

    if (error) {
      logger.error({ err: error }, 'server shutdown failed');
      process.exit(1);
    }

    logger.info('server stopped');
    process.exit(0);
  });
}

process.on('SIGTERM', () => shutdown('SIGTERM'));
process.on('SIGINT', () => shutdown('SIGINT'));
