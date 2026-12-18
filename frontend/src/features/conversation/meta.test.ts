import { describe, expect, it } from 'vitest';
import { categoryLabel, configureProfile, handoffReasonLabel, intentLabel, statusLabel } from './meta';

describe('conversation meta labels', () => {
  it('resolves known labels and keeps unknown values visible', () => {
    expect(intentLabel('question')).toBe('信息咨询');
    expect(intentLabel('custom')).toBe('custom');
    expect(intentLabel(null)).toBe('未识别');
    expect(statusLabel('handoff_pending')).toBe('等待人工接入');
    expect(statusLabel(undefined)).toBe('—');
    expect(handoffReasonLabel('out_of_scope')).toBe('超出知识库范围');
    expect(handoffReasonLabel(undefined)).toBe('人工转接');
    expect(categoryLabel('general')).toBe('综合知识');
    expect(categoryLabel(undefined)).toBe('综合知识');
  });

  it('applies a custom configured profile', () => {
    configureProfile({
      brand_name: 'Acme',
      assistant_name: 'Acme 助手',
      service_scope: '通用',
      welcome_message: '您好',
      placeholder: '请输入',
      quick_questions: ['如何报修？'],
      intents: [
        { key: 'repair', label: '报修', description: '设施报修' },
        { key: 'other', label: '其他', description: '' },
      ],
      categories: [
        { key: 'building', label: '物业知识', description: '' },
        { key: 'general', label: '综合知识', description: '' },
      ],
    });
    expect(intentLabel('repair')).toBe('报修');
    expect(categoryLabel('building')).toBe('物业知识');
  });
});
