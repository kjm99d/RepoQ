import React, { useMemo } from "react";
import { ErrorBoundary } from "../../components/ErrorBoundary";
import { parseMarkdown, sanitizeMarkdownHref } from "../../markdown";
import type { MarkdownBlock } from "../../markdown";

export const MarkdownMessage = React.memo(function MarkdownMessage({ text }: { text: string }) {
  return (
    <ErrorBoundary
      fallback={(err, reset) => (
        <div className="markdown-body markdown-error" role="alert">
          <p>이 답변을 표시하는 중 문제가 발생했어요 / Failed to render this answer.</p>
          <p className="error-boundary-message">{err.message}</p>
          <button type="button" onClick={reset}>다시 시도 / Retry</button>
        </div>
      )}
    >
      <MarkdownMessageBody text={text} />
    </ErrorBoundary>
  );
});

function MarkdownMessageBody({ text }: { text: string }) {
  const blocks = useMemo(() => parseMarkdown(text), [text]);
  if (blocks.length === 0) return null;
  return (
    <div className="markdown-body">
      {blocks.map((block, idx) => renderMarkdownBlock(block, idx))}
    </div>
  );
}

function renderMarkdownBlock(block: MarkdownBlock, key: number) {
  if (block.type === "heading") {
    if (block.level <= 1) return <h2 key={key}>{renderInlineMarkdown(block.text)}</h2>;
    if (block.level === 2) return <h3 key={key}>{renderInlineMarkdown(block.text)}</h3>;
    if (block.level === 3) return <h4 key={key}>{renderInlineMarkdown(block.text)}</h4>;
    return <h5 key={key}>{renderInlineMarkdown(block.text)}</h5>;
  }
  if (block.type === "paragraph") {
    return <p key={key}>{renderInlineMarkdown(block.lines.join(" "))}</p>;
  }
  if (block.type === "ul") {
    return <ul key={key}>{block.items.map((item, idx) => <li key={idx}>{renderInlineMarkdown(item)}</li>)}</ul>;
  }
  if (block.type === "ol") {
    return <ol key={key}>{block.items.map((item, idx) => <li key={idx}>{renderInlineMarkdown(item)}</li>)}</ol>;
  }
  if (block.type === "code") {
    return (
      <figure className="code-block" key={key}>
        {block.language && <figcaption>{block.language}</figcaption>}
        <pre><code>{block.text}</code></pre>
      </figure>
    );
  }
  if (block.type === "quote") {
    return <blockquote key={key}>{block.lines.map((line, idx) => <p key={idx}>{renderInlineMarkdown(line)}</p>)}</blockquote>;
  }
  if (block.type === "table") {
    const [head, ...body] = block.rows;
    if (!head) return null;
    return (
      <div className="markdown-table-wrap" key={key}>
        <table>
          <thead><tr>{head.map((cell, idx) => <th key={idx}>{renderInlineMarkdown(cell)}</th>)}</tr></thead>
          <tbody>{body.map((row, rowIdx) => <tr key={rowIdx}>{row.map((cell, idx) => <td key={idx}>{renderInlineMarkdown(cell)}</td>)}</tr>)}</tbody>
        </table>
      </div>
    );
  }
  return <hr key={key} />;
}

function renderInlineMarkdown(text: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|\[[^\]]+\]\([^)]+\))/g;
  let last = 0;
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(text))) {
    if (match.index > last) nodes.push(text.slice(last, match.index));
    const token = match[0];
    const key = nodes.length;
    if (token.startsWith("`")) {
      nodes.push(<code key={key}>{token.slice(1, -1)}</code>);
    } else if (token.startsWith("**")) {
      nodes.push(<strong key={key}>{renderInlineMarkdown(token.slice(2, -2))}</strong>);
    } else {
      const link = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      const href = sanitizeMarkdownHref(link?.[2] || "");
      nodes.push(href ? <a key={key} href={href} target="_blank" rel="noopener noreferrer">{link?.[1]}</a> : <span key={key}>{link?.[1] || token}</span>);
    }
    last = pattern.lastIndex;
  }
  if (last < text.length) nodes.push(text.slice(last));
  return nodes;
}
