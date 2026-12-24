import { Fragment, type ReactNode } from 'react';
import { api } from '../api/client';

interface MarkdownPreviewProps {
  content: string;
}

function isSafeHttpUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw.trim());
    return (
      (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
      !parsed.username &&
      !parsed.password &&
      Boolean(parsed.hostname)
    );
  } catch {
    return false;
  }
}

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  // Matches: inline code, markdown link, bold, italic, strikethrough.
  const pattern = /(`[^`]+`)|(\[([^\]]+)\]\(([^)\s]+)\))|(\*\*([^*]+)\*\*)|(__([^_]+)__)|(~~([^~]+)~~)|(\*([^*]+)\*)/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let idx = 0;

  while ((match = pattern.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }

    const k = `${keyPrefix}-${idx++}`;
    if (match[1]) {
      nodes.push(<code key={k}>{match[1].slice(1, -1)}</code>);
    } else if (match[2]) {
      const label = match[3];
      const href = match[4];
      if (isSafeHttpUrl(href)) {
        nodes.push(
          <a
            key={k}
            href={href}
            onClick={(e) => {
              e.preventDefault();
              void api.openDocURL(href);
            }}
            rel="noopener noreferrer"
          >
            {label}
          </a>,
        );
      } else {
        nodes.push(<span key={k}>{label}</span>);
      }
    } else if (match[5] || match[7]) {
      nodes.push(<strong key={k}>{match[6] ?? match[8]}</strong>);
    } else if (match[9]) {
      nodes.push(<del key={k}>{match[10]}</del>);
    } else if (match[11]) {
      nodes.push(<em key={k}>{match[12]}</em>);
    }

    lastIndex = pattern.lastIndex;
  }

  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }
  return nodes;
}

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  return trimmed.split('|').map((cell) => cell.trim());
}

function isTableSeparator(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed.includes('|') && !trimmed.includes('-')) return false;
  const cells = splitTableRow(trimmed);
  return cells.length > 0 && cells.every((c) => /^:?-{3,}:?$/.test(c));
}

export function MarkdownPreview({ content }: MarkdownPreviewProps) {
  const lines = content.replace(/\r\n/g, '\n').split('\n');
  const blocks: ReactNode[] = [];
  let i = 0;
  let blockKey = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (trimmed === '') {
      i += 1;
      continue;
    }

    // Fenced code block
    if (trimmed.startsWith('```')) {
      const lang = trimmed.slice(3).trim();
      const codeLines: string[] = [];
      i += 1;
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i]);
        i += 1;
      }
      i += 1; // skip closing fence
      blocks.push(
        <pre key={`b-${blockKey++}`} data-lang={lang || undefined}>
          <code>{codeLines.join('\n')}</code>
        </pre>,
      );
      continue;
    }

    // Horizontal rule
    if (/^(---|\*\*\*|___)$/.test(trimmed)) {
      blocks.push(<hr key={`b-${blockKey++}`} />);
      i += 1;
      continue;
    }

    // Heading
    const headingMatch = /^(#{1,6})\s+(.+)$/.exec(trimmed);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const children = renderInline(headingMatch[2], `h-${blockKey}`);
      if (level === 1) blocks.push(<h1 key={`b-${blockKey++}`}>{children}</h1>);
      else if (level === 2) blocks.push(<h2 key={`b-${blockKey++}`}>{children}</h2>);
      else if (level === 3) blocks.push(<h3 key={`b-${blockKey++}`}>{children}</h3>);
      else blocks.push(<h4 key={`b-${blockKey++}`}>{children}</h4>);
      i += 1;
      continue;
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ''));
        i += 1;
      }
      blocks.push(
        <blockquote key={`b-${blockKey++}`}>
          {quoteLines.map((ql, qi) => (
            <Fragment key={qi}>
              {renderInline(ql, `q-${blockKey}-${qi}`)}
              {qi < quoteLines.length - 1 && <br />}
            </Fragment>
          ))}
        </blockquote>,
      );
      continue;
    }

    // Table
    if (line.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const headers = splitTableRow(line);
      i += 2;
      const bodyRows: string[][] = [];
      while (i < lines.length && lines[i].trim() !== '' && lines[i].includes('|')) {
        bodyRows.push(splitTableRow(lines[i]));
        i += 1;
      }
      const k = blockKey++;
      blocks.push(
        <table key={`b-${k}`}>
          <thead>
            <tr>
              {headers.map((h, hi) => (
                <th key={hi}>{renderInline(h, `th-${k}-${hi}`)}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {bodyRows.map((row, ri) => (
              <tr key={ri}>
                {headers.map((_, ci) => (
                  <td key={ci}>{renderInline(row[ci] ?? '', `td-${k}-${ri}-${ci}`)}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>,
      );
      continue;
    }

    // Unordered / task list
    if (/^[-*+]\s+/.test(trimmed)) {
      const items: ReactNode[] = [];
      const k = blockKey++;
      let li = 0;
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        const rawItem = lines[i].trim().replace(/^[-*+]\s+/, '');
        const taskMatch = /^\[([ xX])\]\s+(.*)$/.exec(rawItem);
        if (taskMatch) {
          const checked = taskMatch[1].toLowerCase() === 'x';
          items.push(
            <li key={li++} className="flex items-start gap-2 list-none -ml-4">
              <input type="checkbox" checked={checked} readOnly className="mt-1 accent-[var(--accent-primary)]" />
              <span>{renderInline(taskMatch[2], `ul-${k}-${li}`)}</span>
            </li>,
          );
        } else {
          items.push(<li key={li++}>{renderInline(rawItem, `ul-${k}-${li}`)}</li>);
        }
        i += 1;
      }
      blocks.push(<ul key={`b-${k}`}>{items}</ul>);
      continue;
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const items: ReactNode[] = [];
      const k = blockKey++;
      let li = 0;
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        const rawItem = lines[i].trim().replace(/^\d+\.\s+/, '');
        items.push(<li key={li++}>{renderInline(rawItem, `ol-${k}-${li}`)}</li>);
        i += 1;
      }
      blocks.push(<ol key={`b-${k}`}>{items}</ol>);
      continue;
    }

    // Paragraph (join consecutive plain lines)
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].trim().startsWith('```') &&
      !lines[i].trim().startsWith('>') &&
      !/^#{1,6}\s+/.test(lines[i].trim()) &&
      !/^(---|\*\*\*|___)$/.test(lines[i].trim()) &&
      !/^[-*+]\s+/.test(lines[i].trim()) &&
      !/^\d+\.\s+/.test(lines[i].trim())
    ) {
      paraLines.push(lines[i]);
      i += 1;
    }
    const k = blockKey++;
    blocks.push(
      <p key={`b-${k}`}>
        {paraLines.map((pl, pi) => (
          <Fragment key={pi}>
            {renderInline(pl, `p-${k}-${pi}`)}
            {pi < paraLines.length - 1 && <br />}
          </Fragment>
        ))}
      </p>,
    );
  }

  if (blocks.length === 0) {
    return <p className="text-[12px] text-text-muted italic">Documento vazio. Escreva em Markdown para visualizar aqui.</p>;
  }

  return <div className="md-prose">{blocks}</div>;
}
