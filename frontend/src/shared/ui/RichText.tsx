import { Fragment, type ReactNode } from 'react';

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g).filter((p) => p !== '');
  return parts.map((part, i) => {
    const key = `${keyPrefix}-${i}`;
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return (
        <strong key={key} className="font-semibold text-ink">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code key={key} className="rounded bg-ink/[0.06] px-1.5 py-0.5 font-mono text-[0.88em] font-medium text-ink">
          {part.slice(1, -1)}
        </code>
      );
    }
    return <Fragment key={key}>{part}</Fragment>;
  });
}

type Block =
  | { type: 'p'; text: string }
  | { type: 'ul'; items: string[] }
  | { type: 'ol'; items: string[] };

function parseBlocks(content: string): Block[] {
  const lines = content.replace(/\r\n/g, '\n').split('\n');
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const raw = lines[i];
    const line = raw.trim();
    if (!line) {
      i++;
      continue;
    }
    if (/^[-•*]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^[-•*]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-•*]\s+/, ''));
        i++;
      }
      blocks.push({ type: 'ul', items });
      continue;
    }
    if (/^\d+[.、)]\s*/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\d+[.、)]\s*/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+[.、)]\s*/, ''));
        i++;
      }
      blocks.push({ type: 'ol', items });
      continue;
    }
    blocks.push({ type: 'p', text: line.replace(/^#{1,4}\s+/, '') });
    i++;
  }
  return blocks;
}

export function RichText({ content, className = '' }: { content: string; className?: string }) {
  const blocks = parseBlocks(content || '');
  return (
    <div className={`text-[14.5px] leading-[1.88] text-ink-800 ${className}`}>
      {blocks.map((b, bi) => {
        if (b.type === 'ul') {
          return (
            <ul key={bi} className="rt-list my-1.5 space-y-1 first:mt-0 last:mb-0">
              {b.items.map((item, ii) => (
                <li key={ii}>{renderInline(item, `u-${bi}-${ii}`)}</li>
              ))}
            </ul>
          );
        }
        if (b.type === 'ol') {
          return (
            <ol key={bi} className="my-1.5 list-decimal space-y-1 pl-[1.3rem] marker:font-mono marker:text-[12px] marker:text-ink-400 first:mt-0 last:mb-0">
              {b.items.map((item, ii) => (
                <li key={ii} className="pl-0.5">
                  {renderInline(item, `o-${bi}-${ii}`)}
                </li>
              ))}
            </ol>
          );
        }
        return (
          <p key={bi} className="my-1.5 first:mt-0 last:mb-0">
            {renderInline(b.text, `p-${bi}`)}
          </p>
        );
      })}
    </div>
  );
}
