import { serveStdio } from '@modelcontextprotocol/server/stdio';

import { createBusinessMcpServer } from './business-server.js';

// MCP stdio reserves stdout for newline-delimited UTF-8 JSON-RPC frames.
// Any diagnostic output must go to stderr.
process.stdout.setDefaultEncoding('utf8');

const reportError = (error) => {
  console.error('[mcp-demo-stdio] request failed:', error);
};

const handle = serveStdio(() => createBusinessMcpServer(), {
  legacy: 'serve',
  onerror: reportError,
});

console.error('[mcp-demo-stdio] ready; stdout is reserved for MCP protocol data');

let shuttingDown = false;
async function shutdown(signal) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  console.error(`[mcp-demo-stdio] received ${signal}, shutting down`);
  await handle.close();
}

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    shutdown(signal).catch((error) => {
      console.error('[mcp-demo-stdio] graceful shutdown failed:', error);
      process.exitCode = 1;
    });
  });
}
