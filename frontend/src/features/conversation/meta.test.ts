import { describe, expect, it } from 'vitest';
import { categoryLabel, handoffReasonLabel, intentLabel, statusLabel } from './meta';

describe('conversation meta labels', () => {
  it('resolves known labels and keeps unknown values visible', () => {
    expect(intentLabel('refund')).toBe('退款申请');
    expect(intentLabel('custom')).toBe('custom');
    expect(intentLabel(null)).toBe('未识别');
    expect(statusLabel('handoff_pending')).toBe('等待人工接入');
    expect(statusLabel(undefined)).toBe('—');
    expect(handoffReasonLabel('out_of_scope')).toBe('超出知识库范围');
    expect(handoffReasonLabel(undefined)).toBe('人工转接');
    expect(categoryLabel('general')).toBe('通用规则');
    expect(categoryLabel(undefined)).toBe('通用规则');
  });
});
