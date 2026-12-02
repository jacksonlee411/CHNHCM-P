import { defineConfig } from '@playwright/test';
import { localConnection } from '../../../../scripts/local-runtime.mjs';

export default defineConfig({
  testDir: '.',
  testMatch: ['fixed-handoff.spec.ts', 'fixed-layout.spec.ts'],
  workers: 1,
  timeout: 480000,
  outputDir: '../../../../.local/226/fixed-browser',
  use: {
    baseURL: localConnection().webOrigin,
    viewport: { width: 1440, height: 900 },
    actionTimeout: 15000,
    trace: 'off',
    screenshot: 'off',
  },
});
