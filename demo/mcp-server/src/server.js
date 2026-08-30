import { createServer as createHttpServer } from 'node:http';

import { createMcpHandler } from '@modelcontextprotocol/server';
import {
  localhostHostValidation,
  localhostOriginValidation,
  toNodeHandler,
} from '@modelcontextprotocol/node';

import { createBusinessMcpServer } from './business-server.js';

function parsePort(rawValue) {
  const port = Number(rawValue);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error(`MCP_DEMO_PORT must be an integer between 1 and 65535, got ${rawValue}`);
  }
  return port;
}

const host = process.env.MCP_DEMO_HOST?.trim() || '127.0.0.1';
if (!['127.0.0.1', 'localhost'].includes(host)) {
  throw new Error('MCP_DEMO_HOST must be 127.0.0.1 or localhost for this local-only demo');
}
const port = parsePort(process.env.MCP_DEMO_PORT?.trim() || '8091');

const reportError = (error) => {
  console.error('[mcp-demo] request failed:', error);
};

// Stateless serving matches the Runtime's current one-session-per-tool-call client model.
const mcpHandler = createMcpHandler(() => createBusinessMcpServer(), {
  legacy: 'stateless',
  onerror: reportError,
});
const handleMcpRequest = toNodeHandler(mcpHandler, { onerror: reportError });

// The demo binds to loopback by default and rejects forged Host/Origin headers.
const validateHost = localhostHostValidation();
const validateOrigin = localhostOriginValidation();

const httpServer = createHttpServer(async (request, response) => {
  const pathname = (request.url || '/').split('?', 1)[0];

  if (pathname === '/healthz') {
    if (request.method !== 'GET') {
      response.writeHead(405, {
        'Content-Type': 'application/json; charset=utf-8',
        Allow: 'GET',
      });
      response.end(JSON.stringify({ error: 'method_not_allowed' }));
      return;
    }

    response.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
    response.end(JSON.stringify({ status: 'ok' }));
    return;
  }

  if (pathname !== '/mcp') {
    response.writeHead(404, { 'Content-Type': 'application/json; charset=utf-8' });
    response.end(JSON.stringify({ error: 'not_found' }));
    return;
  }

  if (!validateHost(request, response) || !validateOrigin(request, response)) {
    return;
  }

  await handleMcpRequest(request, response);
});

httpServer.on('clientError', (error, socket) => {
  console.error('[mcp-demo] invalid HTTP request:', error.message);
  if (socket.writable) {
    socket.end('HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n');
  }
});

httpServer.on('error', (error) => {
  console.error('[mcp-demo] server error:', error);
  process.exitCode = 1;
});

httpServer.listen(port, host, () => {
  console.log(`[mcp-demo] listening on http://${host}:${port}/mcp`);
  console.log(`[mcp-demo] health check: http://${host}:${port}/healthz`);
});

let shuttingDown = false;
async function shutdown(signal) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  console.log(`[mcp-demo] received ${signal}, shutting down`);

  const closeHttpServer = new Promise((resolve) => {
    httpServer.close(resolve);
  });

  await Promise.allSettled([mcpHandler.close(), closeHttpServer]);
}

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    shutdown(signal).catch((error) => {
      console.error('[mcp-demo] graceful shutdown failed:', error);
      process.exitCode = 1;
    });
  });
}
