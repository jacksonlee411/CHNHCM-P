import { defineConfig } from '@playwright/test';
import { localConnection } from '../../../../scripts/local-runtime.mjs';

process.env.PLAYWRIGHT_NO_COPY_PROMPT = '1';

export default defineConfig({
  globalSetup: '../../../../tests/e2e/runtime-setup.ts',
  projects: [
    { name: 'enterprise', testDir: '../../../../tests/e2e', testMatch: 'enterprise304.spec.ts' },
    { name: 'history', testDir: '.', testMatch: 'history.spec.ts', dependencies: ['enterprise'] },
  ],
  workers: 1,
  timeout: 180000,
  outputDir: '../../../../.local/513-payroll-history',
  use: {
    baseURL: localConnection().webOrigin,
    viewport: { width: 1440, height: 900 },
    actionTimeout: 15000,
    trace: 'off',
    screenshot: 'off',
  },
});
