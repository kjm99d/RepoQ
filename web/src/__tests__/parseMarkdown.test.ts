import { describe, expect, it } from "vitest";
import { parseMarkdown, sanitizeMarkdownHref } from "../markdown";

describe("parseMarkdown", () => {
  it("parses heading + bullets + code fence", () => {
    const md = [
      "# Title",
      "",
      "- one",
      "- two",
      "",
      "```ts",
      "const x = 1;",
      "```",
    ].join("\n");
    const blocks = parseMarkdown(md);
    expect(blocks).toHaveLength(3);
    expect(blocks[0]).toEqual({ type: "heading", level: 1, text: "Title" });
    expect(blocks[1]).toEqual({ type: "ul", items: ["one", "two"] });
    expect(blocks[2]).toEqual({ type: "code", language: "ts", text: "const x = 1;" });
  });

  it("parses heading levels 1-4", () => {
    const blocks = parseMarkdown("# H1\n\n## H2\n\n### H3\n\n#### H4");
    expect(blocks).toEqual([
      { type: "heading", level: 1, text: "H1" },
      { type: "heading", level: 2, text: "H2" },
      { type: "heading", level: 3, text: "H3" },
      { type: "heading", level: 4, text: "H4" },
    ]);
  });

  it("parses ordered lists with both '.' and ')' separators", () => {
    const dotForm = parseMarkdown("1. first\n2. second");
    expect(dotForm).toEqual([{ type: "ol", items: ["first", "second"] }]);
    const parenForm = parseMarkdown("1) alpha\n2) beta");
    expect(parenForm).toEqual([{ type: "ol", items: ["alpha", "beta"] }]);
  });

  it("preserves code fence body verbatim", () => {
    const blocks = parseMarkdown("```python\ndef f():\n    return 1\n```");
    expect(blocks).toEqual([
      { type: "code", language: "python", text: "def f():\n    return 1" },
    ]);
  });

  it("parses fence with no language", () => {
    const blocks = parseMarkdown("```\nplain\n```");
    expect(blocks).toEqual([{ type: "code", language: "", text: "plain" }]);
  });

  it("emits paragraph blocks containing inline code, bold, and link markers", () => {
    const blocks = parseMarkdown("see `value` and **bold** and [name](https://example.com) here");
    expect(blocks).toHaveLength(1);
    const block = blocks[0];
    expect(block?.type).toBe("paragraph");
    if (block?.type !== "paragraph") return;
    expect(block.lines.join(" ")).toContain("`value`");
    expect(block.lines.join(" ")).toContain("**bold**");
    expect(block.lines.join(" ")).toContain("[name](https://example.com)");
  });

  it("parses citation marker text inside paragraphs", () => {
    const blocks = parseMarkdown("Answer text [1] continues here.");
    expect(blocks).toHaveLength(1);
    expect(blocks[0]?.type).toBe("paragraph");
    if (blocks[0]?.type === "paragraph") {
      expect(blocks[0].lines[0]).toBe("Answer text [1] continues here.");
    }
  });

  it("parses tables and quote blocks", () => {
    const md = [
      "| A | B |",
      "|---|---|",
      "| 1 | 2 |",
      "",
      "> note",
    ].join("\n");
    const blocks = parseMarkdown(md);
    expect(blocks).toEqual([
      { type: "table", rows: [["A", "B"], ["1", "2"]] },
      { type: "quote", lines: ["note"] },
    ]);
  });

  it("parses horizontal rules", () => {
    const blocks = parseMarkdown("before\n\n---\n\nafter");
    expect(blocks.map(b => b.type)).toEqual(["paragraph", "hr", "paragraph"]);
  });

  it("handles empty input as empty block list", () => {
    expect(parseMarkdown("")).toEqual([]);
    expect(parseMarkdown("\n\n   \n")).toEqual([]);
  });

  it("sanitizeMarkdownHref allows http/https/mailto and rejects other schemes", () => {
    expect(sanitizeMarkdownHref("https://example.com")).toBe("https://example.com");
    expect(sanitizeMarkdownHref("http://example.com")).toBe("http://example.com");
    expect(sanitizeMarkdownHref("mailto:a@b.c")).toBe("mailto:a@b.c");
    expect(sanitizeMarkdownHref("javascript:alert(1)")).toBe("");
    expect(sanitizeMarkdownHref(" ftp://x ")).toBe("");
  });
});
