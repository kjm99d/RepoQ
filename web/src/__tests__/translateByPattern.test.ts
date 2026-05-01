import { describe, expect, it } from "vitest";
import { translateByPattern } from "../i18n/translateByPattern";

describe("translateByPattern", () => {
  it("translates count suffix '5개'", () => {
    expect(translateByPattern("5개", "en")).toBe("5 items");
    expect(translateByPattern("5개", "ja")).toBe("5件");
  });

  it("uses singular form for count=1 '1개'", () => {
    expect(translateByPattern("1개", "en")).toBe("1 item");
    expect(translateByPattern("1개", "ja")).toBe("1件");
  });

  it("translates '12명' -> users / 名", () => {
    expect(translateByPattern("12명", "en")).toBe("12 users");
    expect(translateByPattern("12명", "ja")).toBe("12名");
  });

  it("uses singular form for count=1 '1명'", () => {
    expect(translateByPattern("1명", "en")).toBe("1 user");
    expect(translateByPattern("1명", "ja")).toBe("1名");
  });

  it("translates branch-allowed range pattern", () => {
    expect(translateByPattern("3개 브랜치 허용", "en")).toBe("3 branches allowed");
    expect(translateByPattern("3개 브랜치 허용", "ja")).toBe("3個のブランチを許可");
  });

  it("uses singular form for 1개 브랜치 허용", () => {
    expect(translateByPattern("1개 브랜치 허용", "en")).toBe("1 branch allowed");
    expect(translateByPattern("1개 브랜치 허용", "ja")).toBe("1個のブランチを許可");
  });

  it("translates RepoQ-enabled repositories with provider", () => {
    expect(translateByPattern("Azure · RepoQ 사용 저장소 4/9개", "en"))
      .toBe("Azure · RepoQ-enabled repositories 4/9");
    expect(translateByPattern("Azure · RepoQ 사용 저장소 4/9개", "ja"))
      .toBe("Azure・RepoQ 使用リポジトリ 4/9");
  });

  it("translates org collapse/expand", () => {
    expect(translateByPattern("Marketing 접기", "en")).toBe("Marketing collapse");
    expect(translateByPattern("Marketing 펼치기", "ja")).toBe("Marketing 展開");
  });

  it("translates page summary with totals", () => {
    expect(translateByPattern("12건 검색됨 · 1 / 3 페이지 · 페이지당 50건", "en"))
      .toBe("12 found · 1 / 3 pages · 50 per page");
  });

  it("falls through global count substitution inside compound text", () => {
    expect(translateByPattern("좋아요 4 · 개선 필요 1", "en")).toBe("Helpful 4 · Needs improvement 1");
    expect(translateByPattern("좋아요 4 · 개선 필요 1", "ja")).toBe("よかった 4・改善が必要 1");
  });

  it("returns input unchanged when no pattern matches", () => {
    expect(translateByPattern("foo bar", "en")).toBe("foo bar");
  });
});
