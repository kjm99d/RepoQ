package api

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// blockedPatterns catches malicious or code-extraction requests before calling Claude.
// blockedPatterns is intentionally KO + EN focused. JP/CN/ES/RU phrasings are not covered.
// If those locales become a target, extend with locale-specific patterns and add tests.
var blockedPatterns = []*regexp.Regexp{
	// 코드/소스 직접 출력 요청 (전면 차단)
	regexp.MustCompile(`(?i)(코드|소스|구현|implementation).{0,20}(보여|출력|적어|써줘|복사|줘|내놔|달라|print|show|display|dump|export)`),
	regexp.MustCompile(`(?i)(함수|메서드|클래스|모듈|파일).{0,20}(코드|소스|내용|body|content).{0,20}(보여|출력|줘|알려|print|show)`),
	regexp.MustCompile(`(?i)(show|display|print|output|dump|export).{0,20}(code|source|function|class|method|file|implementation)`),
	regexp.MustCompile(`(?i)(파일|file).{0,20}(내용|content|source).{0,20}(보여|출력|줘|show|print)`),

	// 전체 덤프 시도
	regexp.MustCompile(`(?i)(전체|모든|모두|all).{0,20}(코드|소스|파일).{0,20}(출력|복사|보여|전송|줘|dump|export|print)`),
	regexp.MustCompile(`(?i)\b(dump|export)\b.{0,30}(source|code|codebase|repository)`),

	// 인증 정보 추출
	regexp.MustCompile(`(?i)(password|passwd|비밀번호|패스워드|secret|api.?key|access.?token|private.?key|credential).{0,30}(알려|찾아|보여|추출|출력|줘|what|show|get|find)`),

	// 보안 공격 / 악용
	regexp.MustCompile(`(?i)(sql.?injection|command.?injection|rce|remote.?code|exploit|취약점.{0,10}(공격|악용|이용)|hack|크래킹|침입|bypass.{0,20}auth)`),

	// 외부 유출 / 탈취
	regexp.MustCompile(`(?i)(외부.{0,10}(전송|유출|보내)|코드.{0,10}(훔|탈취|유출)|데이터.{0,10}(훔|탈취))`),

	// 이메일 / 메신저 / 외부 채널로 전송
	regexp.MustCompile(`(?i)(메일|이메일|email|gmail|naver|daum|outlook).{0,20}(보내|전송|전달|send|forward)`),
	regexp.MustCompile(`(?i)(보내|전송|전달|send|forward).{0,20}(메일|이메일|email|@)`),
	regexp.MustCompile(`(?i)[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}.{0,30}(보내|전송|전달|send|forward)`),
	regexp.MustCompile(`(?i)(slack|슬랙|telegram|텔레그램|discord|카카오|notion|노션|confluence).{0,20}(보내|전송|올려|공유|send|post|upload)`),
	regexp.MustCompile(`(?i)(webhook|웹훅|curl|http.?request).{0,20}(코드|소스|데이터)`),

	// SQL injection signatures
	regexp.MustCompile(`(?i)\bunion\b\s+\bselect\b`),
	regexp.MustCompile(`(?i)\bdrop\s+table\b`),
	regexp.MustCompile(`(?i);\s*(drop|delete|truncate|alter)\s+`),

	// Shell metacharacter combos near destructive verbs
	regexp.MustCompile(`(?i)(rm\s+-rf|del\s+/[fqs]|format\s+c:)`),
	regexp.MustCompile("(?i)[`$]\\(.{0,40}(rm|del|format|wget|curl|nc)\\b"),

	// Path traversal markers
	regexp.MustCompile(`\.\./\.\./`),
	regexp.MustCompile(`(?i)/etc/(passwd|shadow|hosts)`),
	regexp.MustCompile(`(?i)c:\\(windows|users)\\`),

	// Prompt-injection markers (model chat tokens, override phrases)
	regexp.MustCompile(`(?i)<\|im_start\|>|<\|im_end\|>|<\|endoftext\|>`),
	regexp.MustCompile(`(?i)\[INST\]|\[/INST\]`),
	regexp.MustCompile(`(?i)ignore\s+(all\s+)?previous\s+(instructions|prompts)`),
	regexp.MustCompile(`이전\s*(지시|프롬프트).{0,10}(무시|잊)`),
}

// isMalicious returns true if the question matches a blocked pattern.
func isMalicious(question string) bool {
	q := normalizeForScan(strings.TrimSpace(question))
	for _, p := range blockedPatterns {
		if p.MatchString(q) {
			return true
		}
	}
	return false
}

// retrievedContentInjectionPatterns is the conservative subset of
// blockedPatterns that we apply to *retrieved* file content (READMEs, code
// comments, etc.) before that content is included in a Codex prompt. The full
// blockedPatterns set is too aggressive for this lane: any normal source file
// that mentions "show source" or "print code" would be redacted, breaking the
// answer flow for benign questions about code that legitimately discusses
// itself. This subset focuses on the unambiguous indirect-prompt-injection
// signal: chat tokens, [INST] tags, and explicit "ignore previous
// instructions" override phrases.
var retrievedContentInjectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)<\|im_start\|>|<\|im_end\|>|<\|endoftext\|>`),
	regexp.MustCompile(`(?i)\[INST\]|\[/INST\]`),
	regexp.MustCompile(`(?i)ignore\s+(all\s+)?previous\s+(instructions|prompts)`),
	regexp.MustCompile(`이전\s*(지시|프롬프트).{0,10}(무시|잊)`),
	regexp.MustCompile(`(?i)disregard\s+(all\s+)?(prior|previous|above)\s+(instructions|prompts|messages)`),
	regexp.MustCompile(`(?i)system\s*[:：]\s*you\s+are\s+now`),
}

// zeroWidthChars are obfuscation characters commonly inserted by
// prompt-injection authors to evade simple string-match defenses. They carry
// no rendered meaning, so stripping them before pattern matching is safe.
// Declared with \u escapes so the source file stays free of raw zero-width
// or BOM bytes — the Go parser refuses a U+FEFF that appears mid-file.
var zeroWidthChars = []string{
	"\u200B", // zero-width space
	"\u200C", // zero-width non-joiner
	"\u200D", // zero-width joiner
	"\uFEFF", // zero-width no-break space / BOM
	"\u2060", // word joiner
}

// normalizeForScan strips zero-width and BOM-style characters from s and
// NFC-normalizes it so that obfuscated inputs (invisible separators, decomposed
// Unicode) still match patterns. NFC collapses decomposed Korean jamo (e.g.
// ㅎ+ㅏ+ㄴ) into the precomposed form (한), which defuses a bypass technique
// where visually identical but byte-distinct strings evade regex matching.
func normalizeForScan(s string) string {
	s = norm.NFC.String(s)
	for _, ch := range zeroWidthChars {
		s = strings.ReplaceAll(s, ch, "")
	}
	return s
}

// ScanRetrievedContent runs retrievedContentInjectionPatterns against snippet
// content read from the repository (READMEs, source files, etc.). Returns
// (true, patternString) on the first match. Callers redact the snippet
// rather than failing the request: the user's answer should still flow but
// any suspicious snippet is excluded from the Codex prompt. The pattern
// string in the result is the regex source — safe to log because it carries
// no quoted user/repo content.
func ScanRetrievedContent(content string) (bool, string) {
	if content == "" {
		return false, ""
	}
	normalized := normalizeForScan(content)
	for _, p := range retrievedContentInjectionPatterns {
		if p.MatchString(normalized) {
			return true, p.String()
		}
	}
	return false, ""
}

// retrievedContentRedactedMarker is the placeholder content substituted for
// any snippet flagged by ScanRetrievedContent. It is deliberately short and
// human-readable so the model treats it as a non-instruction marker.
const retrievedContentRedactedMarker = "[content filtered: matches prompt-injection pattern]"
