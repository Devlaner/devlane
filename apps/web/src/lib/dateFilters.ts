import type { IssueApiResponse } from '../api/types';
import type { WorkspaceViewFilters } from '../types/workspaceViewFilters';
import { parseISODateForDisplay } from './dateOnly';

const presetDays: Record<string, number> = {
  '1_week': 7,
  '2_weeks': 14,
  '1_month': 30,
  '2_months': 60,
};

/** Inclusive calendar ranges. API dates may also arrive as midnight-UTC timestamps. */
export function createDateRangeFilter(
  presets: readonly string[],
  after: string | null,
  before: string | null,
  now: Date,
) {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const ranges: [Date, Date][] = [];
  for (const preset of presets) {
    if (preset === 'custom') {
      const start = parseISODateForDisplay(after);
      const end = parseISODateForDisplay(before);
      if (start && end) ranges.push([start, end]);
    } else {
      const days = presetDays[preset];
      if (!days) continue;
      // A local day need not be 24 hours when clocks change.
      const end = new Date(today);
      end.setDate(end.getDate() + days);
      ranges.push([today, end]);
    }
  }
  return (value: string | null | undefined) => {
    const date = parseISODateForDisplay(value);
    return date !== null && ranges.some(([start, end]) => date >= start && date <= end);
  };
}

export function filterIssuesByViewDates(issues: IssueApiResponse[], f: WorkspaceViewFilters) {
  const now = new Date();
  // Wait for both custom bounds before applying the filter.
  if (
    f.startDate.length &&
    !(f.startDate.includes('custom') && (!f.startAfter || !f.startBefore))
  ) {
    const matches = createDateRangeFilter(f.startDate, f.startAfter, f.startBefore, now);
    issues = issues.filter((issue) => matches(issue.start_date));
  }
  if (f.dueDate.length && !(f.dueDate.includes('custom') && (!f.dueAfter || !f.dueBefore))) {
    const matches = createDateRangeFilter(f.dueDate, f.dueAfter, f.dueBefore, now);
    issues = issues.filter((issue) => matches(issue.target_date));
  }
  return issues;
}
