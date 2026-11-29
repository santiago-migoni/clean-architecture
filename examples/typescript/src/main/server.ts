// src/main/server.ts — the entry point: reads the configuration, creates the app, listens and keeps draining the
// outboxes (the retries of events whose delivery failed). Nothing else.
// The only line of the project that touches process.env.
import { loadConfig } from './config';
import { createApp, OUTBOX_RETRY_MS } from './index';

const config = loadConfig(process.env); // a wrong setting stops here, before anything starts
const { app, drain } = createApp({ dbPath: config.dbPath });
void drain(); // events stored before a restart are published now
setInterval(() => void drain(), OUTBOX_RETRY_MS).unref();
app.listen(config.port, () => console.log(`Server running on port ${config.port}`));
