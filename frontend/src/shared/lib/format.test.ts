import { describe, expect, it } from 'vitest';
import { clampText, dayLabel, fixed, formatMinutes, initials, pct, shortId } from './format';

describe('format helpers', () => {
  it('clamps text by unicode code points', () => {
    expect(clampText('abcdef', 3)).toBe('abc…');
    expect(clampText('abc', 3)).toBe('abc');
    expect(clampText('😀😀', 1)).toBe('😀…');
  });

  it('derives avatar initials', () => {
    expect(initials('王小明')).toBe('小明');
    expect(initials('Ada Lovelace')).toBe('AL');
    expect(initials('  ')).toBe('?');
  });

  it('formats percentage, fixed numbers and durations', () => {
    expect(pct(0.1234, 1)).toBe('12.3%');
    expect(pct(Number.NaN)).toBe('—');
    expect(fixed(1.234, 2)).toBe('1.23');
    expect(fixed(Number.POSITIVE_INFINITY)).toBe('—');
    expect(formatMinutes(0.5)).toBe('不到 1 分钟');
    expect(formatMinutes(30)).toBe('30 分钟');
    expect(formatMinutes(60)).toBe('1 小时');
    expect(formatMinutes(125)).toBe('2 小时 5 分钟');
  });

  it('shortens ids and labels day buckets', () => {
    expect(shortId('123e4567-e89b-12d3')).toBe('123E4567');
    expect(shortId(null)).toBe('—');
    expect(dayLabel('2026-12-17', 0, 1)).toBe('今天');
    expect(dayLabel('2026-12-17', 0, 2)).toBe('12/17');
  });
});
