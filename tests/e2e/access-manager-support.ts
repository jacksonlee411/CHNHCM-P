import { execFileSync } from 'node:child_process';
import { expect, type Page } from './fixtures';
import { localConnection } from '../../scripts/local-runtime.mjs';

export const loginName = 't04-security';
export const devPassword = 'admin1234567';
export function requireTemporaryProfile() {
  const conn = localConnection();
  const profiles = JSON.parse(
    execFileSync('python3', ['scripts/local-bu.py', 'list'], {
      encoding: 'utf8',
    }),
  );
  if (
    !profiles.some(
      (p: { project: string; temporary: boolean }) =>
        p.project === conn.project && p.temporary === true,
    )
  )
    throw new Error('管理走查需要自有临时实例');
}
export function bootstrap() {
  requireTemporaryProfile();
  execFileSync('python3', ['scripts/local-bu.py', 'access-admin'], {
    input: JSON.stringify({
      operation: 'bootstrap',
      operator: '浏览器验收运维',
      reason: '自有隔离环境首次引导',
      requestId: '02700000-0000-4000-8000-000000000004',
      login: loginName,
      password: devPassword,
      maxProxyDays: 7,
    }),
    stdio: ['pipe', 'pipe', 'pipe'],
  });
}
export async function login(page: Page, user: string) {
  await page.goto('/');
  await page.getByLabel('登录名').fill(user);
  await page.getByLabel('密码').fill(devPassword);
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await expect(
    page.getByRole('button', { name: '退出', exact: true }),
  ).toBeVisible();
}
