# gito 로드맵

> English summary: [ROADMAP.en.md](ROADMAP.en.md)

이 문서는 gito를 앞으로 어떻게 발전시킬지 정리한 계획입니다. 최신 릴리스는 v1.8.0이며, 모든 항목은 이슈와 PR로 논의하고 바꿀 수 있습니다. 항목 크기는 대략적인 작업량입니다: S(하루 이내), M(며칠), L(1주 이상).

## 비전과 원칙

gito는 자주 쓰는 git 작업을 키보드 중심 TUI로 빠르고 안전하게 처리하는 도구입니다.

- **작고 집중된 서브커맨드**: 명령 하나가 작업 하나를 맡습니다. 기능을 늘리기보다 기존 명령을 깊게 다듬는 쪽을 우선합니다.
- **기본값은 안전하게**: 되돌릴 수 없는 동작은 확인을 거치고, `internal/git`은 옵션 주입을 막는 검증(`--end-of-options` 등)을 유지합니다.
- **읽기 쉬운 최소한의 코드**: 명령마다 Bubble Tea 모델 하나, `internal/git`은 TUI를 import하지 않는 구조를 지킵니다. 반복되는 구조 덕분에 새 명령을 추가하기 쉽습니다.

## 현재 상태

저장소에서 확인한 내용입니다.

- 서브커맨드 20개(`dispatch`의 case 수이며 `help`, `version`, `menu`, `completion`은 제외): commit, log, branch, status, stash, tag, remote, diff, reflog, blame, rebase, cherry-pick, conflict, undo, worktree, config, sync, pr, hooks, run (`main.go`의 `dispatch`). 이 중 메뉴 항목은 18개이며 hooks와 run은 메뉴에 없습니다(`internal/ui/menu.go`의 `MenuItems`).
- 다국어 메시지: en, ko, ja, zh (`internal/i18n/messages.go`).
- AI 커밋 메시지: OrcaRouter 기본, OpenAI 호환 제공자 선택 가능 (`internal/ai`, `docs/ai-commit.md`).
- 설정 파일: `./gito.json` 또는 `~/.config/gito/config.json`에서 `lang`, `theme`, `commit_types`, `protected_branches`, `keys`, `hooks`, `hooks_policy`를 읽습니다 (`internal/config`).
- 릴리스: 태그 기반 GoReleaser, linux/darwin/windows 및 amd64/arm64 빌드, Homebrew tap 배포 (`.goreleaser.yaml`, `.github/workflows/release.yml`). 최신 태그는 v1.8.0입니다.
- CI(`.github/workflows/ci.yml`): gofmt, build, vet, `go test -race`(커버리지 요약 포함), gosec, 설치 스모크 테스트, shellcheck. windows-latest 러너는 Go 1.25로 build와 test(-race 제외)만 실행합니다. build-test는 ubuntu-latest와 macos-latest, Go 1.25와 Go 1.26의 조합 4개로 실행하고, gofmt, gosec, 커버리지 요약은 ubuntu-latest와 Go 1.25 조합에서만 실행합니다. Dependabot이 주간 단위로 의존성을 갱신합니다.
- 테스트 커버리지: `internal/git` 약 84%, `internal/ai` 약 80%, `internal/i18n` 약 93%, `internal/config` 약 89%, `internal/hooks` 약 87%.
- `internal/ui` 테스트가 있는 명령: 서브커맨드 화면 모두(blame, branch, cherry-pick, commit, config, conflict, diff, hooks(run 포함), log, pr, rebase, reflog, remote, stash(push 포함), status(hunk 단위 스테이징), tag, undo, worktree)와 메뉴.
- 변경 내역: `CHANGELOG.md`(Keep a Changelog 형식, v1.8.0까지 작성)와 GitHub 릴리스 노트(GoReleaser 생성)를 함께 씁니다. 릴리스 주기는 4~6주이며 `CONTRIBUTING.md`에 적혀 있습니다.
- 아직 없는 것: 릴리스 노트와 `CHANGELOG.md`를 자동으로 맞추는 도구. 지금은 릴리스 PR에서 손으로 옮깁니다.

## P0. 안정성과 품질

기존 기능을 믿고 쓸 수 있게 만드는 단계입니다.

- [x] **UI 테스트 확대 (L)**: branch, stash, remote, diff, rebase, cherry-pick, undo, worktree. `internal/ui/uitest_test.go`의 헬퍼를 재사용합니다. 완료 기준: 명령마다 이동, 선택, 취소, 오류 표시를 검증하는 테스트가 최소 하나씩 있습니다.
- [x] **CI 커버리지 리포트 (S)**: `go test -coverprofile`을 실행하고 요약을 job summary나 아티팩트로 남깁니다. 완료 기준: PR마다 패키지별 커버리지를 확인할 수 있습니다.
- [x] **Windows CI (M)**: GoReleaser가 windows 빌드를 배포하므로 CI에서도 `windows-latest`로 build와 test를 돌립니다. 완료 기준: git 래퍼 테스트가 Windows에서 통과하거나, 건너뛰는 테스트에 사유가 적혀 있습니다.
- [x] **macOS CI와 Go 버전 매트릭스 (S)**: `macos-latest`와 최소 지원 Go 버전(지금은 Go 1.25) 및 최신 안정 버전(Go 1.26)을 매트릭스로 구성합니다. 완료 기준: 모든 조합이 초록색입니다.
- [x] **오류 경로 점검 (M)**: git 실행 실패, 충돌, 빈 저장소에서 각 명령이 멈추거나 패닉하지 않는지 확인합니다. 완료 기준: 재현 가능한 케이스가 테스트로 고정됩니다.

## P1. 성장과 채택

사용자가 쉽게 찾고, 설치하고, 기여할 수 있게 만드는 단계입니다.

- [x] **CHANGELOG와 릴리스 주기 (S)**: `CHANGELOG.md`를 추가하고 릴리스 간격(예: 4~6주)을 정합니다. 완료 기준: 다음 릴리스부터 변경 내역이 파일과 GitHub 릴리스에 모두 있습니다.
- [x] **good first issue 정비와 이슈 분류 (S)**: 라벨(`good first issue`, `help wanted`)을 만들고 이 로드맵의 S 크기 항목을 이슈로 올립니다. 완료 기준: 열린 `good first issue`가 5개 이상입니다. (이슈 #40~#47)
- [ ] **패키지 채널 확대 (M)**: 현재는 Homebrew와 `install.sh`, `go install`을 쓸 수 있습니다. Scoop, winget, AUR, nix를 순서대로 추가합니다. 완료 기준: 채널마다 설치 방법이 README에 있습니다.
- [x] **데모 갱신 (S)**: `demo.tape`로 `docs/demo.gif`를 다시 만들어 최근 기능(hunk 스테이징, 로그 검색)을 보여 줍니다. 완료 기준: GIF가 현재 UI와 일치합니다.
- [x] **문서 확장 (M)**: `docs/`에 명령별 사용 가이드와 키 바인딩 표를 추가합니다. 별도 문서 사이트는 문서량이 늘어난 뒤에 판단합니다. 완료 기준: 18개 명령 모두 키 바인딩이 문서화되어 있습니다.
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

## P4. 다음 단계 (v1.6 이후)

아래 항목은 [조사 문서](design/roadmap-next-research.md)의 제안(ID A1~I3)을 옮긴 것입니다. 문제, 근거, 위험, 의존 파일은 조사 문서에 있습니다. 모두 제안이며 메인테이너 질문(조사 문서 9절)에 대한 답에 따라 바뀝니다. `[GFI]`는 good first issue 후보입니다.

### A. 일상 작업 흐름

- [x] **A1. `gito sync` (M)**: fetch, `pull --ff-only`, push를 한 화면에서 처리하고 ahead/behind를 보여 줍니다. v1.6에는 강제 push를 넣지 않았고, v1.9에서 `--force-with-lease=<ref>:<기대 해시>`와 브랜치 이름 직접 입력 확인으로만 추가했습니다(B2, B4는 완료). 완료 기준: 자동 merge 없이 세 동작이 동작하고 테스트가 있습니다. (강제 push 완료: 갈라졌을 때 `P`, 덮어쓸 원격 커밋 목록 표시, 화면에 보인 원격 해시를 lease 기대값으로 사용, main·master·기본 브랜치는 한 번 더 확인, `protected_branches`는 거부. 2027-01-01에 v1.7에서 v1.8로, 2027-01-02에 v1.9로 옮겼음)
- [ ] **A2. `gito merge` (M)**: 브랜치를 골라 merge하고 `--no-ff`, abort, continue를 지원하며 충돌은 기존 충돌 도우미로 넘깁니다. 완료 기준: 충돌 있는 merge를 TUI 안에서 끝낼 수 있습니다.
- [ ] **A3. 로그에서 amend와 fixup (M)**: 선택한 커밋에 `commit --fixup`을 만들고 HEAD를 reword합니다. 완료 기준: 로그 화면에서 fixup 커밋을 만들고 rebase 화면에서 autosquash할 수 있습니다.
- [ ] **A4. rebase 화면의 빈틈 (M)**: 순서 변경(K/J)과 reword, drop, squash, fixup은 이미 지원하며, 빠진 것은 `edit`뿐입니다. `edit`를 넣을지 먼저 정하고(A2의 continue 흐름과 겹침), 넣으면 테스트와 함께 추가합니다. 완료 기준: `edit` 지원 여부가 결정되고 필요하면 구현됩니다.
- [ ] **A5. `gito bisect` (M)**: start, good, bad, skip, reset과 현재 상태 표시. 완료 기준: 안전하게 reset할 수 있습니다.
- [ ] **A6. 서브모듈 (S 후 M)**: 읽기 전용 상태 목록을 먼저, 이어서 확인을 거친 update와 init. 완료 기준: 상태 목록이 화면에 나옵니다.
- [x] **A7. 로그 검색 확장 (S)** `[GFI]`: pickaxe(`-S`, `-G`), 작성자와 날짜 필터, 파일 이력(`gito log -- path`). 완료 기준: 각 필터가 테스트로 고정됩니다.
- [ ] **A8. sparse-checkout과 worktree 부가 기능 (S 또는 M)**: sparse worktree 생성 옵션. 우선순위 낮음. 완료 기준: 옵션으로 만든 worktree가 sparse 상태입니다.
- [x] **A9. `gito log`에 병합과 구조 정보 표시 (L, 네 단계로 나눔)**: 오너 요청(2027-01-01). 지금 `gito log`는 HEAD에서 닿는 커밋을 짧은 해시, 날짜, 제목, 작성자로만 보여 주고(`internal/git/log.go`의 `logFormat`), 부모 정보와 브랜치·태그 장식이 없어 병합 커밋을 일반 커밋과 구별할 수 없습니다. 상세 화면은 `git show --stat -p`라서 병합 커밋이면 git 기본값인 결합 diff(`--cc`)만 나옵니다(`internal/git/git.go`의 `GetCommitDetail`). 이미 있는 `-S`, `-G`, `--author`, `--since`, `--until`, 경로 필터, `/` 검색, 500개 단위 페이지 읽기(A7, E1)는 그대로 두고 아래를 더합니다.
  1. 병합 표시와 장식 (S): 병합 커밋에 병합 표식과 부모 수를 붙이고, 제목(`Merge branch 'x'`, `Merge pull request #n from …`)에서 병합된 브랜치 이름을 읽어 보여 줍니다. 커밋 줄에 브랜치, 태그, HEAD 장식을 붙입니다(`%P`와 `%D`를 `logFormat`에 추가).
  2. 병합 필터 (S): 병합만 보기와 병합 제외를 git의 `--merges`, `--no-merges`와 같은 이름의 옵션으로 받고, 화면 안에서도 키로 바꿉니다. 기존 필터, 검색, 페이지 읽기와 함께 동작해야 합니다.
  3. 그래프 보기 토글 (M): log 화면 안에서 키 하나로 그래프 레인을 켜고 끕니다. 레인 계산은 #90의 `internal/graph`를 재사용하고 따로 만들지 않습니다. 그래프를 켜면 `--topo-order`로 다시 읽어야 하고, 경로 필터가 있으면 git이 단순화한 부모(`--parents`)로 그려야 하므로 그 동작을 테스트로 고정합니다. #90 병합 뒤에 시작합니다.
  4. 부모별 diff (S 또는 M): 병합 커밋 상세에서 결합 diff 대신 "첫째 부모 대비", "둘째 부모 대비" 등 부모를 골라 diff를 봅니다(`git diff <부모> <커밋>`, 해시는 `--end-of-options` 뒤에 둡니다).

  `gito graph`와의 역할 구분: `gito graph`는 HEAD, 모든 로컬 브랜치, 태그를 한 번에 그려 저장소 전체 구조를 보는 화면입니다. `gito log`는 지금처럼 필터와 검색 중심의 목록으로 남고, 병합 표시, 장식, 켜고 끌 수 있는 그래프로 구조 정보를 더할 뿐입니다. 그래서 log의 그래프는 기본으로 꺼 두고, 전체 브랜치를 읽는 옵션은 log에 넣지 않습니다. 완료 기준: 병합 커밋이 표식, 부모 수, 병합된 브랜치 이름과 함께 보이고, 장식, 병합 필터, 그래프 토글, 부모별 diff가 각각 `internal/ui/log_test.go`와 `internal/git/log_test.go`의 테스트로 고정되고, `docs/commands.md`의 log 절에 키와 옵션이 있습니다. (네 단계 모두 완료: `--merges`/`--no-merges`와 `m` 병합 필터, `t` 그래프 토글, 병합 상세의 `p` 부모 선택. [commands.md](commands.md#log))

### B. 안전과 복구

- [ ] **B1. 파괴적 동작 전 백업 ref (M)**: discard, hard reset, `branch -D`, stash drop 전에 `refs/gito/backup/`에 ref를 남기고 `gito undo`에서 보여 줍니다. 완료 기준: 각 동작 뒤 백업에서 복구할 수 있습니다.
- [x] **B2. 보호 브랜치 (S)** `[GFI]`: 설정의 `protected_branches`에 있는 브랜치는 삭제와 강제 push를 막습니다. 완료 기준: 막힌 동작이 안내 메시지와 함께 테스트됩니다. (삭제 방지 완료, A1 강제 push도 같은 설정으로 거부합니다)
- [ ] **B3. `gito doctor` (S)** `[GFI]`: git 버전, 저장소 상태, 설정 검증, 훅 신뢰, 터미널 기능을 점검합니다. 완료 기준: 문제마다 한 줄 해결 안내가 나옵니다.
- [x] **B4. 확인 절차 점검 (S)** `[GFI]`: 파괴적 동작 전체와 확인 여부를 표로 만들고 빠진 곳을 고칩니다. 완료 기준: 표와 테스트가 저장소에 있습니다. ([destructive-actions.md](destructive-actions.md))

### C. 호스팅 연동 (대시보드 제외)

- [x] **C1. PR 화면 `gito pr` (M)**: 사용자의 `gh`로 현재 브랜치 PR 상태(번호, 제목, 상태, 리뷰, 검사 요약), 내 PR과 리뷰 요청 받은 PR 목록, PR 체크아웃, 새 PR 만들기를 지원합니다. 완료 기준: `gh`가 없거나 로그인이 안 됐으면 안내만 하고, 원격을 바꾸는 동작은 `y` 확인을 받습니다. ([commands.md](commands.md#pr), #86)
- [ ] **C3. GitLab MR (`glab`) (M)**: C1과 같은 화면을 `glab`으로 지원합니다. 완료 기준: GitLab 저장소에서 같은 보기와 동작이 됩니다.
- [ ] **C2. 브라우저로 열기 (S)** `[GFI]`: 원격, 커밋, 브랜치, PR 페이지를 `o` 키로 엽니다. 완료 기준: 호스팅 URL로 올바르게 변환됩니다.

**호스팅 연동 결정 변경 (2026-12-31)**: 이전 결정은 "`gh`·`glab` 호출은 읽기 전용만, C1은 상태 표시만, PR 대시보드는 하지 않음"이었습니다([조사 문서](design/roadmap-next-research.md) 9절). 메인테이너가 PR #86을 승인하면서 다음과 같이 바꿨습니다.

- `gito pr` 명령으로 PR 보기, 체크아웃, 생성을 지원합니다.
- 원격을 바꾸거나 브랜치를 바꾸는 동작(`gh pr create`, `gh pr checkout`)은 항상 `y` 확인을 받습니다.
- 토큰은 gito가 읽거나 저장하지 않고 `gh`에 맡깁니다.
- 병합, 리뷰 제출, 코멘트는 아직 범위 밖입니다.

이유: 현재 브랜치의 PR을 보고, 리뷰할 PR로 옮기고, push한 브랜치의 PR을 여는 일은 gito를 떠나게 만드는 흔한 단계입니다. 인증과 API를 `gh`에 맡기면 토큰을 다루지 않고도 이 단계들을 넣을 수 있고, 확인 절차로 "기본값은 안전하게" 원칙을 지킬 수 있습니다.

### D. 사용자 정의

- [ ] **D1. 모든 화면의 키 설정 (L)**: 화면별 키 표와 화면별 충돌 감지. 화면 단위로 쪼개 진행합니다. 완료 기준: 화면마다 `keys`로 바꿀 수 있고 `docs/commands.md`에 표가 있습니다.
- [ ] **D2. 테마 (S 또는 M)**: `NO_COLOR`, 내장 팔레트(dark, light, high-contrast), 색 단위 덮어쓰기. 완료 기준: `NO_COLOR`가 있으면 색이 나오지 않습니다.
- [ ] **D3. 메뉴 사용자 정의와 별칭 (S)**: 메뉴 항목 숨김과 순서, `aliases`로 내장 하위 명령과 인자를 묶습니다. 완료 기준: 별칭이 `main.go` 디스패치에서 동작합니다.

### E. 대형 저장소 성능

- [ ] **E1. 로그 페이지 나누기와 지연 로딩 (M)**: untracked 파일 수 제한, git 타임아웃과 취소, 10만 커밋 저장소 생성 스크립트로 벤치마크. 완료 기준: 큰 저장소에서 첫 화면이 빠르게 뜹니다. (로그 페이지 나누기와 검색 취소는 완료, 나머지는 남음)

### F. 접근성

- [ ] **F1. 비TTY와 `--plain` 출력 (M)**: 목록 명령의 plain 출력, `NO_COLOR`, 색에만 의존한 의미 점검, 좁은 터미널 동작. 완료 기준: 파이프 출력이 깨지지 않습니다.

### G. AI

- [ ] **G1. diff 전송 전 비밀 값 가리기와 크기 제한 (S 또는 M)**: 비밀 값처럼 보이는 문자열을 가리고 diff 크기를 제한하며 보낼 내용을 미리 보여 줍니다. 안전 문제라 가장 먼저 다룹니다. 완료 기준: 가린 결과가 테스트로 고정됩니다. (가리기와 크기 제한은 완료, 보낼 내용 미리 보기 화면은 후속 작업)
- [ ] **G2. 로컬 모델 문서 (S)** `[GFI]`: `docs/ai-commit.md`에 Ollama와 LM Studio 예시가 이미 있으므로 Ollama 전용 절, 모델 선택, 문제 해결 안내로 확장합니다. 코드 변경 없음. 완료 기준: 예시대로 설정해 동작하고 문제 해결 절이 있습니다.
- [ ] **G3. `gito changelog` 또는 PR 설명 초안 (M)**: Conventional Commits 범위에서 초안을 만듭니다(AI는 선택). "현재 상태"의 CHANGELOG 수동 동기화 문제도 줄입니다. 완료 기준: 범위를 주면 초안이 출력됩니다. (PR 설명 초안은 `gito pr` 양식의 `ctrl+g`로 완료, `gito changelog`는 남음)

### H. 플러그인과 훅

- [ ] **H1. `gito hooks trust|untrust` (S 또는 M)**: 신뢰 해시 범위와 함께 정합니다. 완료 기준: 하위 명령으로 신뢰를 추가하고 해제할 수 있습니다.
- [ ] **H2. 훅 이벤트 (L)**: commit, sync 전후 이벤트. sync와 merge가 들어온 뒤에 설계 문서를 먼저 씁니다. 완료 기준: 승인된 설계 문서.

### I. 배포와 문서

- [ ] **I1. #43~#46 마무리 (M)**: Scoop, AUR, nix, winget. 외부 계정이 필요합니다. 완료 기준: 채널마다 설치 방법이 README에 있습니다.
- [ ] **I2. man 페이지와 셸 자동완성 점검 (S)** `[GFI]`: `completion.go`의 fish, powershell 확인과 man 페이지. 완료 기준: 각 셸에서 자동완성이 동작합니다.
- [ ] **I3. 문서 (S)**: 새 명령별 가이드, FAQ, "gito vs lazygit" 짧은 비교. 완료 기준: 새 명령마다 `docs/` 가이드가 있습니다.

### 알려진 한계 해소

1. 키 설정이 메뉴 화면에만 있음: D1로 화면별 키 표를 둡니다 (L, 화면별로 쪼갬).
2. stash push가 untracked 파일을 다루지 못함: `internal/git/stashpush.go`에 `-u` 처리와 확인 추가 (S) (완료).
3. 메뉴 항목 18개, 숫자 단축키 10개: 두 자리 입력, 문자 단축키, `/` 필터 중 선택 (S 또는 M).
4. 마지막 커밋 유형을 설정에서 지울 수 없음: 지우기를 허용하고 비면 기본값으로 대체 (S, `[GFI]`). (완료)
5. 설정 화면에서 `ctrl+c`가 저장 확인 없이 종료함: esc/q의 확인 재사용 (S, `[GFI]`). (완료)
6. `gito hooks trust` 하위 명령 없음: H1.
7. 신뢰 해시가 hooks 섹션만 포함함: `hooks_policy` 포함 여부 결정 (M). 포함하면 기존 신뢰가 한 번 무효가 되므로 유지보수자와 상의합니다.

### 우선순위

1. 한계 4, 5, 2와 G1: 작고 바로 느끼는 문제이며 G1은 안전 문제입니다.
2. A1 sync: 비교 대상 도구가 모두 제공하는 흔한 동작이 없습니다.
3. B2, B4(완료)와 A1의 강제 push(완료): 강제 push는 v1.9에 나갑니다.
4. H1과 한계 6, 7: 훅 신뢰 CLI와 해시.
5. A2 merge와 A9 log 병합 표시: 병합을 만드는 일과 보는 일을 함께 다룹니다. A9는 1, 2단계(S)를 먼저 하고, 3단계는 #90 병합 뒤에 합니다.
6. D1과 한계 3: 가장 큰 L 항목이라 화면별로 나눕니다.
7. A3, A4: amend, fixup, rebase 빈틈.
8. B1, B3, F1, D2: 백업 ref, doctor, 접근성, 테마.
9. C1(완료), C2, C3: 호스팅 연동.
10. A5, A6, A7, E1, G3.
11. I1: 외부 계정이 필요해 코드와 별개로 추적합니다.

A7, I2는 작아서 순서와 별개로 마일스톤에 묶었습니다. A7은 v1.6에 나갔고 I2는 v1.8을 거쳐 v1.9로 옮겼습니다. 자세한 이유는 조사 문서 8절에 있습니다.

### 하지 않을 일

- gh-dash 같은 이슈/PR 대시보드. `gito pr`은 보기, 체크아웃, 생성만 하며 PR 병합, 리뷰 제출, 코멘트, 이슈 관리는 지금 범위 밖입니다 (2026-12-31 결정 변경 참고)
- 원격 측정이나 사용 통계
- 동적 플러그인 로딩 (외부 명령 훅으로 충분)
- go-git이나 libgit2로 git 실행 교체
- ours/theirs/hunk 이상의 내장 3-way merge 편집기
- 상시 백그라운드 데몬과 자동 fetch
- 호스팅 토큰 저장 (`gh`, `glab`에 맡김)
- 확인 없이 git 명령을 실행하거나 커밋하는 AI
- lazygit식 마우스 중심 다중 패널 UI
- 지금 문서 사이트를 만드는 것

## 마일스톤

v1.8.0이 최신 릴리스이며 다음 버전은 v1.9부터입니다. 아래 기준은 제안이며 진행하면서 조정합니다.

| 버전 | 목표 | 완료 기준 |
| --- | --- | --- |
| v1.5 | 품질 기반 | P0의 UI 테스트 확대 중 절반 이상, CI 커버리지 리포트, Windows CI, CHANGELOG 도입 |
| v1.6 | 채택 확대와 알려진 한계 | 데모 갱신(완료), 알려진 한계 2, 4, 5 수정(완료), G1 가리기(완료, 미리 보기 제외), `gito config`(완료), A1 sync(완료, 강제 push 제외) |
| v1.7 | 안전과 훅 | B2(완료), B4(완료), A7(완료). 2027-01-01에 v1.7.0으로 출시했고 C1 `gito pr`과 의존성 보안 수정이 함께 나갔습니다. 남은 항목은 v1.8로 옮겼습니다(아래 참고) |
| v1.8 | 이력 구조 보기 | `gito graph`(#90, 완료), A9 log 병합 표시(오너 요청, 완료). 2027-01-02에 v1.8.0으로 출시했습니다. 남은 항목은 v1.9로 옮겼습니다(아래 참고) |
| v1.9 | 안전과 훅(v1.7에서 v1.8을 거쳐 옮김), 워크플로 확장 | A1 강제 push(완료), H1과 신뢰 해시 결정, I2, 남은 P1(패키지 채널 최소 2개 추가, v1.6부터 옮겨 옴), A2 merge, A3, A4, B1, B3, C2 |
| v2.0 | 확장성과 완성도 | D1 모든 화면 키, 한계 3 메뉴, F1과 D2, C1(완료), A5, E1. 모든 명령의 UI 테스트(완료). 설정 파일이나 명령 동작이 호환되지 않게 바뀔 때(예: 신뢰 해시 범위)만 메이저 버전을 올립니다 |

**v1.7 범위 변경 (2027-01-01)**: 메인테이너가 v1.7.0을 바로 출시하기로 하면서, v1.7에 남아 있던 A1 강제 push, H1과 신뢰 해시 결정, I2, 패키지 채널 추가를 v1.8로 옮겼습니다. 이유: golang.org/x/text 보안 수정(GHSA-jpjm-c3r5-q96r)과 `gito pr`이 준비됐고, 남은 항목이 끝날 때까지 보안 수정의 배포를 미루지 않기 위해서입니다.

**v1.8 항목 추가 (2027-01-01, 오너 요청)**: 오너 요청으로 A9(`gito log`에 병합과 구조 정보 표시)를 v1.8에 넣었습니다. 지금 log에서는 병합 커밋을 알아볼 수 없고, #90의 `internal/graph`로 레인 계산을 다시 쓸 수 있게 되기 때문입니다. 전체 구조는 `gito graph`, 필터와 검색은 `gito log`라는 역할 구분은 유지합니다.

**v1.8 범위 변경 (2027-01-02)**: 오너가 v1.8.0을 바로 출시하기로 하면서, v1.8에 남아 있던 A1 강제 push, H1과 신뢰 해시 결정, I2, 패키지 채널 추가, A2, A3, A4, B1, B3, C2를 v1.9로 옮겼습니다. v1.8.0에는 완료된 `gito graph`(#90)와 A9(#93)만 나갑니다. 이유: 두 기능이 준비됐고, 남은 항목이 끝날 때까지 배포를 미루지 않기 위해서입니다.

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
