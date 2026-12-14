// From apps/web: node --test tests/dateFilters.test.mjs
import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';

process.env.TZ = 'America/New_York';
const vite = await createServer({
  root: fileURLToPath(new URL('..', import.meta.url)),
  configFile: false,
  server: { middlewareMode: true, hmr: false, watch: null },
  optimizeDeps: { noDiscovery: true },
});
const { filterModuleIssues } = await vite.ssrLoadModule('/src/lib/moduleWorkItemsApply.ts');
await vite.close();

beforeEach((t) => {
  // Monday afternoon, with clocks going back on Sunday.
  t.mock.timers.enable({ apis: ['Date'], now: new Date(2024, 9, 28, 15) });
});

const dates = ['2024-10-27', '2024-10-28', '2024-11-03', '2024-11-04', '2024-11-05', null];
function selected(filters, values = dates) {
  const issues = values.map((date) => ({ start_date: date, target_date: date }));
  return filterModuleIssues(issues, filters, []).map((issue) => issue.target_date);
}

test('overdue ends yesterday, and no due date is a separate option', () => {
  assert.deepEqual(selected({ duePresets: ['overdue'] }), ['2024-10-27']);
  assert.deepEqual(selected({ duePresets: ['overdue', 'no_due'] }), ['2024-10-27', null]);
});

test('this week includes Monday through Sunday, not the following Monday', () => {
  assert.deepEqual(selected({ duePresets: ['this_week'] }), ['2024-10-28', '2024-11-03']);
});

test('relative ranges include today and the last calendar day across DST', () => {
  assert.deepEqual(selected({ startDatePresets: ['1_week'] }), [
    '2024-10-28',
    '2024-11-03',
    '2024-11-04',
  ]);
});

test('an evening filter does not leak the next day into the range', (t) => {
  t.mock.timers.setTime(new Date(2024, 9, 28, 22).getTime());
  for (const [preset, last, next] of [
    ['1_week', '2024-11-04', '2024-11-05'],
    ['2_weeks', '2024-11-11', '2024-11-12'],
    ['1_month', '2024-11-27', '2024-11-28'],
    ['2_months', '2024-12-27', '2024-12-28'],
  ]) {
    assert.deepEqual(selected({ startDatePresets: [preset] }, [last, next]), [last], preset);
  }
});

test('date-only and midnight UTC values match the same inclusive custom range', () => {
  const day = '2024-10-28';
  const values = [day, day + 'T00:00:00Z'];
  assert.deepEqual(selected({ dueAfter: day, dueBefore: day }, values), values);
  assert.deepEqual(selected({ startAfter: day, startBefore: day }, values), values);
  assert.deepEqual(selected({ startAfter: day }), dates);
});
