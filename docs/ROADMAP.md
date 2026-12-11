# gito 로드맵

> English summary: [ROADMAP.en.md](ROADMAP.en.md)

이 문서는 gito를 앞으로 어떻게 발전시킬지 정리한 계획입니다. 최신 릴리스는 v1.5.0이며, 모든 항목은 이슈와 PR로 논의하고 바꿀 수 있습니다. 항목 크기는 대략적인 작업량입니다: S(하루 이내), M(며칠), L(1주 이상).

## 비전과 원칙

gito는 자주 쓰는 git 작업을 키보드 중심 TUI로 빠르고 안전하게 처리하는 도구입니다.

- **작고 집중된 서브커맨드**: 명령 하나가 작업 하나를 맡습니다. 기능을 늘리기보다 기존 명령을 깊게 다듬는 쪽을 우선합니다.
- **기본값은 안전하게**: 되돌릴 수 없는 동작은 확인을 거치고, `internal/git`은 옵션 주입을 막는 검증(`--end-of-options` 등)을 유지합니다.
- **읽기 쉬운 최소한의 코드**: 명령마다 Bubble Tea 모델 하나, `internal/git`은 TUI를 import하지 않는 구조를 지킵니다. 반복되는 구조 덕분에 새 명령을 추가하기 쉽습니다.

## 현재 상태

저장소에서 확인한 내용입니다.

- 서브커맨드 18개: commit, log, branch, status, stash, tag, remote, diff, reflog, blame, rebase, cherry-pick, conflict, undo, worktree, config, hooks, run (`main.go`의 `dispatch`). 이 중 메뉴 항목은 16개이며 hooks와 run은 메뉴에 없습니다(`internal/ui/menu.go`의 `MenuItems`).
- 다국어 메시지: en, ko, ja, zh (`internal/i18n/messages.go`).
- AI 커밋 메시지: OrcaRouter 기본, OpenAI 호환 제공자 선택 가능 (`internal/ai`, `docs/ai-commit.md`).
- 설정 파일: `./gito.json` 또는 `~/.config/gito/config.json`에서 `lang`, `theme`, `commit_types`, `keys`, `hooks`, `hooks_policy`를 읽습니다 (`internal/config`).
- 릴리스: 태그 기반 GoReleaser, linux/darwin/windows 및 amd64/arm64 빌드, Homebrew tap 배포 (`.goreleaser.yaml`, `.github/workflows/release.yml`). 최신 태그는 v1.5.0입니다.
- CI(`.github/workflows/ci.yml`): gofmt, build, vet, `go test -race`(커버리지 요약 포함), gosec, 설치 스모크 테스트, shellcheck. windows-latest 러너는 Go 1.24로 build와 test(-race 제외)만 실행합니다. build-test는 ubuntu-latest와 macos-latest, Go 1.24와 최신 안정 버전의 조합 4개로 실행하고, gofmt, gosec, 커버리지 요약은 ubuntu-latest와 Go 1.24 조합에서만 실행합니다. Dependabot이 주간 단위로 의존성을 갱신합니다.
- 테스트 커버리지: `internal/git` 약 84%, `internal/ai` 약 80%, `internal/i18n` 약 93%, `internal/config` 약 89%, `internal/hooks` 약 87%.
- `internal/ui` 테스트가 있는 명령: 서브커맨드 화면 모두(blame, branch, cherry-pick, commit, config, conflict, diff, hooks(run 포함), log, rebase, reflog, remote, stash(push 포함), status(hunk 단위 스테이징), tag, undo, worktree)와 메뉴.
- 변경 내역: `CHANGELOG.md`(Keep a Changelog 형식, v1.5.0까지 작성)와 GitHub 릴리스 노트(GoReleaser 생성)를 함께 씁니다. 릴리스 주기는 4~6주이며 `CONTRIBUTING.md`에 적혀 있습니다.
- 아직 없는 것: 릴리스 노트와 `CHANGELOG.md`를 자동으로 맞추는 도구. 지금은 릴리스 PR에서 손으로 옮깁니다.

## P0. 안정성과 품질

기존 기능을 믿고 쓸 수 있게 만드는 단계입니다.

- [x] **UI 테스트 확대 (L)**: branch, stash, remote, diff, rebase, cherry-pick, undo, worktree. `internal/ui/uitest_test.go`의 헬퍼를 재사용합니다. 완료 기준: 명령마다 이동, 선택, 취소, 오류 표시를 검증하는 테스트가 최소 하나씩 있습니다.
- [x] **CI 커버리지 리포트 (S)**: `go test -coverprofile`을 실행하고 요약을 job summary나 아티팩트로 남깁니다. 완료 기준: PR마다 패키지별 커버리지를 확인할 수 있습니다.
- [x] **Windows CI (M)**: GoReleaser가 windows 빌드를 배포하므로 CI에서도 `windows-latest`로 build와 test를 돌립니다. 완료 기준: git 래퍼 테스트가 Windows에서 통과하거나, 건너뛰는 테스트에 사유가 적혀 있습니다.
- [x] **macOS CI와 Go 버전 매트릭스 (S)**: `macos-latest`와 Go 1.24 및 최신 안정 버전을 매트릭스로 구성합니다. 완료 기준: 모든 조합이 초록색입니다.
- [x] **오류 경로 점검 (M)**: git 실행 실패, 충돌, 빈 저장소에서 각 명령이 멈추거나 패닉하지 않는지 확인합니다. 완료 기준: 재현 가능한 케이스가 테스트로 고정됩니다.

## P1. 성장과 채택

사용자가 쉽게 찾고, 설치하고, 기여할 수 있게 만드는 단계입니다.

- [x] **CHANGELOG와 릴리스 주기 (S)**: `CHANGELOG.md`를 추가하고 릴리스 간격(예: 4~6주)을 정합니다. 완료 기준: 다음 릴리스부터 변경 내역이 파일과 GitHub 릴리스에 모두 있습니다.
- [x] **good first issue 정비와 이슈 분류 (S)**: 라벨(`good first issue`, `help wanted`)을 만들고 이 로드맵의 S 크기 항목을 이슈로 올립니다. 완료 기준: 열린 `good first issue`가 5개 이상입니다. (이슈 #40~#47)
- [ ] **패키지 채널 확대 (M)**: 현재는 Homebrew와 `install.sh`, `go install`을 쓸 수 있습니다. Scoop, winget, AUR, nix를 순서대로 추가합니다. 완료 기준: 채널마다 설치 방법이 README에 있습니다.
- [ ] **데모 갱신 (S)**: `demo.tape`로 `docs/demo.gif`를 다시 만들어 최근 기능(hunk 스테이징, 로그 검색)을 보여 줍니다. 완료 기준: GIF가 현재 UI와 일치합니다.
- [x] **문서 확장 (M)**: `docs/`에 명령별 사용 가이드와 키 바인딩 표를 추가합니다. 별도 문서 사이트는 문서량이 늘어난 뒤에 판단합니다. 완료 기준: 14개 명령 모두 키 바인딩이 문서화되어 있습니다.
- [x] **새 명령 추가 안내 (S)**: CONTRIBUTING에 `internal/git` 함수, UI 모델, i18n 키, MenuItems, 테스트까지 단계별 예시를 추가합니다. 완료 기준: 안내만 보고 예제 명령을 추가할 수 있습니다.

## P2. 기능

- [x] **`gito config` 명령 (M)**: 설정 파일을 직접 편집하지 않고 TUI로 `lang`, `theme`, `commit_types`를 바꿉니다. 완료 기준: 변경 내용이 설정 파일에 저장되고 다음 실행에 반영됩니다.
- [x] **키 바인딩 사용자 정의 (M)**: 설정 파일로 키를 바꿀 수 있게 합니다. 완료 기준: 충돌하는 키를 감지해 오류로 알려 줍니다.
- [x] **충돌 해결 도우미 (L)**: rebase나 cherry-pick 중 충돌 파일을 보여 주고 ours/theirs 선택을 돕습니다. 완료 기준: 단순한 충돌을 TUI 안에서 끝낼 수 있습니다. ([설계 문서](design/conflict-helper.md))
- [x] **대화형 stash push (M)**: 파일이나 hunk를 골라 stash합니다. 완료 기준: 선택하지 않은 변경은 작업 트리에 그대로 남습니다.
- [x] **Conventional Commits 검사 (S)**: 커밋 메시지 형식을 검사하고 경고합니다. 완료 기준: 설정으로 켜고 끌 수 있습니다.
- [x] **AI 제공자 추상화 (M)**: OrcaRouter 외 다른 제공자를 붙일 수 있도록 `internal/ai`에 인터페이스를 둡니다. 완료 기준: 기존 OrcaRouter 동작과 테스트가 그대로 통과하고, 두 번째 제공자 예시가 있습니다.

## P3. 생태계

- [x] **사용자 정의 명령 훅 (L)**: 설정 파일에 외부 명령을 등록해 메뉴에 노출합니다. 보안 모델(실행 허용 범위)을 먼저 문서로 정합니다. 완료 기준: 설계 문서가 승인된 뒤 구현합니다. ([설계 문서](design/custom-hooks.md))
- [x] **커뮤니티 번역 가이드 (S)**: 새 언어 추가 절차와 번역 누락 확인 방법을 문서화합니다. 완료 기준: 가이드대로 새 로케일 PR을 만들 수 있습니다. ([docs/translation-guide.md](translation-guide.md), 이슈 #41)
- [ ] **텔레메트리 없는 지표 (S)**: 원격 수집 없이 GitHub 스타, 릴리스 다운로드 수, 이슈 응답 시간 같은 공개 지표만 분기마다 확인합니다. 완료 기준: 분기별 결과를 이슈 하나에 기록합니다.

## 마일스톤

v1.5.0이 최신 릴리스이며 다음 버전은 v1.6부터입니다. 아래 기준은 제안이며 진행하면서 조정합니다.

| 버전 | 목표 | 완료 기준 |
| --- | --- | --- |
| v1.5 | 품질 기반 | P0의 UI 테스트 확대 중 절반 이상, CI 커버리지 리포트, Windows CI, CHANGELOG 도입 |
| v1.6 | 채택 확대 | P1 전체(패키지 채널 최소 2개 추가, good first issue 정비, 문서 확장), `gito config` |
| v2.0 | 확장성 | 14개 명령 모두 UI 테스트 보유, 키 바인딩 사용자 정의, AI 제공자 추상화, 충돌 해결 도우미. 설정 파일이나 명령 동작이 호환되지 않게 바뀔 때만 메이저 버전을 올립니다 |

## 기여 방법

1. 이 문서에서 관심 있는 항목을 고르고, 같은 항목의 이슈가 있는지 확인합니다. 없으면 `feature_request` 템플릿으로 새로 만듭니다.
2. 이슈에서 접근 방식을 먼저 합의한 뒤 작업을 시작합니다. 크기가 L인 항목은 설계를 먼저 공유해 주세요.
3. [CONTRIBUTING.md](../CONTRIBUTING.md)의 검증 절차(`gofmt -l .`, `go build ./...`, `go vet ./...`, `go test -race ./...`)를 통과시키고 Conventional Commits 형식으로 PR을 올립니다.
4. 처음이라면 S 크기 항목이나 `good first issue` 라벨이 붙은 이슈부터 시작하세요.

## 로드맵 갱신 규칙

- 항목을 끝낸 PR은 해당 체크박스를 `[x]`로 바꿉니다. 실제로 저장소에서 확인되는 경우에만 체크합니다.
- 릴리스마다 마일스톤 표와 "현재 상태"의 수치(커버리지, 최신 태그)를 확인하고 필요하면 고칩니다.
- 우선순위 변경, 항목 추가와 삭제는 PR로 제안하고 메인테이너가 리뷰합니다. 사유를 PR 설명에 적어 주세요.
- 6개월 이상 진행이 없는 항목은 이슈에서 계속할지 논의한 뒤 정리합니다.
