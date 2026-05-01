# RepoQ Answer Desk

> Language: [English](./README.md) | **한국어** | [日本語](./README.ja.md)

<p align="center">
  <strong>사내 코드베이스를 연결하고, 팀별 권한 안에서 근거 있는 답변을 생성하는 Repository Q&A 콘솔</strong>
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=20232A">
  <img alt="Vite" src="https://img.shields.io/badge/Vite-7-646CFF?logo=vite&logoColor=white">
  <img alt="SQLite" src="https://img.shields.io/badge/SQLite-pure--Go-003B57?logo=sqlite&logoColor=white">
  <img alt="Single binary" src="https://img.shields.io/badge/deploy-single%20binary-success">
  <img alt="i18n" src="https://img.shields.io/badge/i18n-ko%20%7C%20en%20%7C%20ja-blue">
</p>

RepoQ는 Azure DevOps 또는 GitHub 저장소를 동기화한 뒤, 사용자가 프로젝트/브랜치 범위를 선택해 코드베이스에 질문할 수 있게 해주는 사내 Q&A 도구입니다. 백엔드는 Go 단일 서버, 프론트엔드는 React/Vite이며, 운영 배포 시 React 빌드 결과물(`web/dist`)을 Go 바이너리에 embed 해서 단일 실행 파일로 배포할 수 있습니다.

> 한 줄 요약: **CS/TS/개발/운영 조직이 “어느 브랜치 기준으로, 어떤 코드 근거로, 왜 그런 답변이 나왔는지”를 추적 가능한 형태로 묻고 답하는 도구**입니다.

<p align="center">
  <img alt="RepoQ 가이드 투어 — 로그인, Q&A 빈 상태, 대시보드, 관리자 탭" src="./docs/repoq-tour.gif" width="780">
</p>

---

## 목차

- [왜 RepoQ인가](#왜-repoq인가)
- [사용 용도](#사용-용도)
- [핵심 기능](#핵심-기능)
- [동작 구조](#동작-구조)
- [프로젝트 구조](#프로젝트-구조)
- [요구사항](#요구사항)
- [빠른 시작](#빠른-시작)
- [초기 설정 흐름](#초기-설정-흐름)
- [주요 개념](#주요-개념)
- [로컬 개발](#로컬-개발)
- [설정값](#설정값)
- [빌드와 배포](#빌드와-배포)
- [Docker](#docker)
- [운영 체크리스트](#운영-체크리스트)
- [API](#api)
- [프론트엔드/i18n 개발](#프론트엔드i18n-개발)
- [테스트/검증](#테스트검증)
- [트러블슈팅](#트러블슈팅)
- [보안 주의사항](#보안-주의사항)
- [관련 문서](#관련-문서)

---

## 왜 RepoQ인가

일반 챗봇에 “우리 코드에서 이거 어떻게 돼?”라고 묻는 방식은 빠르지만, 운영 환경에서는 아래 문제가 생깁니다.

| 문제 | RepoQ의 방식 |
|---|---|
| 어떤 저장소/브랜치를 기준으로 답했는지 불명확함 | 사용자가 프로젝트와 질문 기준 브랜치를 명시적으로 선택 |
| 권한 없는 사용자가 내부 저장소 구조를 볼 수 있음 | 팀별 질문 가능 저장소/브랜치를 운영자가 지정 |
| 답변 근거가 없어서 CS/TS 응대에 쓰기 어려움 | 파일 경로, 라인 범위, 스니펫 출처를 함께 저장 |
| 토큰과 코드가 LLM 실행 환경에 과도하게 노출됨 | PAT/Token은 서버 저장소에서 관리하고 Codex 실행 env에서 제거 |
| 질문 품질을 개선하기 어려움 | 질문 이력, 실패, 피드백, 만족도 대시보드 제공 |

RepoQ는 “회사 코드 전체를 아무나 검색하는 챗봇”이 아니라, **운영자가 승인한 범위 안에서 코드 근거를 찾아 답변하는 내부 지식/지원 콘솔**을 목표로 합니다.

---

## 사용 용도

### 1. CS/TS 고객 응대 보조

고객 문의가 들어왔을 때 담당자가 제품 브랜치 기준으로 질문합니다.

예시 질문:

- “release/3.1 브랜치에서 로그인 실패 시 어떤 에러 메시지를 반환해?”
- “결제 취소 요청이 들어오면 어떤 상태값으로 바뀌는지 설명해줘.”
- “이 옵션이 비활성화되는 조건을 고객에게 설명할 수 있게 정리해줘.”

활용 포인트:

- 답변만 보는 것이 아니라 관련 파일/라인 근거를 확인할 수 있습니다.
- 팀별 답변 지침을 넣어 고객에게 전달 가능한 톤을 유지할 수 있습니다.
- Q&A 결과에 만족/개선 필요 피드백을 남겨 운영 품질을 추적할 수 있습니다.

### 2. 릴리즈/브랜치 기준 기능 확인

같은 기능이라도 `main`, `develop`, `release/*`, `hotfix/*` 브랜치마다 구현이 다를 수 있습니다. RepoQ는 질문할 때 기준 브랜치를 선택하게 하므로 “현재 배포 예정 브랜치 기준”의 답변을 얻는 데 적합합니다.

예시 질문:

- “release/4.0에서 신규 인증 플로우가 켜지는 조건 알려줘.”
- “hotfix 브랜치에 특정 예외처리가 들어갔는지 확인해줘.”
- “이 설정값의 기본값이 어느 파일에서 정의되는지 찾아줘.”

### 3. 신규 팀원 온보딩

새로 투입된 개발자/운영자가 전체 저장소를 직접 뒤지기 전에 구조를 빠르게 파악할 수 있습니다.

예시 질문:

- “관리자 로그인 흐름을 파일 기준으로 설명해줘.”
- “질문 답변 생성이 서버에서 어떤 순서로 실행되는지 알려줘.”
- “사용자 권한 검사는 어느 계층에서 처리돼?”

### 4. 운영 콘솔/관리 기능 이해

RepoQ 자체도 팀, 사용자, 저장소, 브랜치, 질문 이력을 관리하는 콘솔을 갖고 있습니다. 내부 운영자는 아래 흐름으로 시스템을 관리합니다.

- Provider 연결 저장
- 저장소/브랜치 동기화
- Q&A 대상 저장소 활성화
- 팀별 접근 가능 브랜치 지정
- 사용자 생성/팀 배정
- 질문 이력/피드백 확인

### 5. 감사 가능한 내부 AI 도입

RepoQ는 질문과 답변 결과를 DB에 저장합니다. 따라서 단순한 “개인용 챗봇”보다 운영 추적성이 좋습니다.

- 누가 어떤 질문을 했는지
- 어떤 답변이 생성됐는지
- 어떤 출처가 사용됐는지
- 답변이 실패/차단/완료됐는지
- 사용자가 도움이 됐다고 평가했는지

### 6. 사용하면 안 되는 경우

RepoQ는 아래 용도에 적합하지 않습니다.

- 권한 없는 저장소를 우회 조회하는 도구
- 시크릿/토큰/개인정보를 추출하는 도구
- 대규모 코드 변경을 자동으로 수행하는 에이전트
- 승인 없이 외부 시스템으로 코드를 전송하는 파이프라인

서버에는 위험 요청 차단 규칙이 있고, Codex 실행은 read-only 성격으로 설계되어 있습니다.

---

## 핵심 기능

- **소스 제공자 연동**: Azure DevOps, GitHub 저장소/브랜치 목록 동기화
- **저장소 운영 관리**: Q&A 대상 저장소 활성화, include/exclude path, 저장소별 탐색 지침 관리
- **팀/권한 관리**: 조직 트리, 팀원, 팀별 질문 가능 저장소/브랜치 지정
- **사용자/관리자 역할**: 일반 사용자는 질문, 관리자는 운영 콘솔 접근
- **코드 Q&A**: 선택한 프로젝트/브랜치 워크스페이스를 동기화하고 Codex CLI로 답변 생성
- **근거 기반 답변**: 검색된 파일 스니펫과 출처를 함께 기록
- **질문 이력/피드백**: 질문 로그, 만족/개선 필요 피드백, 대시보드 통계
- **다국어 UI**: 한국어/영어/일본어 지원
- **단일 바이너리 배포**: `go build -tags embed`로 `web/dist`를 바이너리에 포함
- **로컬/운영 분리**: `-dev`, `-insecure-cookie`, Secure cookie, CSRF, 세션 TTL 분리

---

## 동작 구조

```mermaid
flowchart LR
  User[User / Admin Browser] -->|Cookie session + CSRF| Go[Go HTTP Server]
  Go --> SQLite[(SQLite DB)]
  Go --> Source[Azure DevOps / GitHub]
  Go --> Workspace[.repoq-workspaces]
  Workspace --> Retrieval[Snippet Retrieval]
  Retrieval --> Codex[Codex CLI]
  Codex --> Go
  Go -->|SSE answer stream| User

  Admin[Admin Console] -->|Provider token save| Go
  Go -->|PAT/Token encrypted| SQLite
```

질문 처리 흐름:

1. 사용자가 프로젝트/브랜치와 질문을 보냅니다.
2. 서버가 질문 이력을 `qa_runs`에 생성합니다.
3. 위험 요청 패턴이면 Codex 호출 전에 차단합니다.
4. 팀/브랜치 권한 기준으로 대상 저장소를 계산합니다.
5. `.repoq-workspaces/` 아래에 저장소/브랜치 워크스페이스를 동기화합니다.
6. 로컬 워크스페이스에서 질문과 관련 있는 파일 스니펫을 찾습니다.
7. 근거가 부족하면 Azure Code Search fallback을 시도합니다.
8. Codex CLI를 read-only 성격의 실행 환경에서 호출해 답변을 생성합니다.
9. 답변, 출처, 상태, 피드백 정보가 DB에 저장됩니다.

---

## 프로젝트 구조

```text
repoq/
├─ api/                         # Go 백엔드 패키지
│  ├─ server.go                 # CLI flags/env 로딩, 서버 부팅
│  ├─ handler*.go               # HTTP 라우팅/API/Auth/보안 핸들러
│  ├─ store*.go                 # SQLite/GORM 저장소, auth, catalog, groups, runs
│  ├─ source_*_service.go       # Azure/GitHub 소스 동기화/브랜치 갱신
│  ├─ workspace.go              # 질문 시 로컬 워크스페이스 동기화
│  ├─ retrieval.go              # 근거 스니펫 검색
│  ├─ codex_runner.go           # Codex CLI 실행
│  ├─ crypto.go                 # PAT/Token AES-GCM 암호화
│  └─ guard.go                  # 위험 요청 차단 규칙
├─ web/                         # React/Vite 프론트엔드
│  ├─ src/main.tsx              # 앱 Shell/라우팅 진입점
│  ├─ src/app/AppProviders.tsx  # I18n/Dialog/Route/User Provider 조립
│  ├─ src/api.ts                # API/SSE 클라이언트
│  ├─ src/i18n/                 # i18n provider/runtime/locales
│  ├─ src/features/             # Q&A, Dashboard, Admin 화면
│  └─ src/styles/               # CSS 토큰/레이아웃/반응형 스타일
├─ main.go                      # 루트 실행 진입점. embed 빌드 기준
├─ web_dev.go                   # 기본 빌드: web/dist 파일시스템 사용
├─ web_embed.go                 # embed 태그 빌드: web/dist 바이너리 포함
├─ Makefile
├─ Dockerfile
├─ go.mod / go.sum
└─ README.md
```

---

## 요구사항

| 항목 | 권장 버전/조건 | 필요 이유 |
|---|---:|---|
| Go | 1.25+ | 백엔드 빌드/실행 |
| Node.js | 22+ | React/Vite 빌드 |
| npm | 10.x | lockfile 기반 설치 |
| Git | PATH 등록 필요 | 저장소 clone/fetch |
| Codex CLI | PATH 등록 필요 | 질문 답변 생성 |
| Azure DevOps PAT 또는 GitHub Token | 읽기 권한 필요 | 저장소/브랜치/코드 조회 |

### 토큰 권한 가이드

- Azure DevOps: 프로젝트/저장소/코드/브랜치 읽기 권한이 필요합니다. Azure Code Search fallback을 쓰려면 Code Search API 접근도 가능해야 합니다.
- GitHub: public repo만 쓰면 public repo 읽기 권한, private repo까지 쓰면 private repo 읽기 권한이 필요합니다.
- 토큰은 SQLite DB에 암호화 저장됩니다. DB와 암호화 키를 함께 백업/보호해야 합니다.

---

## 빠른 시작

PowerShell 기준입니다. 로컬 HTTP에서 브라우저 로그인이 바로 되도록 `-dev -insecure-cookie`를 사용합니다.

```powershell
# 1) 프론트 의존성 설치 + 빌드
cd web
npm ci
npm run build
cd ..

# 2) 백엔드/프론트 통합 서버 실행
# -dev: 로컬 편의 모드. 초기 admin/admin 허용
# -insecure-cookie: HTTP 로컬에서 Secure cookie 비활성화
# 기본 포트는 :8080
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

브라우저에서 접속:

- 앱: <http://127.0.0.1:8080/>
- 관리자 콘솔: <http://127.0.0.1:8080/admin>
- 헬스체크: <http://127.0.0.1:8080/health>

로컬 dev 모드의 bootstrap 계정:

- 기본값: `admin / admin`
- 공유/운영 환경에서는 `-dev`, `-insecure-cookie`, `admin/admin`을 쓰지 마세요.

운영 모드에서 `ADMIN_PASSWORD`가 비어 있거나 `admin`이면 서버가 최초 실행 시 랜덤 관리자 비밀번호를 stdout에 출력합니다. 출력된 비밀번호로 로그인한 뒤 즉시 변경하세요.

다른 포트로 띄우려면 `-addr`만 바꾸면 됩니다(예: 18080):

```powershell
go run . -addr 127.0.0.1:18080 -dev -insecure-cookie
# 접속: http://127.0.0.1:18080/
```

이 경우 Vite dev server를 별도로 띄울 때 `VITE_API_BASE`로 백엔드 주소를 맞춰야 합니다([로컬 개발 § 2번 항목](#2-vite-hmr--go-api-분리-실행) 참고).

---

## 초기 설정 흐름

처음 띄웠다면 아래 순서대로 완료하면 됩니다. **관리자 계정으로 로그인하면 Q&A/대시보드/소스 관리의 빈 상태 화면에 다음 단계로 가는 CTA 버튼이 표시되므로 흐름을 직접 따라가도 됩니다** (예: Q&A 빈 상태의 `[소스 연결하러 가기]` 클릭 → 시스템 설정 탭 자동 진입).

```mermaid
flowchart TD
  A[로그인] --> B[시스템 설정: Provider 연결]
  B --> C[저장소 동기화]
  C --> D[소스 관리: RepoQ 사용 저장소 활성화]
  D --> E[접근 권한: 팀/브랜치 권한 지정]
  E --> F[사용자 생성 및 팀 배정]
  F --> G[Q&A에서 프로젝트/브랜치 선택 후 질문]
```

1. **로그인**
   - `/login`에서 관리자 계정으로 로그인합니다.
2. **시스템 설정**
   - `/admin` → `시스템 설정`
   - Provider를 `Azure DevOps` 또는 `GitHub`로 선택
   - Organization/Owner와 PAT/Token 입력
   - `연결 저장` 클릭
   - `저장소 동기화` 클릭
3. **소스 관리**
   - `/admin` → `소스 관리`
   - Q&A 대상 저장소를 활성화합니다.
   - 필요하면 include/exclude path를 설정합니다.
   - 저장소별 탐색 지침을 적습니다.
4. **접근 권한**
   - `/admin` → `접근 권한`
   - 팀을 만들고 멤버를 배정합니다.
   - 팀별 질문 가능 저장소와 브랜치를 지정합니다.
5. **사용자 관리**
   - `/admin` → `사용자`
   - 일반 사용자 또는 관리자 계정을 생성합니다.
6. **질문 사용**
   - `/`에서 프로젝트와 브랜치를 선택하고 질문합니다.

---

## 주요 개념

### Provider 연결

Provider는 RepoQ가 소스 목록과 파일을 읽는 외부 코드 저장소입니다.

지원 Provider:

- Azure DevOps
- GitHub

연결 정보는 `azure_connections` 테이블에 저장되며, PAT/Token은 `REPOQ_SECRET_KEY` 또는 `.repoq.key` 기반으로 암호화됩니다.

### 소스 관리

소스 관리는 “이 저장소를 RepoQ Q&A 후보로 사용할지”를 정하는 단계입니다.

- `RepoQ 사용`이 꺼진 저장소는 질문 검색 범위에 포함되지 않습니다.
- 활성화만으로 사용자에게 바로 공개되지는 않습니다.
- 실제 사용자 화면에 보이려면 팀별 접근 권한에서 브랜치를 지정해야 합니다.

### 접근 권한

접근 권한은 “어떤 팀이 어떤 저장소의 어떤 브랜치를 질문할 수 있는지”를 정합니다.

- 사용자는 자신이 속한 팀에 허용된 프로젝트/브랜치만 볼 수 있습니다.
- 관리자는 운영 목적으로 더 넓은 범위를 볼 수 있습니다.
- 브랜치 권한이 없는 저장소는 Q&A 선택지에 표시되지 않습니다.

### 팀별 답변 지침

팀별 답변 지침은 Codex 프롬프트에 함께 들어가는 운영 지침입니다.

예시:

```text
- 고객에게 바로 전달할 수 있는 말투로 먼저 요약
- 보안/결제 이슈는 확정 표현 대신 확인 절차 제시
- 근거 파일과 브랜치를 반드시 언급
```

### 저장소별 탐색 지침

저장소별 탐색 지침은 “이 저장소를 어떻게 읽어야 하는지”에 대한 도메인 맥락입니다.

예시:

```text
- src/legacy 아래 코드는 구버전 호환용이다.
- 결제 상태값은 payment/domain/status.go를 우선 확인한다.
- customer-facing 메시지는 i18n/messages 아래에서 관리한다.
```

### `repoq_sid` localStorage 값

브라우저 localStorage의 `repoq_sid`는 인증값이 아닙니다.

- 용도: 질문 이력의 `session_id` 그룹핑
- 생성 위치: 브라우저 클라이언트
- 보안 의미: 없음. 유출되어도 로그인 세션이 탈취되지 않음
- 인증은 `repoq_session` HttpOnly cookie로 처리

---

## 로컬 개발

### 1. 통합 서버 방식 - 추천

React를 한번 빌드한 뒤 Go 서버가 `web/dist`를 서빙합니다. 실제 배포와 가장 유사합니다.

```powershell
cd web
npm ci
npm run build
cd ..

go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

프론트 파일을 수정하면 다시 빌드해야 합니다.

```powershell
cd web
npm run build
cd ..
```

### 2. Vite HMR + Go API 분리 실행

프론트 HMR이 필요할 때 사용합니다.

터미널 A - API 서버:

```powershell
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

터미널 B - Vite dev server:

```powershell
cd web
npm ci
npm run dev
```

접속:

- Vite: <http://127.0.0.1:5173/>
- API: <http://127.0.0.1:8080/>

`web/vite.config.ts`의 proxy는 기본적으로 `http://localhost:8080`을 바라봅니다. API 서버 포트를 바꾸면 아래처럼 환경변수로 지정할 수 있습니다.

```powershell
cd web
$env:VITE_API_BASE = "http://127.0.0.1:18080"
npm run dev
```

---

## 설정값

CLI flag가 env보다 우선합니다.

| Flag | Env | 기본값 | 설명 |
|---|---|---|---|
| `-addr` | - | `:8080` | HTTP listen address |
| `-dev` | - | `false` | 로컬 개발 편의 모드. `admin/admin` bootstrap 허용, Secure cookie 비활성화 |
| `-insecure-cookie` | - | `false` | HTTP 로컬에서 auth/csrf cookie의 Secure flag 비활성화 |
| `-name` | `APP_NAME` | `RepoQ` | 화면/로그에 표시할 앱 이름 |
| `-db` | `REPOQ_DB_PATH` | `repoq.db` | SQLite DB 경로 |
| `-azdo-org` | `AZDO_ORG` | 빈 값 | 시작 시 Azure DevOps organization seed |
| `-azdo-pat` | `AZDO_PAT` | 빈 값 | 시작 시 Azure DevOps PAT seed |
| `-codex-model` | `CODEX_MODEL` | `gpt-5.5` | Codex CLI에 넘길 모델 |
| `-codex-reasoning-effort` | `CODEX_REASONING_EFFORT` | `xhigh` | Codex reasoning effort |
| `-codex-timeout` | `CODEX_TIMEOUT` | `2m` | 질문 1건 Codex 제한 시간. 예: `120s`, `2m` |
| `-max-snippets` | `REPOQ_MAX_SNIPPETS` | `10` | 답변 생성에 사용할 최대 근거 스니펫 수 |
| `-max-context-chars` | `REPOQ_MAX_CONTEXT_CHARS` | `90000` | Codex에 넘길 최대 근거 문자 수 |
| `-workspace-cache-dir` | `REPOQ_WORKSPACE_CACHE_DIR` | `.repoq-workspaces` | 저장소 워크스페이스 캐시 경로 |
| `-workspace-max-files` | `REPOQ_WORKSPACE_MAX_FILES` | `800` | 워크스페이스에 materialize할 최대 파일 수 |
| `-workspace-max-mb` | `REPOQ_WORKSPACE_MAX_MB` | `80` | 워크스페이스 최대 총 용량(MB) |
| `-workspace-max-file-kb` | `REPOQ_WORKSPACE_MAX_FILE_KB` | `512` | 단일 파일 최대 크기(KB) |

추가 env:

| Env | 기본값 | 설명 |
|---|---|---|
| `ADMIN_USERNAME` | `admin` | 최초 사용자 없을 때 생성할 관리자 ID |
| `ADMIN_PASSWORD` | dev: `admin`, prod: 랜덤 생성 | 최초 사용자 없을 때 생성할 관리자 비밀번호 |
| `ADMIN_RESET` | 빈 값 | `1`이면 다음 부팅에서 bootstrap admin을 재시드하고 기존 세션 무효화 |
| `REPOQ_SECRET_KEY` | `.repoq.key` 파일 | PAT/Token AES-GCM 암호화 키. 운영에서는 명시 권장 |
| `REPOQ_SESSION_TTL` | `12h` | 일반 사용자 세션 TTL |
| `REPOQ_MIN_PASSWORD_LENGTH` | `12` | 사용자 비밀번호 최소 길이. 더 강하게 조정 가능 |
| `REPOQ_WORKSPACE_MARKER_TTL` | `5m` | 워크스페이스 marker TTL |
| `REPOQ_SNIPPET_MAX_CHARS` | `9000` | 스니펫 하나의 최대 문자 수 |
| `CODEX_ALLOW_OPENAI_API_KEY` | 빈 값 | `1`이면 Codex 실행 env에 `OPENAI_API_KEY` 전달 허용 |

보안상 Codex 실행 env에서 `AZDO_PAT`, `AZURE_DEVOPS_EXT_PAT`는 제거됩니다. `OPENAI_API_KEY`도 기본 제거되며, 꼭 필요할 때만 `CODEX_ALLOW_OPENAI_API_KEY=1`로 허용합니다.

### 암호화 키 운영

RepoQ는 Provider PAT/Token을 저장할 때 AES-GCM으로 암호화합니다.

우선순위:

1. `REPOQ_SECRET_KEY` env
2. `.repoq.key` 파일

운영 권장:

```powershell
$env:REPOQ_SECRET_KEY = "change-this-to-a-long-random-secret-at-least-32-chars"
```

주의:

- 이미 암호화된 PAT는 같은 키가 있어야 복호화할 수 있습니다.
- DB만 백업하고 키를 잃어버리면 Provider 연결을 다시 저장해야 합니다.
- `.repoq.key`를 쓰는 경우 DB 백업 정책에 키 파일 백업/보호 정책도 포함하세요.

---

## 빌드와 배포

### 개발용 바이너리

`go build`만 하면 바이너리에 React가 들어가지 않습니다. 이 경우 실행 위치 기준 `web/dist`가 있어야 합니다.

```powershell
cd web
npm ci
npm run build
cd ..

go build -o repoq.exe .
.\repoq.exe -addr 127.0.0.1:8080 -dev -insecure-cookie
```

### 단일 바이너리 빌드 - 권장 배포 방식

`embed` build tag를 쓰면 `web/dist`가 Go 바이너리에 포함됩니다.

```powershell
cd web
npm ci
npm run build
cd ..

go test ./...
go build -tags embed -trimpath -ldflags="-s -w" -o repoq.exe .
```

버전까지 넣는 예시:

```powershell
$version = git rev-parse --short HEAD
go build -tags embed -trimpath -ldflags="-s -w -X repoq/api.Version=$version" -o repoq.exe .
```

실행:

```powershell
$env:REPOQ_SECRET_KEY = "change-this-to-a-long-random-secret-at-least-32-chars"
.\repoq.exe -addr :8080 -db .\data\repoq.db -workspace-cache-dir .\data\.repoq-workspaces
```

주의:

- 바이너리에 포함되는 것은 React 정적 파일뿐입니다.
- SQLite DB, `.repoq-workspaces/`, 로그/런타임 파일은 별도 파일로 생성됩니다.
- 배포 서버에는 `git`과 `codex` 명령이 PATH에 있어야 질문 답변이 정상 동작합니다.
- 운영 HTTP 앞단에는 TLS reverse proxy를 두고 `-insecure-cookie`를 사용하지 않는 구성을 권장합니다.

### Linux용 cross build 예시

PowerShell:

```powershell
cd web
npm ci
npm run build
cd ..

$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -tags embed -trimpath -ldflags="-s -w" -o repoq-linux-amd64 .
Remove-Item Env:\GOOS
Remove-Item Env:\GOARCH
```

### Makefile targets

| Target | Description |
|---|---|
| `make build` | embed build with version from git SHA (`bin/repoq`) |
| `make test` | `go test ./...` |
| `make test-race` | `go test -race ./...` |
| `make lint` | `golangci-lint run ./...` |
| `make vet` | `go vet ./...` |
| `make tidy` | `go mod tidy` |
| `make fmt` | `gofmt -s -w .` |
| `make dev` | `go run ./ -dev -insecure-cookie` |
| `make run` | `go run ./` |
| `make mod-why` | `go mod why -m all` |

---

## Docker

현재 Dockerfile은 **빌드 전에 `web/dist`가 이미 존재한다고 가정**합니다.

```powershell
cd web
npm ci
npm run build
cd ..

$version = git rev-parse --short HEAD
docker build --build-arg VERSION=$version -t repoq:dev .
```

실행 예시:

```powershell
docker volume create repoq-data

docker run --rm -p 8080:8080 `
  -v repoq-data:/data `
  -e REPOQ_SECRET_KEY="change-this-to-a-long-random-secret-at-least-32-chars" `
  repoq:dev `
  -addr :8080 `
  -db /data/repoq.db `
  -workspace-cache-dir /data/.repoq-workspaces
```

중요:

- 현재 runtime image는 distroless 기반이라 `git`, `codex`가 들어있지 않습니다.
- UI/API smoke test 용도로는 사용할 수 있지만, 실제 Q&A까지 컨테이너에서 수행하려면 `git`과 `codex`가 포함된 runtime image로 확장해야 합니다.
- 단일 서버 내부 배포는 현재 기준으로 embed 바이너리 직접 실행 방식이 가장 단순합니다.

---

## 운영 체크리스트

### 최초 배포 전

- [ ] `web/dist`를 최신 빌드로 생성했는가?
- [ ] `go test ./...`와 `npm test`가 통과했는가?
- [ ] 운영에서는 `-dev`, `-insecure-cookie`를 제거했는가?
- [ ] `REPOQ_SECRET_KEY`를 안전한 값으로 지정했는가?
- [ ] `git`, `codex` 명령이 서버 PATH에서 실행되는가?
- [ ] DB와 `.repoq-workspaces` 저장 위치를 운영 데이터 디렉터리로 분리했는가?
- [ ] TLS reverse proxy 또는 사내 HTTPS 경로 뒤에 배치했는가?
- [ ] 최초 admin 비밀번호를 변경했는가?

### 백업 대상

| 경로/값 | 중요도 | 설명 |
|---|---:|---|
| `repoq.db` | 필수 | 사용자, 팀, 권한, Provider 연결, 질문 이력 |
| `repoq.db-wal`, `repoq.db-shm` | 권장 | SQLite WAL 사용 중이면 함께 백업 권장 |
| `REPOQ_SECRET_KEY` 또는 `.repoq.key` | 필수 | 암호화된 PAT/Token 복호화 키 |
| `.repoq-workspaces/` | 선택 | 저장소 캐시. 삭제해도 재동기화 가능 |
| 실행 바이너리 | 권장 | 배포 버전 재현 |

### DB 초기화 - 개발용

서버를 먼저 종료한 뒤 삭제하세요.

```powershell
Get-NetTCPConnection -State Listen -LocalPort 8080 -ErrorAction SilentlyContinue |
  ForEach-Object { Stop-Process -Id $_.OwningProcess -Force }

Remove-Item -LiteralPath .\repoq.db, .\repoq.db-shm, .\repoq.db-wal -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath .\.repoq-workspaces -Recurse -Force -ErrorAction SilentlyContinue
```

### 관리자 비밀번호 복구

관리자 비밀번호를 잃어버렸다면 한 번만 `ADMIN_RESET=1`을 사용해 bootstrap admin을 재시드합니다.

```powershell
$env:ADMIN_USERNAME = "admin"
$env:ADMIN_PASSWORD = "new-strong-password-1234"
$env:ADMIN_RESET = "1"
.\repoq.exe -addr :8080 -db .\data\repoq.db
Remove-Item Env:\ADMIN_RESET
```

`ADMIN_RESET=1`을 켜둔 채로 계속 재시작하면 매번 관리자 비밀번호가 재설정될 수 있으니, 복구 후 반드시 제거하세요.

---

## 주요 화면

| 경로 | 권한 | 설명 |
|---|---|---|
| `/login` | 공개 | 로그인 |
| `/` | 로그인 필요 | Q&A 메인 화면 |
| `/dashboard` | 로그인 필요 | 만족도/사용 통계 대시보드 |
| `/admin` | 관리자 | 운영 콘솔 |
| `/logs` | 관리자 | 관리자 로그 화면 alias |
| `/health` | 공개 | 상태 확인 JSON |

---

## API

인증은 `repoq_session` HttpOnly cookie 기반입니다. 프론트에서는 same-origin credential로 호출합니다.

Mutating request(`POST`, `PUT`, `PATCH`, `DELETE`)에는 CSRF가 필요합니다.

- CSRF cookie: `qa_csrf`
- CSRF header: `X-CSRF-Token`

| Method | Path | 권한 | 설명 |
|---|---|---|---|
| `POST` | `/login` | 공개 | 로그인, 세션/CSRF 쿠키 발급 |
| `POST` | `/logout` | 로그인 | 로그아웃 |
| `GET` | `/api/me` | 로그인 | 현재 사용자 |
| `PUT` | `/api/me/password` | 로그인 | 내 비밀번호 변경 |
| `GET` | `/api/dashboard-summary` | 로그인 | 대시보드 통계 |
| `GET` | `/api/repositories/summary` | 로그인 | 질문 가능 저장소 요약 |
| `GET` | `/api/question-access` | 로그인 | 사용자에게 보이는 프로젝트/브랜치 범위 |
| `POST` | `/ask` | 로그인 | SSE 기반 질문 스트리밍 |
| `POST` | `/api/questions` | 로그인 | `/ask`와 동일 |
| `PATCH` | `/api/runs/{id}/feedback` | 로그인 | 질문 피드백 등록 |
| `GET` | `/admin/api/connection` | 관리자 | 소스 연결 조회 |
| `PUT` | `/admin/api/connection` | 관리자 | 소스 연결 저장 |
| `POST` | `/admin/api/sync` | 관리자 | 저장소/브랜치 동기화 |
| `GET` | `/admin/api/projects` | 관리자 | 프로젝트 목록 |
| `GET` | `/admin/api/repositories` | 관리자 | 저장소 목록 |
| `PATCH` | `/admin/api/repositories/{id}` | 관리자 | 저장소 활성화/path/instruction 수정 |
| `GET` | `/admin/api/repositories/{id}/branches` | 관리자 | 저장소 브랜치 갱신/조회 |
| `GET` | `/admin/api/groups` | 관리자 | 팀 목록 |
| `POST` | `/admin/api/groups` | 관리자 | 팀 생성 |
| `PATCH` | `/admin/api/groups/{id}` | 관리자 | 팀 정보/답변 지시문 수정 |
| `DELETE` | `/admin/api/groups/{id}` | 관리자 | 팀 삭제 |
| `PUT` | `/admin/api/groups/{id}/repository-branches` | 관리자 | 팀별 저장소/브랜치 권한 저장 |
| `GET` | `/admin/api/users` | 관리자 | 사용자 목록 |
| `POST` | `/admin/api/users` | 관리자 | 사용자 생성 |
| `PUT` | `/admin/api/users/{id}/groups` | 관리자 | 사용자 팀 배정 |
| `GET` | `/admin/api/runs` | 관리자 | 질문 이력 페이지 조회 |
| `GET` | `/admin/api/feedback-summary` | 관리자 | 피드백 요약 |

### API 호출 예시

PowerShell 로그인 예시:

```powershell
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession

Invoke-RestMethod `
  -Uri http://127.0.0.1:8080/login `
  -Method POST `
  -WebSession $session `
  -ContentType "application/json" `
  -Body '{"username":"admin","password":"admin"}'

Invoke-RestMethod -Uri http://127.0.0.1:8080/api/me -WebSession $session
```

CSRF가 필요한 요청 예시:

```powershell
$csrf = ($session.Cookies.GetCookies("http://127.0.0.1:8080") | Where-Object { $_.Name -eq "qa_csrf" }).Value

Invoke-RestMethod `
  -Uri http://127.0.0.1:8080/logout `
  -Method POST `
  -WebSession $session `
  -Headers @{ "X-CSRF-Token" = $csrf }
```

질문 payload 형태:

```json
{
  "question": "이 저장소의 로그인 흐름 설명해줘",
  "session_id": "browser-generated-uuid",
  "language": "ko",
  "project_id": 1,
  "branch_name": "main"
}
```

응답은 Server-Sent Events 형식이며 `status`, `sources`, `text`, `error`, `done` 이벤트가 내려옵니다.

---

## 프론트엔드/i18n 개발

- 앱 Provider 조립은 `web/src/app/AppProviders.tsx`에 있습니다.
- i18n Provider는 `web/src/i18n/provider.tsx`에 있습니다.
- i18n public export는 `web/src/i18n/index.ts`에 있습니다.
- 지원 언어: `ko`, `en`, `ja`
- 선택 언어는 localStorage의 `repoq_language`에 저장됩니다.
- 질문 세션 구분용 브라우저 UUID는 localStorage의 `repoq_sid`에 저장됩니다.
- 번역 키 검증은 `npm run build` 전 `web/scripts/check-translations.cjs`에서 수행됩니다.

Provider 구조:

```tsx
<I18nProvider>
  <DialogProvider>
    <RouteProvider>
      <UserProvider>{children}</UserProvider>
    </RouteProvider>
  </DialogProvider>
</I18nProvider>
```

---

## 테스트/검증

### 백엔드

```powershell
go test ./...
go test -race ./...
go vet ./...
```

### 프론트엔드

```powershell
cd web
npm ci
npm test
npm run lint
npm run build
cd ..
```

### E2E

Playwright 설정과 chromium 브라우저는 설치되어 있고, 골든패스 스펙(`web/tests/e2e/login.spec.ts`)이 스켈레톤으로 추가되어 있습니다. 현재는 `test.describe.skip`으로 막아둔 상태이므로 실제 실행하려면 백엔드 서버를 띄운 뒤 `.skip`을 제거하면 됩니다.

터미널 A — API 서버:

```powershell
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

터미널 B — Playwright:

```powershell
cd web
npm run test:e2e
```

### Embed 바이너리 검증

```powershell
cd web
npm ci
npm run build
cd ..

go build -tags embed -o repoq-check.exe .
.\repoq-check.exe -addr 127.0.0.1:18080 -dev -insecure-cookie
```

헬스체크:

```powershell
Invoke-RestMethod http://127.0.0.1:18080/health | ConvertTo-Json -Depth 5
```

정상 예시는 `status: ok`, `codex_available: true/false`, `source_configured: true/false` 등을 반환합니다.

---

## 트러블슈팅

### 로컬에서 로그인 후 다시 로그인 화면으로 돌아감

HTTP 로컬인데 Secure cookie가 켜져 있을 가능성이 큽니다.

```powershell
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

운영에서는 HTTPS 뒤에서 Secure cookie를 유지하는 구성을 권장합니다.

### `React app is not embedded...` 또는 빈 화면

Go 서버가 읽을 `web/dist/index.html`이 없는 상태입니다.

```powershell
cd web
npm ci
npm run build
cd ..
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

또는 단일 바이너리는 반드시 `go build -tags embed`로 빌드하세요.

### Vite에서 API가 404/프록시 실패

기본 proxy는 `localhost:8080` 기준입니다. 백엔드를 다른 포트로 띄우면 `VITE_API_BASE`를 지정하세요.

```powershell
$env:VITE_API_BASE = "http://127.0.0.1:18080"
npm run dev
```

### `Codex CLI missing`

서버 프로세스의 PATH에서 `codex` 명령을 찾지 못한 상태입니다.

```powershell
Get-Command codex
codex --version
```

Codex CLI를 설치/로그인한 뒤 서버를 재시작하세요.

### `source connection is not configured`

관리자 콘솔에서 Provider/Organization/PAT 저장 후 `저장소 동기화`까지 해야 합니다.

### 질문 범위가 비어 있음

아래 셋 중 하나가 빠진 상태입니다.

1. 저장소가 활성화되어 있음
2. 팀에 멤버가 배정되어 있음
3. 팀에 저장소/브랜치 권한이 지정되어 있음

관리자는 활성 저장소/브랜치 기준으로 더 넓은 범위를 볼 수 있습니다.

### 브랜치가 안 보임

- 저장소 동기화를 다시 실행하세요.
- 저장소 상세의 브랜치 목록 새로고침 API가 provider token으로 접근 가능한지 확인하세요.
- GitHub private repo는 token 권한을 확인하세요.

### 근거를 못 찾음

- 질문 키워드를 더 구체화하세요.
- include/exclude path가 너무 좁지 않은지 확인하세요.
- `.repoq-workspaces/`를 삭제하고 다시 질문해 워크스페이스를 재생성해 보세요.
- Azure DevOps는 Code Search 권한/사용 가능 여부를 확인하세요.

### 암호화된 PAT를 복호화할 수 없음

`REPOQ_SECRET_KEY` 또는 `.repoq.key`가 바뀐 상태일 수 있습니다.

해결:

1. 기존 키를 복구합니다.
2. 불가능하면 시스템 설정에서 Provider Token을 다시 저장합니다.

---

## 보안 주의사항

- 기본 관리자 `admin/admin`은 로컬 확인용입니다. 운영에서는 절대 그대로 쓰지 마세요.
- 운영에서는 `-dev`, `-insecure-cookie`를 쓰지 마세요.
- PAT/Token은 DB에 암호화 저장됩니다. DB 파일과 암호화 키를 모두 보호하세요.
- Codex 실행은 read-only 성격으로 호출되지만, 분석 대상 워크스페이스에는 회사 코드가 들어갑니다. 서버 접근 권한을 제한하세요.
- 위험한 코드 덤프/시크릿 추출/외부 전송 요청은 서버에서 사전 차단합니다. 그래도 내부 보안 정책에 맞게 로그와 DB를 관리하세요.
- `OPENAI_API_KEY`는 기본적으로 Codex 실행 env에서 제거됩니다. 꼭 필요할 때만 `CODEX_ALLOW_OPENAI_API_KEY=1`을 사용하세요.
- 질문/답변/근거 스니펫은 DB에 저장되므로 개인정보나 고객 비밀을 질문에 직접 넣지 않는 운영 정책이 필요합니다.

---

## Dependencies

| Package | Version | Rationale |
|---|---:|---|
| `gorm.io/gorm` | v1.31.x | SQL ORM; SQLite 중심이지만 driver swap 여지 있음 |
| `github.com/glebarez/sqlite` | v1.11.0 | Pure-Go SQLite driver. Windows-friendly cross-compile, no CGO |
| `golang.org/x/crypto` | v0.50.x | bcrypt password hashing, crypto utilities |
| `react` / `react-dom` | v19.x | UI runtime |
| `vite` | v7.x | Frontend build/dev server |
| `i18next` / `react-i18next` | latest lockfile | 다국어 UI provider |

SQLite driver는 `mattn/go-sqlite3`가 아니라 `github.com/glebarez/sqlite`를 사용합니다. CGO 없이 Windows/Linux cross build가 쉬운 것이 장점이고, 단일 테넌트 내부 도구에는 충분한 처리량을 제공합니다. SQLite writer 직렬화 특성 때문에 connection pool은 `MaxOpenConns(1)`로 제한합니다.

---

## 현재 기본 명령 요약

로컬 실행:

```powershell
cd web
npm ci
npm run build
cd ..
go run . -addr 127.0.0.1:8080 -dev -insecure-cookie
```

단일 바이너리:

```powershell
cd web
npm ci
npm run build
cd ..
go build -tags embed -trimpath -ldflags="-s -w" -o repoq.exe .
```

운영 실행:

```powershell
$env:REPOQ_SECRET_KEY = "change-this-to-a-long-random-secret-at-least-32-chars"
.\repoq.exe -addr :8080 -db .\data\repoq.db -workspace-cache-dir .\data\.repoq-workspaces
```

---

## 관련 문서

- [`CHANGELOG.md`](./CHANGELOG.md) — 변경 내역
- [`web/CSS_ARCHITECTURE.md`](./web/CSS_ARCHITECTURE.md) — CSS 구조 결정 문서 (Tailwind 도입 트리거 조건, BEM 정책)
