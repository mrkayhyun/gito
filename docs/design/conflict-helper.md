# 설계: 충돌 해결 도우미

상태: 승인됨 (결정 사항은 아래 "결정 사항" 절 참고). 이 문서는 [ROADMAP](../ROADMAP.md)의 P2 항목 "충돌 해결 도우미 (L)"에 대한 설계안이며, 구현은 8절의 단계 순서대로 진행합니다.

## 1. 목표와 비목표

### 목표

- rebase, cherry-pick, merge 중 충돌이 난 파일을 한 화면에 모아 보여 줍니다.
- 충돌 hunk마다 ours, theirs, 둘 다(both) 중 하나를 키보드로 골라 해결합니다.
- 모든 충돌을 해결하면 `git add`와 `--continue`까지 TUI 안에서 끝냅니다. 중간에 `--abort`로 안전하게 빠져나올 수 있습니다.
- 로드맵 완료 기준: 단순한 충돌을 TUI 안에서 끝낼 수 있습니다.

### 비목표

- 3-way 병합 편집기나 임의 텍스트 편집 기능은 만들지 않습니다. 직접 편집이 필요하면 사용자가 `$EDITOR`로 파일을 고치고 gito로 돌아옵니다.
- 충돌 자동 해결(AI 포함)은 이번 범위가 아닙니다.
- 서브모듈 충돌, 모드(권한) 충돌, 심볼릭 링크 충돌은 해결하지 않고 "수동 해결 필요"로 표시만 합니다.
- rerere 설정은 건드리지 않습니다.

## 2. 사용자 스토리

1. rebase 도중 충돌이 나서 터미널에 `CONFLICT` 메시지만 남았을 때, `gito conflict`를 실행해 충돌 파일 목록을 보고 싶습니다.
2. 파일마다 충돌 hunk를 하나씩 보며 "내 변경 유지", "상대 변경 유지", "둘 다 유지"를 한 키로 고르고 싶습니다.
3. 어느 쪽이 내 커밋이고 어느 쪽이 대상 브랜치인지 헷갈리지 않도록, 현재 작업(rebase, cherry-pick, merge)에 맞는 라벨로 보고 싶습니다.
4. 한 파일을 모두 해결하면 스테이징되고, 전체가 끝나면 계속(continue)할지 물어 주기를 바랍니다.
5. 잘못 골랐거나 포기하고 싶을 때 abort로 작업 전 상태로 돌아가고 싶습니다.
6. 삭제/수정 충돌이나 바이너리 충돌은 TUI가 임의로 처리하지 않고 선택지를 분명히 보여 주기를 바랍니다.

## 3. 현재 코드 상태

아래는 저장소에서 읽어 확인한 내용입니다.

### git 계층 (`internal/git`)

- 충돌을 다루는 코드가 없습니다. `grep`으로 `conflict`를 찾으면 `internal/git/cherrypick.go`의 주석과 `internal/git/hunk.go`의 주석(충돌 diff는 평범한 텍스트 hunk로 표현할 수 없어 `Hunks`를 비웁니다)만 나옵니다.
- `internal/git/git.go`의 `GetFileStatuses()`는 `git status --porcelain=v1 -z`를 파싱합니다. `FileStatus`는 `Staged`, `Unstaged`, `Path`, `OldPath` 필드만 있고, 충돌 코드(`UU`, `AA`, `DD`, `AU`, `UA`, `DU`, `UD`)를 따로 구분하지 않습니다. `IsStaged()`는 `X`가 공백이나 `?`가 아니면 참이라서 `UU` 파일도 "스테이징됨"으로 취급될 수 있습니다.
- `internal/git/rebase.go`의 `RunInteractiveRebase`는 충돌이 나면 `rebaseStateExists()`로 `rebase-merge` 또는 `rebase-apply` 디렉터리를 확인한 뒤 곧바로 `git rebase --abort`를 실행합니다. 즉 지금은 충돌을 해결할 기회를 주지 않고 되돌립니다. 같은 파일의 `AbortRebase()`는 `git rebase --abort`만 실행합니다.
- `internal/git/cherrypick.go`의 `RunCherryPick`도 실패하면 `git cherry-pick --abort`로 자동 취소하고 "auto-aborted" 오류를 반환합니다. `internal/ui/cherrypick.go`(354행 근처)와 `internal/i18n/messages.go`의 `menu.cherrypick`가 이 동작을 사용자에게 안내합니다.
- 두 함수 모두 시작 전에 `git status --porcelain --untracked-files=no`로 작업 트리가 깨끗한지 확인합니다.
- `internal/git/stashpush.go`의 `runGit(dir, env, stdin, args...)`와 `outGit`은 `cmd.Dir`과 환경 변수, stdin을 지정해 git을 실행하는 헬퍼입니다. 새 코드가 재사용할 수 있습니다.
- 모든 git 호출은 `exec.Command("git", ...)` 인자 배열 방식이며, 사용자 입력 ref 앞에는 `--end-of-options`를 붙입니다. `internal/git/validate.go`의 `ValidateRefName`이 `-`로 시작하는 이름을 거부합니다. 경로를 넘길 때는 `git add --`처럼 `--`를 씁니다(`StageFile`).

### UI 계층 (`internal/ui`)

- 명령마다 Bubble Tea 모델 하나가 있고, `Run<Name>()`에서 `tea.NewProgram(m, tea.WithAltScreen())`로 실행합니다(예: `internal/ui/rebase.go:435`의 `RunRebase`, `internal/ui/status.go:482`의 `RunStatus`).
- `internal/ui/status.go`의 `statusModel`은 목록 창과 diff 창(`statusPane`), `viewport.Model`, 비동기 메시지(`statusEntriesMsg`, `statusDiffMsg` 등)로 구성되어 있어 충돌 화면의 구조 참고 대상입니다.
- 메뉴는 `internal/ui/menu.go`의 `MenuItems`가 단일 출처이고, `main.go`의 `isKnown`과 `printHelp`, 셸 자동완성(`completion.go`)이 이를 재사용합니다. 새 명령은 `MenuItems`에 항목을 추가하고 `main.go`의 `dispatch` switch에 case를 더하는 방식입니다. 현재 항목은 15개(`config` 포함)이고, 숫자 단축키는 1~9와 0(10번째)까지만 지원합니다(`menu.go`).
- 키 바인딩 사용자 정의(`internal/config/keys.go`)는 현재 `menu` 화면만 지원합니다(`defaultKeys`에 `ScreenMenu`만 있음). 충돌 화면의 키는 다른 명령 화면과 같이 하드코딩합니다.

### 설정과 i18n

- `internal/i18n/messages.go`에 en, ko, ja, zh 네 개의 맵이 있습니다. 새 메시지는 네 곳 모두에 추가해야 합니다(`internal/i18n/i18n_test.go`가 키 누락을 검사하는지는 구현 단계에서 확인합니다).
- 이 기능은 새 설정 항목이 필요하지 않습니다.

### 테스트

- `internal/git`의 테스트는 임시 저장소를 만들어 실제 git을 실행합니다. rebase 테스트는 Windows에서 건너뜁니다(`internal/git/rebase_test.go:186`, POSIX `cp` 시퀀스 에디터 의존). 일부 파일명 테스트도 Windows에서 건너뜁니다(`internal/git/status_test.go:13`).
- UI 테스트 헬퍼는 `internal/ui/uitest_test.go`에 있습니다.

## 4. 제안 UX

### 진입점

- 새 서브커맨드 `gito conflict`를 추가하고 `MenuItems`에 넣습니다. 메뉴 항목이 16개가 되므로 번호 단축키 범위(1~9, 0)를 넘는 항목은 숫자로 선택할 수 없습니다. 지금도 11번째 이후 항목은 그렇게 동작하므로 허용합니다.
- 충돌 상태가 없으면 "진행 중인 충돌이 없습니다"를 보여 주고 종료합니다.
- rebase 화면(`internal/ui/rebase.go`)과 cherry-pick 화면(`internal/ui/cherrypick.go`)은 충돌 시 자동 abort하는 대신 충돌 도우미로 넘어가는 선택지를 줍니다. 이 변화는 기존 동작 변경이므로 3단계(8절)에서 별도 PR로 다룹니다.

### 화면 구성

```
 충돌 해결  (rebase: 3/5 커밋 적용 중)
 ┌ 파일 ─────────────┐ ┌ src/app.go  hunk 2/3 ────────────────┐
 │ ✗ src/app.go   (3)│ │ <<<<<<< 내 변경 (HEAD: 대상 브랜치)  │
 │ ✓ README.md       │ │   a := 1                             │
 │ ! logo.png  바이너리│ │ ======= 적용 중인 커밋 abc1234        │
 └───────────────────┘ │   a := 2                             │
                       └──────────────────────────────────────┘
 o 내 쪽  t 상대 쪽  b 둘 다  n/p 다음/이전 hunk  tab 창 전환
 c 계속  A 중단(abort)  e 편집기  ? 도움말  q 닫기
```

### 키 바인딩 (제안)

| 키 | 동작 |
| --- | --- |
| `j`/`k`, `↑`/`↓` | 파일 또는 hunk 이동 |
| `tab` | 파일 창과 hunk 창 전환 |
| `o` | 현재 hunk를 "ours 라벨이 가리키는 쪽"으로 해결 |
| `t` | 현재 hunk를 "theirs 라벨이 가리키는 쪽"으로 해결 |
| `b` | 두 쪽 모두 유지(ours, theirs 순서) |
| `u` | 현재 hunk의 선택 취소(미해결로 되돌림) |
| `e` | `$GIT_EDITOR`, `$VISUAL`, `$EDITOR` 순으로 파일을 열어 직접 편집 (tea.ExecProcess로 TUI를 잠시 중단) |
| `w` | 해결된 파일을 작업 트리에 쓰고 `git add` |
| `c` | 모든 파일이 해결되었으면 continue 확인 후 실행 |
| `A` | abort 확인 후 실행 (대문자로 오입력을 줄임) |
| `q`/`esc` | 닫기. 진행 중인 rebase 등은 그대로 두고 TUI만 종료 |

키는 기존 화면의 관례(`internal/ui/status.go`, `internal/ui/rebase.go`)를 따라 확정합니다. 이 목록은 제안입니다.

### 라벨: ours와 theirs가 뒤바뀌는 문제

git의 `ours`/`theirs`는 작업에 따라 의미가 달라 사용자가 자주 혼동합니다. UI는 git 용어 대신 작업별 라벨을 병기합니다.

| 작업 | stage 2 (`ours`, 마커 위쪽 `HEAD`) | stage 3 (`theirs`, 마커 아래쪽) | 화면 라벨 제안 |
| --- | --- | --- | --- |
| merge | 현재 브랜치 | 합치려는 브랜치 | "현재 브랜치" / "가져온 브랜치" |
| cherry-pick | 현재 브랜치 | 가져오는 커밋 | "현재 브랜치" / "가져오는 커밋" |
| rebase (모든 backend) | 새 base 쪽(upstream, 이미 적용된 커밋 포함) | 지금 다시 적용 중인 내 커밋 | "base 쪽" / "내 커밋" |

rebase에서는 `ours`가 "내 작업"이 아니라 "내 커밋을 올려 놓는 대상"입니다. 그래서 `o`가 내 변경을 버리는 결과가 될 수 있고, 라벨 병기가 핵심입니다. 키는 "ours/theirs 순서"가 아니라 화면에 표시된 라벨 기준으로 동작하도록 하고, 내부적으로는 stage 번호(2, 3)에 매핑합니다.

작업 종류는 `git rev-parse --git-path`로 상태 파일을 확인해 판별합니다.

| 작업 | 판별 파일 | continue | abort |
| --- | --- | --- | --- |
| merge | `MERGE_HEAD` | `git merge --continue` (이미 병합 커밋을 만들 수 있으면 `git commit --no-edit`) | `git merge --abort` |
| cherry-pick | `CHERRY_PICK_HEAD` | `git cherry-pick --continue` | `git cherry-pick --abort` |
| rebase | `rebase-merge/` 또는 `rebase-apply/` (기존 `rebaseStateExists`와 같은 방식) | `git rebase --continue` | `git rebase --abort` (기존 `AbortRebase`) |
| revert | `REVERT_HEAD` | 1차 범위 밖(표시만 하고 안내) | 1차 범위 밖 |

continue 시에는 편집기가 뜨지 않도록 `GIT_EDITOR=true`를 환경 변수로 지정합니다. `RunInteractiveRebase`가 이미 같은 방식을 씁니다.

## 5. 데이터 모델과 git 명령

### 충돌 파일 감지

`git status --porcelain=v2 -z`를 사용합니다. 충돌 항목은 `u`로 시작하는 줄입니다.

```
u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
```

- `XY`는 `DD`, `AU`, `UD`, `UA`, `DU`, `AA`, `UU` 중 하나입니다.
- `m1 m2 m3`는 stage 1(공통 조상), 2(ours), 3(theirs)의 파일 모드입니다. `000000`이면 그 stage가 없다는 뜻이므로 삭제/수정 충돌 판별에 씁니다.
- `-z`를 쓰면 경로에 공백이나 개행이 있어도 안전합니다. 기존 `GetFileStatuses()`가 v1 형식을 쓰므로 v2 파서는 새 함수로 추가하고, 기존 함수는 바꾸지 않습니다. 대안으로 `git ls-files -u -z`도 가능합니다(10절 대안 참조).

```go
// internal/git/conflict.go (제안)
type ConflictKind int // BothModified, BothAdded, BothDeleted, DeletedByUs, DeletedByThem, AddedByUs, AddedByThem

type ConflictFile struct {
    Path   string
    Kind   ConflictKind
    Binary bool      // 아래 "바이너리" 참조
    Modes  [3]string // stage1..3 mode
}

type Operation int // OpNone, OpMerge, OpCherryPick, OpRebase, OpRevert

type ConflictState struct {
    Op       Operation
    Files    []ConflictFile
    Progress string // rebase: "3/5" (rebase-merge/msgnum, end)
}
func GetConflictState() (ConflictState, error)
```

### 충돌 마커 파싱

작업 트리 파일의 마커를 읽어 hunk 목록으로 만듭니다.

```
<<<<<<< HEAD
...ours...
||||||| base          (merge.conflictStyle=diff3 또는 zdiff3일 때만)
...base...
=======
...theirs...
>>>>>>> branch-or-commit
```

```go
type ConflictHunk struct {
    Ours, Base, Theirs []string
    OursLabel, TheirsLabel string
    StartLine, EndLine int
    Choice Choice // Unresolved, Ours, Theirs, Both
}
func ParseConflicts(content []byte) (segments []Segment, err error) // 평문 구간과 충돌 hunk의 교차 목록
```

파싱 규칙:

- 마커는 줄 맨 앞에서 정확히 7개 문자(`<`, `=`, `>`, `|`)이고 뒤에 공백이나 줄 끝이 오는 경우만 인정합니다. `merge.conflictMarkerSize`가 기본값(7)이 아닐 수 있으므로 `git check-attr conflict-marker-size -- <path>`로 확인하고, 다르면 해당 값을 씁니다.
- 줄 끝(CRLF)을 보존합니다. 파일을 `bytes`로 읽고 줄 분리 시 `\r\n`을 유지해, 해결 후 쓸 때 개행 문자가 바뀌지 않게 합니다.
- 마커가 짝이 맞지 않거나(열기만 있고 닫기 없음), 중첩되어 있으면 오류를 반환하고 해당 파일은 "수동 해결 필요"로 표시합니다. 추측해서 고치지 않습니다.
- 파일 안에 사용자 코드로서 마커와 같은 문자열이 있는 경우(예: 문서 파일)는 완전히 구분할 수 없습니다. 이 경우 `git ls-files -u`로 stage 1~3을 직접 읽어 비교하는 방식(`git show :2:path`, `git show :3:path`)으로 검증하는 옵션을 열어 둡니다(미결정 질문 Q3).

### hunk별 해결과 파일 쓰기

- 해결은 메모리에서 hunk마다 `Choice`를 정하고, 모든 hunk가 해결되면 마커 구간을 선택 결과로 치환해 파일 전체를 다시 씁니다.
- `Both`는 ours 다음에 theirs 순서로 이어 붙입니다. 라벨이 아닌 stage 번호 순서(2, 3)를 고정합니다.
- 쓰기는 `internal/config/save.go`의 `atomicWrite`처럼 임시 파일에 쓰고 rename하는 방식을 따르되, 원래 파일의 권한 비트를 유지합니다.
- 일부 hunk만 해결한 상태에서는 파일을 쓰지 않습니다(마커가 남은 파일이 `git add` 되는 사고를 막기 위함). 파일 단위로 "모두 해결 후 `w`"가 기본이고, 한 hunk 해결 시 자동 저장은 하지 않습니다.
- `git add -- <path>` 전에 파일에 마커가 남아 있지 않은지 `ParseConflicts`로 다시 확인합니다.

### 파일 전체 선택

hunk 단위가 번거로운 파일을 위해 파일 단위 단축도 제공합니다.

- 파일 전체 ours: `git checkout --ours -- <path>` 후 `git add -- <path>`.
- 파일 전체 theirs: `git checkout --theirs -- <path>` 후 `git add -- <path>`.
- 이 명령의 `--ours`/`--theirs`도 위 표의 작업별 의미를 그대로 따릅니다.
- 마커 없이 stage 번호로 직접 처리하므로, 마커 파싱이 어려운 파일에도 쓸 수 있습니다.

### 삭제/수정 충돌과 추가 충돌

마커가 없으므로 hunk 모델을 쓰지 않고 파일 단위 선택지만 보여 줍니다.

| `XY` | 의미 | 선택지 |
| --- | --- | --- |
| `UD` | ours가 수정, theirs가 삭제 | 파일 유지(`git add -- path`) 또는 삭제(`git rm -- path`) |
| `DU` | ours가 삭제, theirs가 수정 | 파일 유지(`git add -- path`, 작업 트리에 theirs 내용이 있음) 또는 삭제(`git rm -- path`) |
| `AU`, `UA` | 한쪽만 추가 | 추가한 쪽 유지 또는 삭제 |
| `DD` | 양쪽 삭제 | `git rm -- path` |
| `AA` | 양쪽 추가 (내용 다름) | 마커가 있으면 일반 hunk 흐름, 없으면 파일 단위 ours/theirs |

`U`/`D`의 의미도 작업에 따라 ours/theirs가 바뀌므로 4절의 라벨 표를 적용해 "base 쪽에서 삭제됨"처럼 풀어서 표시합니다. 이름 바꾸기 충돌(rename/rename, rename/delete)은 `git status`가 `UU`나 `AU` 등으로 보여 주는 경우가 있어 1차에서는 "수동 해결 필요"로 분류합니다.

### 바이너리 파일

- 감지: `git diff --numstat` 출력이 `-\t-`이거나, 작업 트리 파일 앞부분에 NUL 바이트가 있으면 바이너리로 봅니다. 마커 파싱은 시도하지 않습니다.
- 선택지는 파일 단위 ours/theirs뿐이며, 내용을 보여 줄 수 없으므로 크기와 stage별 blob 해시(`git ls-files -u`)만 표시합니다.
- 파일 크기 상한(예: 5 MiB)을 넘는 텍스트 파일도 같은 방식으로 파일 단위 선택만 허용합니다(TUI 멈춤 방지).

### 보안과 안전

- 경로는 `git status -z`가 알려 준 저장소 상대 경로만 사용합니다. 파일을 읽고 쓰기 전에 `git rev-parse --show-toplevel`을 기준으로 정규화하고, 저장소 밖으로 벗어나는 경로(`..`, 심볼릭 링크로 외부를 가리키는 경우)는 거부합니다. 심볼릭 링크 충돌은 파일 내용을 쓰지 않습니다.
- 모든 git 호출은 인자 배열과 `--`를 사용하고, 사용자가 입력한 문자열(ref 이름 등)을 새로 받지 않습니다.
- abort와 파일 단위 `checkout --ours/--theirs`는 작업 내용을 버리므로 확인 단계를 둡니다(`internal/ui/status.go`의 `confirmDiscard` 패턴).
- 해결 전에 안전망으로 `git update-ref refs/gito/conflict-backup/<ts>-<rand> HEAD`를 만드는 방안은 Q5에서 다룹니다. `RunInteractiveRebase`가 이미 `refs/gito/rebase-backup/...`를 만드는 선례가 있습니다.

### 계속(continue)과 중단(abort)

- continue 전 조건: 충돌 파일 목록(`u` 줄)이 비어 있어야 합니다. 마커가 남은 파일이 스테이징되어 있지 않은지도 확인합니다.
- rebase continue 후에도 다음 커밋에서 새 충돌이 날 수 있습니다. 이 경우 화면을 새 충돌 상태로 갱신하고 진행률(`3/5`)을 올립니다. `rebase-merge/msgnum`과 `rebase-merge/end` 파일에서 읽을 수 있습니다(`git rev-parse --git-path`로 위치를 얻음).
- cherry-pick이 여러 커밋(`RunCherryPick(hashes)`)을 받을 때는 `git cherry-pick --continue`가 남은 커밋을 이어서 적용합니다. 시퀀서 상태 파일은 `sequencer/` 디렉터리입니다.
- abort는 작업 종류별 명령을 그대로 실행하고, 실패하면 git의 출력 메시지를 오류로 보여 줍니다. 기존 `RunInteractiveRebase`처럼 종료 코드만 믿지 않고 상태 파일 존재 여부로 결과를 다시 확인합니다.
- `git rebase --skip`(현재 커밋 건너뛰기)은 1차에서 제외하고 열린 질문으로 둡니다.

## 6. 설정 스키마

새 설정은 없습니다. 이후 필요하면 다음을 검토합니다(이번 범위 아님).

```json
{ "conflict": { "max_file_kib": 5120 } }
```

키 바인딩 사용자 정의는 `internal/config/keys.go`가 다른 화면을 지원하게 될 때 같이 확장합니다.

## 7. 테스트 전략

### `internal/git` (실제 git, 임시 저장소)

- `ParseConflicts`는 순수 함수 단위 테스트로 검증합니다. 케이스: 마커 1개, 여러 개, diff3 `|||||||` 구간, CRLF 보존, 짝이 맞지 않는 마커 오류, 마커 크기가 7이 아닌 경우, 빈 쪽(한쪽이 빈 hunk).
- `GetConflictState`는 임시 저장소에서 실제 충돌을 만들어 검증합니다. merge, cherry-pick, rebase 각각에서 `Op`, 파일 종류(`UU`, `UD`, `DU`, `AA`, `DD`)와 ours/theirs 라벨 방향이 기대와 같은지 확인합니다. rebase에서 stage 2가 base 쪽 내용인 것을 단언하는 테스트가 핵심입니다.
- 해결과 continue: hunk별 선택을 적용해 파일을 쓰고, `git add` 후 `--continue`가 성공해 커밋이 만들어지는지 확인합니다. abort 후 HEAD와 작업 트리가 시작 상태와 같은지 확인합니다.
- 바이너리 충돌과 삭제/수정 충돌은 파일 단위 선택 후 결과 트리를 확인합니다.
- 경로 검증(저장소 밖 경로 거부)은 순수 함수 테스트입니다.

### `internal/ui`

- `internal/ui/uitest_test.go` 헬퍼로 이동, 선택, 취소, 오류 표시를 검증합니다. git 호출은 가능한 한 함수 변수로 주입해, 모델 테스트에서는 실제 충돌을 만들지 않고 상태 메시지(`conflictStateMsg` 등)를 직접 보냅니다. 기존 UI 테스트의 방식을 따르며 구현 PR에서 확인합니다.
- i18n 키가 네 언어에 모두 있는지는 기존 i18n 테스트를 확인하고 필요하면 보강합니다.

### Windows CI

CI의 windows-latest는 build와 `go test`(-race 제외)만 실행합니다(`.github/workflows/ci.yml`).

- `ParseConflicts`, 경로 검증, 모델 상태 전이 테스트는 순수 Go이므로 Windows에서도 실행합니다.
- 실제 git으로 rebase 충돌을 만드는 통합 테스트는 기존 rebase 테스트처럼 Windows에서 `t.Skip`하되, 사유를 적습니다(`internal/git/rebase_test.go:186` 선례). merge와 cherry-pick 충돌 테스트는 POSIX 의존이 없어 Windows에서도 가능한지 구현 PR에서 확인하고, 불가능하면 같은 방식으로 건너뜁니다.
- 개행 처리(CRLF 보존)는 Windows의 `core.autocrlf` 영향을 받으므로, 테스트에서 임시 저장소의 `core.autocrlf=false`를 명시합니다.

## 8. 단계별 출시 계획 (PR 단위)

| 단계 | 내용 | 크기 |
| --- | --- | --- |
| 1 | `internal/git/conflict.go`: `GetConflictState`(v2 status 파싱, 작업 종류 판별)와 단위 테스트. UI 없음 | M |
| 2 | `ParseConflicts`와 hunk 해결 문자열 치환(파일 쓰기 제외) 순수 함수와 테스트 | S |
| 3 | 파일 쓰기, 파일 단위 ours/theirs, 삭제/수정 충돌 처리, continue와 abort 함수 (`internal/git`) | M |
| 4 | `internal/ui/conflict.go` 읽기 전용 화면: 파일 목록과 hunk 보기, `gito conflict` 서브커맨드, `MenuItems`와 i18n 4개 언어, `docs/commands.md` | M |
| 5 | UI에서 hunk 해결, 쓰기, continue와 abort 연결, 확인 단계, UI 테스트 | M |
| 6 | rebase와 cherry-pick 화면이 충돌 시 abort 대신 도우미로 넘기도록 변경, `RunCherryPick`과 `RunInteractiveRebase`의 자동 abort 정책 변경, 관련 테스트 수정 | M |
| 7 | 로드맵 체크박스와 README, CHANGELOG 갱신 | S |

합계 대략 L(1주 이상)입니다. 6단계는 기존 동작(자동 abort)을 바꾸므로 CHANGELOG에 명시하고, 설정으로 이전 동작을 유지할 수 있게 할지 Q2에서 결정합니다.

## 9. 위험

- ours/theirs 라벨을 잘못 표시하면 사용자가 자기 변경을 잃습니다. 작업별 방향을 실제 git으로 검증하는 테스트(7절)가 필수입니다.
- 마커 파싱 오탐은 파일 손상으로 이어집니다. 해석할 수 없으면 쓰지 않고 수동 해결로 넘기는 보수적 정책을 씁니다.
- 자동 abort 정책 변경(6단계)은 기존 사용자의 기대와 다를 수 있습니다.

## 10. 검토한 대안

| 대안 | 장점 | 단점 | 판단 |
| --- | --- | --- | --- |
| A. 별도 서브커맨드 `gito conflict` (제안) | `status`와 `rebase` 모델이 커지지 않음. 명령 하나가 작업 하나라는 원칙에 맞음 | 메뉴 항목이 늘어남 | 채택 |
| B. `gito status` 화면에 충돌 모드 추가 | 이미 파일 목록과 diff 창이 있음 | `statusModel`이 이미 크고, 충돌 모드가 hunk 스테이징과 키가 겹침 | 보류 |
| C. `git mergetool` 같은 외부 도구에 위임 | 구현이 거의 없음 | TUI 안에서 끝낸다는 완료 기준을 못 채움 | 비채택 |
| D. 마커 파싱 대신 `git show :2:path`, `:3:path`와 `git merge-file`로 직접 3-way 병합 | 마커 오탐이 없음. stage 번호가 명확함 | hunk 경계를 우리가 다시 계산해야 하고 `merge-file` 결과와 git이 만든 마커가 달라질 수 있음 | 검증용으로만 사용(Q3) |
| E. 감지에 `git ls-files -u -z` 사용 | 단순하고 stage별 모드와 해시를 바로 얻음 | 충돌 종류(`UD` 등) 이름을 직접 유도해야 하고, 작업 상태는 별도로 필요 | 보조 사용 |
| F. hunk가 아니라 파일 단위 선택만 제공 | 구현이 작고 위험이 낮음 | "단순한 충돌을 끝낼 수 있다"는 기준에 부족 | 1차 출시 최소 범위로 쓸 수 있음(Q1) |

## 결정 사항

11절의 열린 질문 Q1~Q8에 대해 아래 기본안을 채택합니다.

- Q1: hunk 단위 해결을 1차 릴리스 범위에 포함하고, 파일 단위 ours/theirs 선택도 함께 제공합니다.
- Q2: rebase와 cherry-pick의 자동 abort는 충돌 도우미로 넘기는 방식(6단계)으로 대체합니다. 이전 동작을 유지하는 옵션은 두지 않습니다.
- Q3: 1차 릴리스에서는 `git show :2:`/`:3:`로 교차 검증하지 않고 마커 파싱만 사용합니다. 파싱할 수 없으면 보수적으로 수동 해결 대상으로 처리합니다.
- Q4: 서브커맨드 이름은 `conflict`로 합니다.
- Q5: 해결 전에 `refs/gito/conflict-backup/<ts>-<rand>` 백업 ref를 만듭니다.
- Q6: `rebase --skip`과 revert 충돌은 1차 릴리스에서 제외합니다.
- Q7: 충돌 화면의 키는 하드코딩하고 `internal/config/keys.go`는 바꾸지 않습니다.
- Q8: 메뉴 개편은 먼저 하지 않습니다.

## 11. 열린 질문 (모두 결정됨)

각 질문의 결정은 "결정 사항" 절에 있습니다.

1. 1차 릴리스 범위를 파일 단위 ours/theirs까지로 줄이고 hunk 단위는 다음 릴리스로 미룰까요? → 결정됨: 결정 사항의 Q1.
2. 6단계에서 rebase와 cherry-pick의 자동 abort를 기본 동작에서 바꿔도 되나요? 이전 동작을 유지하는 옵션이 필요한가요? → 결정됨: 결정 사항의 Q2.
3. 마커 파싱 결과를 `git show :2:path`, `:3:path`로 교차 검증할 만큼 신뢰성이 중요한가요? → 결정됨: 결정 사항의 Q3.
4. 서브커맨드 이름은 `conflict`, `resolve`, `conflicts` 중 무엇이 좋을까요? → 결정됨: 결정 사항의 Q4.
5. 해결 전에 `refs/gito/conflict-backup/...` 백업 ref를 만들까요? rebase의 선례(`refs/gito/rebase-backup/`)와 같은 방식입니다. → 결정됨: 결정 사항의 Q5.
6. `rebase --skip`과 revert 충돌을 1차에 포함할까요? → 결정됨: 결정 사항의 Q6.
7. 충돌 화면 키를 설정으로 바꿀 수 있게 하려면 `internal/config/keys.go`에 화면을 추가해야 합니다. 이번에 같이 할까요? → 결정됨: 결정 사항의 Q7.
8. 메뉴 항목이 16개가 되어 숫자 단축키로 닿지 않는 항목이 늘어납니다. 메뉴 개편이 먼저 필요한가요? → 결정됨: 결정 사항의 Q8.
