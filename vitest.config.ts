import { defineConfig } from 'vitest/config';
import { kimiCodeProjects } from './apps/kimi-code/vitest.projects';

export default defineConfig({
  test: {
    projects: [
      'packages/*',
      ...kimiCodeProjects,
    ],
    coverage: {
      provider: 'v8',
      include: [
        'packages/*/src/**/*.ts',
        'apps/*/src/**/*.ts',
      ],
      exclude: ['**/*.test.ts', '**/*.spec.ts', '**/dist/**'],
      reporter: ['text', 'html'],
    },
  },
});
