'use strict';

const pino = require('pino');

function createLogger(level) {
  return pino({
    level,
    base: { service: 'doc-service' },
    timestamp: pino.stdTimeFunctions.isoTime,
  });
}

module.exports = { createLogger };
