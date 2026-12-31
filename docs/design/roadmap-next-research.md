# 조사: 다음 로드맵 단계

상태: 초안 (유지보수자 검토 일부 반영: 9절의 결정 사항 4건 확정, 질문 4건 남음). 이 문서는 [ROADMAP](../ROADMAP.md)의 다음 단계를 정하기 위한 조사 노트이며, 여기 적힌 제안은 아직 이슈로 올리지 않았습니다.

## 1. 자료 수집의 한계 (먼저 읽을 것)

이 문서를 작성한 환경에는 외부 네트워크가 없어 github.com, 문서 사이트, 패키지 레지스트리에 접속하지 못했습니다. 따라서 아래 모든 외부 프로젝트 정보는 **웹 페이지를 가져와 확인한 것이 아닙니다.** 작성자가 이미 알고 있는 각 프로젝트의 공개 문서 내용을 거친 수준으로 요약한 것입니다.

- 외부 프로젝트의 기능 설명은 큰 줄기만 적었고, 버전 번호, 키 바인딩, 인용문은 적지 않았습니다.
- 10절의 링크는 "확인에 쓸 참고 링크"이지 "확인을 마친 출처"가 아닙니다.
- 이 문서의 비교를 근거로 이슈를 올리기 전에, 해당 항목의 링크를 열어 내용을 다시 확인해야 합니다.
- 반면 gito 저장소에 대한 설명(파일 경로, 함수 이름, 줄 번호)은 이 저장소를 직접 읽고 확인한 것입니다. 줄 번호는 코드가 바뀌면 어긋날 수 있습니다.

## 2. 조사 방법

1. 저장소의 현재 상태를 읽어 확인했습니다: `main.go`의 `dispatch`, `internal/ui/menu.go`의 `MenuItems`, `internal/git`의 함수 목록, `internal/config/keys.go`, `internal/hooks/trust.go`, `internal/ui/config.go`.
2. 비슷한 도구가 제공하는 기능을 거친 수준으로 정리하고, gito에 없는 것과 gito의 정체성(작은 서브커맨드, 안전한 기본값, 단일 정적 바이너리)에 맞는지를 따졌습니다.
3. 제안마다 문제, 사용자 가치, 크기(S/M/L), 위험, 의존 파일, 완료 기준, 우선순위, good first issue 여부를 적었습니다.
4. 맞지 않는 방향은 이유와 함께 "하지 않을 것"(7절)에 남겼습니다.

### 저장소에서 확인한 사실

- 서브커맨드는 18개(`main.go`의 `dispatch`에 있는 case 수이며 `help`, `version`, `menu`, `completion`은 세지 않음)이고 메뉴 항목(`MenuItems`)은 16개입니다. 숫자 단축키는 1~9, 0만 있어 10개까지만 닿습니다.
- `internal/git`에는 `Fetch`(`git.go:538`), `GetAheadBehind`(`git.go:517`), `CommitAmend`(`git.go:81`), `DeleteBranch`(`git.go:130`), `DiscardFile`(`git.go:237`), `StashDrop`(`git.go:318`), `PushTag`(`git.go:438`)가 있고, `rebase.go`(reword, drop, squash, fixup), `stashpush.go`, `conflict*.go`, `worktree.go`, `undo.go`가 있습니다.
- push, pull, merge, bisect, submodule을 감싼 함수는 없습니다. 원격으로 보내는 동작은 태그 push뿐입니다(`internal/ui/tag.go`에서 호출).
- 키 설정(`internal/config/keys.go`)이 지원하는 화면은 `ScreenMenu`("menu") 하나입니다.
- `internal/ui/config.go`는 `ctrl+c`를 127, 138, 190, 254줄 부근에서 처리합니다.
- `internal/hooks/trust.go`의 `HooksHash`는 `hooks` 섹션만 해시합니다. `TrustStore`에는 `Trust`, `Untrust`, `IsTrusted`가 있고, `gito hooks`에는 trust를 다루는 CLI 하위 명령이 없습니다(허용은 `internal/ui/hooks.go`의 화면에서 합니다).
- `internal/style/style.go`에 `SetTheme`은 있으나 `NO_COLOR` 처리는 찾지 못했습니다.
- AI는 `internal/ai`의 `Provider` 인터페이스(`provider.go`), `openai.go`, `orcarouter.go`로 구성되고, 전송할 diff는 `internal/git/ai.go`가 만듭니다.
- 영문 로드맵(`ROADMAP.en.md`)에는 한국어 로드맵에서 체크된 두 항목(Conventional Commits 검사, 번역 가이드)이 체크되지 않은 채로 남아 있습니다. 한국어 문서가 기준이므로 영문을 맞춰야 합니다(후속 작업).

## 3. 비슷한 도구와 비교

아래 내용은 1절의 한계가 적용되는 거친 요약입니다.

| 도구 | 하는 일(거친 수준) | gito에 없는 것 | gito 정체성과의 적합도 |
| --- | --- | --- | --- |
| lazygit | 다중 패널 git TUI. 대화형 rebase, bisect, 서브모듈 보기, 사용자 정의 명령 등을 갖춤 | 동기화(push/pull), merge, bisect, 서브모듈, 화면별 키 설정 | 기능 폭은 따라가지 않음. 안전한 일상 작업(sync, merge)과 화면별 키 설정만 선별 채택 |
| tig | 읽기 중심 저장소 브라우저. 로그, blame, 트리, 스테이징 보기 | 로그 검색 필터, 파일 이력 | 읽기 기능(검색, 파일 이력)은 적합 |
| gitui | Rust로 만든 빠른 git TUI. 큰 저장소에서의 속도를 강조 | 대형 저장소 성능 점검 | 성능 기준선을 세우는 참고로만 사용 |
| git-cliff | 커밋 기록에서 변경 내역(changelog)을 생성하는 CLI | changelog나 PR 설명 초안 | 작고 템플릿 없는 형태로 G3에서 일부만 채택 |
| gh-dash | 터미널 PR/이슈 대시보드(GitHub 연동) | 호스팅 연동 | 대시보드는 범위 밖. 읽기 전용 상태 표시만 C1로 검토 |
| git-absorb | 스테이징한 변경을 알맞은 이전 커밋의 fixup으로 자동 배정 | 로그에서 fixup 만들기 | 자동 배정은 하지 않고, 선택한 커밋에 fixup을 만드는 A3만 채택 |
| git-branchless | undo, 커밋 이동, 스택 작업을 위한 git 확장 | 스택 기반 작업 흐름 | 범위가 큼. gito에는 이미 `undo`가 있어 별도 채택 없음 |
| delta | diff를 보기 좋게 그려 주는 페이저 | 구문 강조 diff | 페이저 역할은 gito 밖. 접근성(F1)의 색 규칙만 참고 |

## 4. 제안 목록

형식: ID, 문제, 가치, 크기, 위험, 의존(파일 경로), 완료 기준, 우선순위(8절의 순위), good first issue 여부.

### A. 일상 작업 흐름

**A1. `gito sync`** (크기 M, 순위 2)
- 문제: fetch 래퍼는 있지만 pull과 push가 없어, 가장 자주 쓰는 동기화 동작을 gito 밖에서 해야 합니다.
- 가치: fetch, `pull --ff-only`, push를 한 화면에서 앞섬/뒤처짐 수치와 함께 처리합니다.
- 위험: 원격을 바꾸는 첫 동작입니다. 자동 merge는 하지 않습니다. v1.6의 sync에는 강제 push를 넣지 않습니다. 강제 push는 보호 브랜치(B2)와 확인 점검(B4)이 나가는 v1.7에서 `--force-with-lease`와 직접 입력하는 확인으로만 추가합니다.
- 의존: `internal/git/git.go`(`Fetch`, `GetAheadBehind`, `PushTag`), `internal/ui/remote.go`, `internal/ui/tag.go`.
- 완료 기준: fast-forward가 되지 않으면 pull은 거절하고 이유를 보여 줍니다. 임시 원격 저장소를 쓰는 git 래퍼 테스트와 UI 테스트가 있습니다.
- good first issue: 아니요.

**A2. `gito merge`** (크기 M, 순위 5)
- 문제: 충돌 도우미는 있으나 merge를 시작하는 화면이 없어 흐름이 끊깁니다.
- 가치: 브랜치를 골라 merge하고(`--no-ff` 옵션), 중단과 계속을 지원하며, 충돌은 기존 충돌 도우미로 넘깁니다.
- 위험: 메뉴 항목이 17개가 되어 숫자 단축키 한계(알려진 한계 3)가 더 두드러집니다.
- 의존: `internal/git/conflict.go`, `internal/ui/conflict.go`, `internal/git/rebase.go`의 진행 상태 감지.
- 완료 기준: 충돌 없는 merge, 충돌 후 해결과 계속, 중단이 테스트로 고정됩니다.
- good first issue: 아니요.

**A3. 로그에서 amend와 fixup** (크기 M, 순위 7)
- 문제: HEAD 수정(`CommitAmend`)은 있으나 과거 커밋에 대한 fixup을 만들 수 없습니다.
- 가치: 선택한 커밋에 `commit --fixup`을 만들고, 필요하면 rebase 화면으로 autosquash를 이어 갑니다. HEAD reword도 지원합니다.
- 위험: 기록을 다시 쓰는 동작이므로 확인과 undo 안내가 필요합니다.
- 의존: `internal/git/git.go`(`CommitAmend`), `internal/git/rebase.go`, `internal/ui/log.go`.
- 완료 기준: 선택한 커밋에 대한 fixup 커밋이 만들어지고 autosquash로 합쳐지는 것을 테스트합니다.
- good first issue: 아니요.

**A4. rebase 화면의 빈틈** (크기 M, 순위 7)
- 문제: rebase 화면은 이미 순서 바꾸기(K/J, shift/ctrl+위아래)와 reword, drop, squash, fixup을 지원합니다. 지원하지 않는 것은 `edit`뿐이며, 의도적인 제외인지 확인된 바 없습니다.
- 가치: `edit`를 넣을지 정하고, 넣는다면 대화형 rebase의 기본 동작이 갖춰집니다.
- 위험: git의 `edit`는 rebase를 멈추고 수동 수정을 요구하므로 A2의 conflict/continue 흐름과 겹칩니다. 범위가 불명확하면 "빈틈 확인"만 하고 끝낼 수 있습니다.
- 의존: `internal/git/rebase.go`, `internal/ui/rebase.go`.
- 완료 기준: `edit` 지원 여부가 결정되고, 지원하기로 하면 테스트와 함께 추가됩니다.
- good first issue: 아니요.

**A5. `gito bisect`** (크기 M, 순위 10)
- 문제: 회귀 원인 커밋을 찾는 데 터미널에서 `git bisect`를 직접 써야 합니다.
- 가치: start, good, bad, skip, reset을 현재 상태가 보이는 화면으로 제공합니다.
- 위험: 진행 중 상태를 잃지 않도록 안전한 reset이 필요합니다.
- 의존: 새 `internal/git/bisect.go`, 새 UI 모델, `MenuItems`.
- 완료 기준: 작은 테스트 저장소에서 원인 커밋을 찾고 reset으로 원래 브랜치로 돌아옵니다.
- good first issue: 아니요.

**A6. 서브모듈** (크기 S 후 M, 순위 10)
- 문제: 서브모듈 상태를 볼 화면이 없습니다.
- 가치: 먼저 읽기 전용 상태 목록, 이후 확인을 거치는 update와 init.
- 위험: 중첩 서브모듈과 인증이 필요한 원격에서의 동작.
- 의존: 새 `internal/git` 함수와 UI.
- 완료 기준: 읽기 전용 목록이 서브모듈이 있는 저장소와 없는 저장소 모두에서 동작합니다.
- good first issue: 읽기 전용 단계만 해당.

**A7. 로그 검색** (크기 S, 순위 10)
- 문제: 로그에서 변경 내용(pickaxe `-S`/`-G`), 작성자, 날짜, 파일 이력으로 좁힐 수 없습니다.
- 가치: `gito log -- path` 같은 파일 이력과 필터를 제공합니다.
- 위험: 옵션 주입을 막는 `--end-of-options` 규칙을 지켜야 합니다.
- 의존: `internal/ui/log.go`, `internal/git/log.go`.
- 완료 기준: 각 필터가 테스트 저장소에서 기대한 커밋만 돌려줍니다.
- good first issue: 예.

**A8. sparse-checkout과 worktree 부가 기능** (크기 S 또는 M, 우선순위 낮음)
- 문제: 큰 저장소에서 일부만 가져온 worktree를 만들 수 없습니다.
- 가치: worktree 생성 시 sparse 옵션을 제공합니다.
- 위험: 사용 빈도가 낮고 git 버전에 따라 동작이 다릅니다.
- 의존: `internal/git/worktree.go`, `internal/ui/worktree.go`.
- 완료 기준: sparse 옵션으로 만든 worktree에 지정한 경로만 나타납니다.
- good first issue: 아니요.

### B. 안전과 복구

**B1. 파괴적 동작 전 백업 ref** (크기 M, 순위 8)
- 문제: discard, hard reset, `branch -D`, stash drop은 되돌릴 방법이 제한적입니다.
- 가치: 동작 전에 `refs/gito/backup/` 아래에 백업 ref를 남기고 `gito undo`에서 목록으로 보여 줍니다.
- 위험: 작업 트리 변경은 ref로 담기 어렵습니다(stash 커밋 등 별도 방식 필요). ref가 쌓이는 문제.
- 의존: `internal/git/undo.go`, `git.go`의 `DiscardFile`(237), `DeleteBranch`(130), `StashDrop`(318).
- 완료 기준: 동작마다 백업이 생성되고 undo 화면에서 복원됩니다.
- good first issue: 아니요.

**B2. 보호 브랜치** (크기 S, 순위 3)
- 문제: 중요한 브랜치를 실수로 삭제하거나 강제 push할 수 있습니다.
- 가치: 설정의 `protected_branches`에 이름을 넣으면 삭제와 강제 push를 막습니다.
- 위험: 설정 스키마가 늘어납니다. 와일드카드 지원 여부를 정해야 합니다.
- 의존: `internal/config/config.go`, `internal/ui/branch.go`, A1.
- 완료 기준: 보호된 브랜치 삭제가 거절되고 이유가 표시됩니다.
- good first issue: 예.

**B3. `gito doctor`** (크기 S, 순위 8)
- 문제: 환경 문제를 진단할 방법이 없습니다.
- 가치: git 버전, 저장소 상태, 설정 검증, 훅 신뢰 상태, 터미널 기능을 한 번에 보여 줍니다.
- 위험: 점검 항목이 늘면 유지 부담이 생깁니다.
- 의존: `main.go`, `internal/config`, `internal/hooks`.
- 완료 기준: 정상과 비정상 환경에서의 출력이 테스트로 고정됩니다.
- good first issue: 예.

**B4. 확인 절차 점검** (크기 S, 순위 3)
- 문제: 파괴적 동작 중 어느 것이 확인을 거치는지 정리된 표가 없습니다.
- 가치: 모든 파괴적 동작을 표로 만들어 확인 여부를 점검하고 빠진 곳을 고칩니다.
- 위험: 확인이 늘면 흐름이 느려질 수 있어 되돌리기 어려운 동작에만 적용합니다.
- 의존: `internal/ui/*.go` 전반.
- 완료 기준: 표가 문서에 있고, 확인 없는 파괴적 동작은 0개이거나 사유가 적혀 있으며 테스트가 있습니다.
- good first issue: 예.

### C. 호스팅 연동 (대시보드 제외)

**C1. 읽기 전용 PR/MR 상태 표시** (크기 M, 순위 9)
- 문제: 현재 브랜치의 PR 상태를 보려면 gito를 떠나야 합니다.
- 가치: `gh`나 `glab`이 설치되어 있으면 상태 한 줄을 보여 줍니다. gito는 토큰을 저장하지 않습니다.
- 위험: 외부 명령 의존, 출력 형식 변화, 네트워크 지연(시간 제한 필요).
- 의존: 새 모듈, `internal/ui/status.go` 또는 `branch.go`.
- 완료 기준: 도구가 없으면 아무것도 표시하지 않고 오류도 없습니다.
- good first issue: 아니요.

**C2. 브라우저로 열기** (크기 S, 순위 9)
- 문제: 원격 저장소, 커밋, 브랜치, PR 페이지를 열려면 URL을 직접 만들어야 합니다.
- 가치: `o` 키로 해당 페이지를 기본 브라우저에서 엽니다.
- 위험: 원격 URL 형식이 호스트마다 다릅니다. 알 수 없으면 아무것도 하지 않습니다.
- 의존: `internal/git/repoinfo.go`, `internal/ui/log.go`, `branch.go`.
- 완료 기준: GitHub와 GitLab 형식의 원격 URL이 올바른 웹 주소로 바뀌는 단위 테스트가 있습니다.
- good first issue: 예.

### D. 사용자 정의

**D1. 모든 화면의 키 설정** (크기 L, 순위 6)
- 문제: 키 설정은 메뉴 화면 하나만 지원합니다(알려진 한계 1).
- 가치: 화면마다 키를 바꿀 수 있습니다.
- 위험: 화면 수가 많아 한 번에 하기 어렵습니다. 화면별로 나눠 여러 릴리스에 걸쳐 진행합니다.
- 의존: `internal/config/keys.go`, 각 `internal/ui/*.go`, `docs/commands.md`.
- 완료 기준: 화면마다 기본 키 표, 충돌 감지, 테스트가 있습니다.
- good first issue: 화면 하나씩 떼어 낸 하위 이슈는 해당될 수 있음.

**D2. 테마** (크기 S 또는 M, 순위 8)
- 문제: `NO_COLOR`를 따르지 않고 내장 팔레트도 제한적입니다.
- 가치: `NO_COLOR` 지원, 내장 팔레트(dark, light, high-contrast), 색 단위 재정의.
- 위험: 팔레트가 늘면 화면 점검 비용이 늘어납니다.
- 의존: `internal/style/style.go`(`SetTheme`), `internal/config`.
- 완료 기준: `NO_COLOR`가 설정되면 색 이스케이프가 출력에 없습니다.
- good first issue: `NO_COLOR` 부분만 해당.

**D3. 메뉴 사용자 정의와 별칭** (크기 S, 순위 6)
- 문제: 메뉴 항목을 숨기거나 순서를 바꿀 수 없습니다.
- 가치: 항목 숨김/순서와 `aliases`(내장 서브커맨드와 인자에 대한 별칭)를 설정으로 제공합니다.
- 위험: 별칭이 내장 명령 이름과 겹치지 않도록 검증해야 합니다.
- 의존: `internal/ui/menu.go`, `main.go`의 dispatch와 `isKnown`.
- 완료 기준: 별칭으로 내장 명령이 실행되고, 이름 충돌은 설정 오류로 알려 줍니다.
- good first issue: 아니요.

### E. 대형 저장소 성능

**E1. 로그 페이지 나누기와 지연 로딩** (크기 M, 순위 10)
- 문제: 커밋이 아주 많은 저장소에서 로그와 상태가 느릴 수 있습니다(측정 전이라 추정입니다).
- 가치: 로그를 나눠서 불러오고, status의 untracked 파일 수를 제한하고, git 실행에 시간 제한과 취소를 둡니다.
- 위험: 측정 없이 최적화하면 복잡도만 늘 수 있습니다.
- 의존: `internal/git/log.go`, `internal/ui/log.go`, `internal/git/git.go`의 `GetFileStatuses`.
- 완료 기준: 10만 커밋 저장소를 만드는 스크립트와 벤치마크가 있고, 기준선 대비 수치가 문서에 있습니다.
- good first issue: 벤치마크 스크립트만 해당.

### F. 접근성

**F1. 비TTY, `--plain`, 색에만 의존하지 않기** (크기 M, 순위 8)
- 문제: 목록 명령의 출력이 TUI 전제이고, 색만으로 의미를 전달하는 곳이 있을 수 있습니다(점검 필요).
- 가치: 비TTY와 `--plain` 출력, `NO_COLOR`, 색 의존 점검, 좁은 터미널 동작.
- 위험: 화면마다 별도 출력 경로가 생겨 유지 비용이 늘 수 있습니다.
- 의존: `main.go`, `internal/style`, `internal/ui/*.go`.
- 완료 기준: 목록 명령이 파이프로 연결되어도 읽을 수 있는 텍스트를 출력합니다.
- good first issue: 아니요.

### G. AI

**G1. diff 전송 전 비밀 값 가리기와 크기 제한** (크기 S 또는 M, 순위 1)
- 문제: 커밋 메시지 생성 시 diff가 제공자에게 그대로 전송됩니다. 비밀 값이 포함될 수 있어 안전 문제입니다.
- 가치: 비밀처럼 보이는 문자열을 가리고 diff 크기를 제한하며, 전송될 내용을 미리 보여 줍니다.
- 위험: 오탐과 미탐. 기본값은 켜는 것으로 결정했습니다(9절).
- 의존: `internal/git/ai.go`, `internal/ai/`, `docs/ai-commit.md`.
- 완료 기준: 알려진 비밀 패턴이 전송 본문에 없다는 테스트와, 전송 내용 미리보기 화면이 있습니다.
- good first issue: 아니요.

**G2. 로컬 모델 문서** (크기 S, 순위 가능한 한 빨리)
- 문제: `docs/ai-commit.md`의 "Other providers"에 Ollama와 LM Studio, `GITO_AI_BASE_URL` 예시가 이미 있습니다. 남은 빈틈은 Ollama 전용 절, 모델 선택, 문제 해결(연결 거부, 모델 없음) 안내입니다.
- 가치: 기존 문서를 확장하고 예시대로 동작하는지 검증합니다. 문서만 바꿉니다.
- 위험: 외부 도구의 설정은 바뀔 수 있어 예시는 일반적인 형태로만 적습니다.
- 의존: `internal/ai/openai.go`, `docs/ai-commit.md`.
- 완료 기준: 확장된 문서의 예시대로 로컬 모델에 연결되고, 문제 해결 절이 있습니다.
- good first issue: 예.

**G3. `gito changelog` 또는 PR 설명 초안** (크기 M, 순위 10)
- 문제: 로드맵의 "현재 상태"에 적힌 대로 릴리스 노트와 `CHANGELOG.md`를 손으로 맞춥니다.
- 가치: Conventional Commits 범위에서 템플릿 없이 초안을 만듭니다. AI는 선택 사항입니다.
- 위험: 커밋 형식이 지켜지지 않은 저장소에서는 결과가 빈약합니다.
- 의존: `internal/git/log.go`, `internal/commitlint`.
- 완료 기준: 두 태그 사이의 커밋에서 유형별로 묶인 목록이 나옵니다.
- good first issue: 아니요.

### H. 플러그인과 훅

**H1. `gito hooks trust|untrust`** (크기 S 또는 M, 순위 4)
- 문제: 훅 신뢰 허용과 해제가 화면에서만 가능해 스크립트로 다룰 수 없습니다.
- 가치: CLI 하위 명령으로 허용과 해제를 지원하고, 해시 범위 결정(알려진 한계 7)과 함께 정리합니다.
- 위험: 비대화형 허용은 보안 모델을 약화시킬 수 있어 내용 표시와 명시적 확인이 필요합니다.
- 의존: `internal/hooks/trust.go`, `main.go`, [설계 문서](custom-hooks.md).
- 완료 기준: 허용, 해제, 상태 확인이 테스트로 고정됩니다.
- good first issue: 아니요.

**H2. 훅 이벤트(commit, sync 전후)** (크기 L, 순위 보류)
- 문제: 훅은 사용자가 메뉴에서 선택할 때만 실행되어 자동화에 쓸 수 없습니다.
- 가치: 이벤트에 걸리는 훅.
- 위험: 보안 모델과 맞닿아 있어 설계 문서가 먼저 필요합니다. 현재 설계 문서는 이를 비목표로 두고 있습니다.
- 의존: sync와 merge가 나온 뒤에 검토합니다.
- 완료 기준: 승인된 설계 문서.
- good first issue: 아니요.

### I. 배포와 문서

**I1. #42~#46 마무리** (크기 M, 순위 11)
- 문제: 데모 gif(vhs), Scoop, AUR, nix, winget이 미완입니다.
- 가치: 설치 경로가 늘어납니다.
- 위험: 외부 계정과 승인이 필요해 코드만으로 끝나지 않습니다.
- 의존: 외부 계정. 소유자를 정해야 합니다(9절).
- 완료 기준: 채널마다 README에 설치 방법이 있습니다.
- good first issue: 일부 가능.

**I2. man 페이지와 셸 자동완성 점검** (크기 S, 순위 4)
- 문제: man 페이지가 없고, fish와 powershell 자동완성이 제대로 동작하는지 확인되지 않았습니다.
- 가치: 설치 후 `man gito`와 자동완성을 쓸 수 있습니다.
- 위험: 서브커맨드가 늘 때마다 갱신해야 합니다.
- 의존: `completion.go`, `.goreleaser.yaml`.
- 완료 기준: 각 셸에서 서브커맨드 이름이 완성됩니다.
- good first issue: 예.

**I3. 문서** (크기 S, 순위 10)
- 문제: 새 명령에 대한 명령별 가이드와 FAQ가 없고, 다른 도구와의 위치 차이를 설명하는 글이 없습니다.
- 가치: 명령별 가이드, FAQ, "gito와 lazygit" 짧은 위치 설명 단락.
- 위험: 코드와 문서가 어긋나지 않도록 새 명령과 함께 갱신해야 합니다.
- 의존: `docs/commands.md`, `README.md`.
- 완료 기준: 새 명령마다 문서가 함께 들어옵니다.
- good first issue: 예.

## 5. 알려진 한계 수정 목록

| # | 한계 | 수정 방향 | 크기 | 비고 |
| --- | --- | --- | --- | --- |
| 1 | 키 설정이 메뉴 화면에만 있음 | D1: `internal/config/keys.go`에 화면별 표, 화면별 충돌 감지, `docs/commands.md` 표 | L | 화면별로 쪼갬 |
| 2 | stash push가 untracked 파일을 다루지 못함 | `internal/git/stashpush.go`에 `-u` 경로 처리, 확인 추가 | S | |
| 3 | 메뉴 항목 16개, 숫자 단축키는 10개 | 두 자리 입력, 문자 단축키, 또는 `/` 필터 중 선택 | S 또는 M | A2로 항목이 늘면 더 시급 |
| 4 | 마지막 커밋 유형을 설정에서 지울 수 없음 | 지우기를 허용하고 비면 기본값으로 대체한다고 안내 | S | good first issue |
| 5 | 설정 화면에서 `ctrl+c`가 저장 안 된 변경 확인 없이 종료함 | esc/q의 저장 확인을 재사용 | S | good first issue |
| 6 | `gito hooks trust` 하위 명령 없음 | H1 | S 또는 M | |
| 7 | 신뢰 해시가 hooks 섹션만 포함함 | `hooks_policy`를 해시에 포함할지 결정 | M | 포함하면 기존 신뢰가 한 번 무효가 됨. CHANGELOG에 알리고, 마이너 노트로 할지 메이저 올림으로 할지 유지보수자와 상의 |

## 6. 마일스톤 개정안

기존 행의 의미는 유지하고, v1.6과 v2.0을 고쳐 쓰고 v1.7과 v1.8을 추가하는 안입니다. 호환되지 않는 설정이나 동작 변경이 있을 때만 메이저 버전을 올린다는 기존 문단은 그대로 둡니다.

| 버전 | 제목 | 내용 |
| --- | --- | --- |
| v1.6 | 채택 확대와 알려진 한계 | 남은 P1(패키지 채널 2개 이상, 데모 갱신), 알려진 한계 2, 4, 5 수정, G1 가리기, `gito config`(완료), A1 sync(강제 push 제외) |
| v1.7 | 안전과 훅 | B2, B4, A1 강제 push, H1과 신뢰 해시 결정, A7, I2 |
| v1.8 | 워크플로 확장 | A2 merge, A3, A4, B1, B3, C2 |
| v2.0 | 확장성과 완성도 | D1 모든 화면 키, 한계 3 메뉴, F1과 D2, C1, A5, E1. 모든 명령의 UI 테스트(완료)와 호환되지 않는 설정 변경(신뢰 해시 범위)이 있을 때만 메이저 올림 |

## 7. 하지 않을 것

- **gh-dash 같은 이슈/PR 대시보드**: 표면적이 크고 토큰과 주기적 조회가 필요합니다. C1은 읽기 전용 상태 표시만 다룹니다.
- **원격 측정이나 사용 통계**: 로드맵의 지표 정책과 맞지 않습니다.
- **동적 플러그인 로딩(Lua, WASM, Go 플러그인)**: 단일 정적 바이너리와 보안 모델을 깹니다. 외부 명령 훅이 이미 같은 목적을 채웁니다.
- **git 실행을 go-git이나 libgit2로 교체**: 코드가 커지고 동작이 달라질 수 있으며, cgo는 정적 바이너리를 깹니다.
- **ours/theirs/hunk 이상의 내장 3-way merge 편집기**: 충돌 도우미의 범위는 [설계 문서](conflict-helper.md)에 정해져 있습니다.
- **상시 백그라운드 데몬과 자동 fetch**: 예상하지 못한 네트워크 사용을 만듭니다.
- **호스팅 토큰 저장**: `gh`와 `glab`에 맡깁니다.
- **확인 없이 git 명령을 실행하거나 커밋하는 AI**: 안전한 기본값 원칙에 어긋납니다.
- **lazygit식 마우스 중심 다중 패널 UI**: gito는 명령별 화면 구조를 유지합니다.
- **지금 문서 사이트를 만드는 것**: README와 `docs/`로 담기 어려울 만큼 문서가 늘면 다시 판단합니다.

## 8. 우선순위와 이유

1. 알려진 한계 4, 5, 2와 G1 AI 가리기. 작고 사용자가 바로 느끼는 문제이며 good first issue가 많습니다. G1은 안전 문제이므로 앞에 둡니다.
2. A1 sync. 비교 대상 도구가 모두 제공하는 가장 흔한 동작이 gito에 없습니다.
3. B2와 B4(보호 브랜치, 확인 점검). A1의 강제 push는 이들과 함께 v1.7에 나갑니다.
4. H1과 한계 6, 7(훅 신뢰 CLI와 해시).
5. A2 merge. 충돌 도우미 이야기를 완성합니다.
6. D1 모든 화면 키와 한계 3 메뉴 단축키. 가장 큰 L 항목이므로 화면별로 쪼갭니다.
7. A3 amend/fixup, A4 rebase 빈틈.
8. B1 백업 ref, B3 doctor, F1과 D2 접근성과 테마.
9. C1과 C2 호스팅 연동.
10. A5 bisect, A6 서브모듈, A7 검색, E1 성능, G3 changelog.
11. I1 외부 배포 항목. 코드와 별개로 추적합니다.

A7, I2는 크기가 작아 위 순서와 별개로 v1.7에 묶었습니다. 순위는 제안이며 유지보수자 의견에 따라 바뀝니다.

## 9. 결정 사항과 남은 질문

### 결정 사항

유지보수자가 아래 네 가지 질문에 권장안을 그대로 채택하기로 했습니다.

1. **push와 pull은 범위에 넣습니다.** 강제 push는 제외합니다. A1 `gito sync`는 먼저 fast-forward만 허용하는 방식(ff-only)으로 시작합니다.
2. **`gh`와 `glab` 호출을 허용합니다.** 읽기 전용 호출만 허용하며, 원격을 바꾸는 호출은 하지 않습니다. gito는 토큰을 저장하지 않습니다. (2026-12-31 변경: PR 체크아웃과 생성은 `y` 확인을 받는 조건으로 허용합니다. [ROADMAP](../ROADMAP.md)의 C절 참고)
3. **훅 신뢰 해시는 범위를 넓히지 않고 버전을 둡니다.** 새 해시 버전이 `hooks_policy`까지 덮습니다. 이전 버전 항목은 다시 허용하기 전까지 계속 동작합니다.
4. **AI diff 가리기는 기본으로 켭니다.** 전체 diff 전송은 사용자가 명시적으로 옵트인한 경우에만 허용합니다.

### 남은 질문

1. 이미 16개인 메뉴에 merge 항목을 추가할 가치가 있을까요(한계 3 참고)?
2. v2.0을 설정 비호환에만 연결할까요, 기능 묶음에도 연결할까요?
3. L 크기 항목(D1)을 화면별로 나눠 여러 릴리스에 걸쳐 진행해도 될까요?
4. #42~#46(vhs, Scoop, AUR, nix, winget)의 외부 계정은 누가 맡나요?

## 10. 참고 링크

1절에 적은 대로 아래 링크는 이 문서를 쓰는 환경에서 열어 보지 못했습니다. 이슈를 올리기 전에 직접 확인하세요.

- lazygit: <https://github.com/jesseduffield/lazygit> (docs/Config.md, docs/Custom_Command_Keybindings.md)
- tig: <https://github.com/jonas/tig>, <https://jonas.github.io/tig/doc/manual.html>
- gitui: <https://github.com/gitui-org/gitui>
- git-cliff: <https://git-cliff.org/docs/>
- gh-dash: <https://www.gh-dash.dev/>
- git-absorb: <https://github.com/tummychow/git-absorb>
- git-branchless: <https://github.com/arxanas/git-branchless>
- delta: <https://github.com/dandavison/delta>
- Conventional Commits: <https://www.conventionalcommits.org/>
- NO_COLOR: <https://no-color.org/>
- git 문서: <https://git-scm.com/docs> (git-bisect, git-submodule, git-maintenance, git-sparse-checkout, git-range-diff, `--force-with-lease`)
