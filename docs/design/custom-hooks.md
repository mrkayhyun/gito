# 설계: 사용자 정의 명령 훅

상태: 승인됨 (아래 "결정 사항"의 기본값 채택). 이 문서는 [ROADMAP](../ROADMAP.md)의 P3 항목 "사용자 정의 명령 훅 (L)"에 대한 설계안입니다. 로드맵은 보안 모델을 먼저 문서로 정하고 승인된 뒤에 구현하도록 요구하므로, 이 문서의 중심은 보안 모델(5절)입니다.

## 1. 목표와 비목표

### 목표

- 사용자가 설정 파일에 외부 명령을 등록하면 gito 메뉴에 항목으로 나타나고, 선택하면 그 명령을 실행합니다.
- 실행 허용 범위를 명시적으로 제한합니다. 설정 파일 하나를 읽었다는 이유만으로 임의 코드가 실행되는 일이 없어야 합니다.
- 셸 해석 없이 인자 배열로 실행합니다. 명령 문자열에 사용자 입력이나 저장소 내용이 끼어들어 새 명령이 만들어지는 경로를 만들지 않습니다.
- 로드맵 완료 기준: 설계 문서가 승인된 뒤 구현합니다.

### 비목표

- git 이벤트(pre-commit 등)에 자동으로 걸리는 훅은 만들지 않습니다. 실행은 항상 사용자가 메뉴에서 명시적으로 선택했을 때만 일어납니다. git 자체의 `.git/hooks`와는 무관합니다.
- 플러그인 시스템, 외부 코드의 gito 내부 API 호출, 원격 훅 저장소나 훅 마켓은 범위 밖입니다.
- 샌드박싱(seccomp, 컨테이너 등)은 제공하지 않습니다. 허용한 명령은 사용자 권한으로 실행되며, 보호는 "무엇을 실행할지 사용자가 확인했는가"에 의존합니다.
- 사용자 정의 TUI 화면 작성은 지원하지 않습니다. 훅은 출력 텍스트를 보여 주거나 터미널을 넘겨받는 정도만 합니다.

## 2. 사용자 스토리

1. 매번 `make lint`를 터미널에 치는 대신 gito 메뉴에서 "lint" 항목을 골라 실행하고, 결과를 gito 안에서 보고 싶습니다.
2. 개인 설정(`~/.config/gito/config.json`)에 내 도구(예: `git-absorb`, `gh pr create`)를 등록해 모든 저장소에서 쓰고 싶습니다.
3. 팀 저장소의 `gito.json`에 팀 공용 명령을 넣어 공유하고 싶습니다. 단, 내가 내용을 확인하고 허용하기 전에는 실행되지 않아야 합니다.
4. 처음 보는 저장소를 clone하고 `gito`를 열었을 때, 그 저장소의 `gito.json`이 내 컴퓨터에서 무언가를 실행하지 못하게 보호받고 싶습니다.
5. 훅이 멈추거나 출력이 너무 많아도 gito가 먹통이 되지 않고, 취소할 수 있기를 바랍니다.
6. 선택한 커밋 해시나 현재 브랜치 이름을 훅에 넘기고 싶지만, 그 값이 셸 명령으로 해석되지는 않았으면 합니다.

## 3. 현재 코드 상태

저장소에서 읽어 확인한 내용입니다.

### 설정 로딩 (`internal/config`)

- `internal/config/config.go`의 `Load()`는 `./gito.json`을 먼저 시도하고, 읽기와 JSON 파싱에 성공하면 그 파일만 사용합니다. 실패하면 `~/.config/gito/config.json`을 시도합니다. 두 파일을 병합하지 않습니다. `loadFile`은 오류를 모두 `false`로 뭉뚱그려 "없음"처럼 취급합니다.
- 현재 `./gito.json`은 현재 작업 디렉터리(CWD) 기준이며 저장소 루트로 올라가 찾지 않습니다. 이 파일은 저장소에 커밋되어 공유될 수 있으므로, 사실상 신뢰할 수 없는 입력입니다. 지금까지는 값(`lang`, `theme`, `commit_types`, `keys`)을 표시하는 데만 쓰여 위험이 낮았습니다. 명령 실행이 추가되면 위험이 근본적으로 바뀝니다.
- `Config` 구조체는 `Lang`, `Theme`, `CommitTypes`, `Keys` 네 필드를 가집니다. 알 수 없는 필드는 `json.Unmarshal`이 조용히 무시합니다.
- `internal/config/save.go`의 `Save`는 `setField`로 문서의 알려진 키만 갱신하고 나머지(`keys` 등)를 그대로 두며, `atomicWrite`로 임시 파일에 쓴 뒤 교체합니다. `Path()`는 `gito config`가 편집할 파일을 결정합니다. 새 `hooks` 섹션도 `Save`가 건드리지 않도록 `keys`와 같은 취급이 필요합니다.
- `Validate`(`save.go`)가 `lang`, `theme`, `commit_types`를 검사하고, `BuildKeymap`(`internal/config/keys.go`)이 키 충돌을 검사해 오류를 반환합니다. 새 섹션의 검증도 같은 방식으로 추가할 수 있습니다.
- `config.Load()` 호출 지점은 `main.go:22`와 `internal/ui/commit.go:81`입니다. 키맵은 `config.LoadKeymap()`(`internal/ui/menu.go:122`)가 따로 읽습니다.

### 메뉴와 명령 등록

- 메뉴 항목은 `internal/ui/menu.go`의 `MenuItems`(정적 슬라이스)가 단일 출처입니다. `main.go`의 `isKnown`, `printHelp`와 셸 자동완성 `completion.go`가 이를 재사용합니다. 현재 15개 항목이고, 번호 단축키는 1~9와 0(10번째)까지입니다.
- `main.go`의 `dispatch`는 `isKnown(cmd)`를 먼저 확인하고, `argCommands`(`log`, `blame`)가 아니면 인자를 거부하며, `config`가 아니면 `git.IsRepo()`를 요구한 뒤 `switch cmd`로 `ui.Run*()`을 호출합니다. 즉 `MenuItems`에 동적으로 항목을 넣으면 `isKnown`과 자동완성이 어떻게 반응할지 같이 설계해야 합니다. 훅 이름이 내장 명령 이름과 겹치면 안 됩니다.
- `menu.go`의 `menuModel`은 `chosen` 키를 반환하고 `RunMenu()`가 문자열을 `dispatch`에 넘기는 구조입니다.

### 외부 프로세스 실행

- 모든 git 호출은 `exec.Command("git", args...)` 인자 배열 방식입니다. CONTRIBUTING.md는 "셸 문자열을 만들지 말고 항상 인자 슬라이스를 `exec.Command`에 넘길 것"을 규칙으로 두고, CI는 gosec의 G204를 실행합니다. 설정 파일에서 읽은 문자열을 `exec.Command`에 넘기는 훅 코드는 G204에 걸리므로, 해당 위치에 `#nosec G204` 주석과 사유가 필요합니다. `internal/config/config.go`의 `loadFile`에 G304용 `#nosec` 선례가 있습니다.
- `internal/git/stashpush.go`의 `runGit(dir, env, stdin, args...)`는 `cmd.Dir`, `cmd.Env = append(os.Environ(), env...)`, stdin을 지정합니다. 환경 변수를 상속하는 방식이라 훅 실행에는 그대로 쓰면 안 됩니다(5절 환경 변수).
- `internal/git/rebase.go`의 `RunInteractiveRebase`는 `GIT_SEQUENCE_EDITOR=cp '<경로>'`처럼 셸이 해석하는 문자열을 환경 변수로 넘기고 `shellSingleQuote`로 이스케이프합니다. git이 이 변수를 셸로 해석하기 때문이며, 훅 설계에서는 이 방식을 쓰지 않습니다.
- 대화형 서브프로세스에 터미널을 넘기는 코드(`tea.ExecProcess`)는 현재 저장소에 없습니다(`grep`으로 확인). 터미널 모드 훅이 필요하면 새로 도입해야 합니다.
- 컨텍스트 취소나 타임아웃을 쓰는 외부 명령 실행도 아직 없습니다. AI 호출(`internal/ai`)만 HTTP 요청을 합니다.

### 환경 변수

- gito는 `GITO_AI_API_KEY`, `ORCAROUTER_API_KEY`, `GITO_AI_BASE_URL`, `GITO_AI_PROVIDER`, `GITO_AI_MODEL`, `GITO_THEME`를 읽습니다(`internal/ai/*.go`, `internal/ui/config.go:363`). API 키가 환경 변수에 있으므로, 훅이 상속받은 환경에서 키를 읽을 수 있는 점이 보안 모델에 영향을 줍니다.

### i18n와 테스트

- 메시지는 `internal/i18n/messages.go`의 en, ko, ja, zh 네 개 맵에 있습니다. 훅 메뉴 항목의 이름과 설명은 사용자 설정에서 오므로 번역 대상이 아니지만, 확인 프롬프트와 오류 메시지는 번역이 필요합니다.
- 테스트는 임시 저장소와 실제 git을 쓰는 `internal/git` 테스트, `internal/ui/uitest_test.go` 헬퍼를 쓰는 UI 테스트가 있습니다. Windows CI는 build와 `go test`(-race 제외)만 실행하며, POSIX 의존 테스트는 `t.Skip`으로 사유를 적어 건너뜁니다(`internal/git/rebase_test.go:186`).

## 4. 제안 UX

### 메뉴

- 등록된 훅은 메뉴의 내장 명령 아래에 구분선과 함께 나타납니다. 내장 명령과 구분되도록 `※` 같은 별도 아이콘이나 `hook:` 접두사를 붙입니다.
- 내장 명령은 `gito <이름>`으로 직접 실행하지만, 훅은 `gito run <이름>`으로 실행합니다. 이렇게 하면 `dispatch`의 `isKnown`과 `switch`를 건드리지 않고, 훅 이름이 내장 명령과 충돌할 일도 없습니다. `gito hooks`는 등록 목록과 신뢰 상태를 보여 주는 읽기 전용 명령입니다.
- 번호 단축키는 내장 명령에만 유지합니다. 훅은 화살표와 Enter로 선택합니다.

### 실행 흐름

1. 훅을 선택하면 실행할 정확한 명령줄(인자 배열을 따옴표로 구분해 표시), 작업 디렉터리, 출처(사용자 설정 또는 저장소 `gito.json`), 신뢰 상태를 보여 주는 확인 화면이 뜹니다. `confirm: false`로 등록한 사용자 설정 훅은 확인을 생략할 수 있습니다(5절 참조).
2. `y` 또는 Enter로 실행, `esc`로 취소합니다. CONTRIBUTING.md의 "확인 UI는 `esc` 취소를 지원해야 한다"는 규칙을 따릅니다.
3. 실행 방식은 두 가지입니다.
   - `output: "capture"`(기본): 표준 출력과 오류를 gito 안의 스크롤 뷰어에 보여 줍니다. 실행 중에는 `ctrl+c` 또는 `esc`로 취소할 수 있습니다.
   - `output: "terminal"`: TUI를 잠시 내리고 터미널을 훅에 넘깁니다(편집기, 대화형 도구용). 끝나면 gito로 돌아옵니다.
4. 종료 코드, 소요 시간, 잘린 여부를 마지막 줄에 표시합니다.

### 키 바인딩 (제안)

| 키 | 동작 |
| --- | --- |
| `j`/`k`, `↑`/`↓` | 항목 이동 |
| `enter` | 선택 후 확인 화면으로 |
| `y` / `enter` (확인 화면) | 실행 |
| `esc` | 확인 화면 취소, 실행 중이면 프로세스 취소 |
| `v` (확인 화면) | 저장소 훅의 전체 정의 보기(신뢰 결정 전 검토) |

## 5. 보안 모델

### 위협

| 위협 | 예 | 대응 |
| --- | --- | --- |
| 신뢰할 수 없는 저장소의 `gito.json` | 악성 저장소를 clone하고 gito를 실행하면 `gito.json`이 내 계정으로 명령을 실행 | 5.2 신뢰 모델. 저장소 훅은 사용자가 내용을 확인하고 허용하기 전에는 실행하지 않음 |
| 허용 후 내용 변경 | 신뢰한 뒤 `git pull`로 `gito.json`이 바뀜 | 내용 해시가 바뀌면 신뢰를 해제하고 다시 확인 |
| 셸 주입 | 커밋 메시지나 브랜치 이름이 `$(...)`, `;`, `&&`로 해석됨 | 셸을 쓰지 않고 인자 배열로 실행. 값은 인자나 환경 변수로만 전달 |
| 인자 주입 | 브랜치 이름이 `--upload-pack=...`처럼 옵션으로 해석됨 | 치환 값이 옵션으로 오해되지 않도록 규칙 적용(5.4) |
| PATH 탈취 | CWD나 저장소 안의 같은 이름 실행 파일이 먼저 실행됨 | 5.3 실행 파일 해석 규칙 |
| 비밀 노출 | 훅이 `ORCAROUTER_API_KEY` 등을 상속받아 외부로 전송 | 5.5 환경 변수 허용 목록 |
| 자원 고갈 | 무한 루프, 거대한 출력 | 5.7 타임아웃과 출력 한도 |
| 확인 화면 속임 | 터미널 제어 문자로 표시 내용을 가림 | 확인 화면과 출력 뷰어에서 제어 문자 제거(5.7) |

### 5.1 원칙

1. 훅은 사용자가 메뉴에서 명시적으로 선택할 때만 실행합니다. 시작, 설정 로딩, 이벤트로는 실행하지 않습니다.
2. 실행 가능한 것은 설정에 명시된 `command`와 `args`뿐입니다. 셸을 거치지 않습니다.
3. 신뢰 근거가 없는 출처는 기본 거부(deny by default)입니다.
4. 실행 전에 사용자가 실제로 실행될 내용을 볼 수 있어야 합니다.

### 5.2 출처별 신뢰 모델

설정 출처가 둘이므로 출처마다 규칙이 다릅니다.

| 출처 | 기본 | 설명 |
| --- | --- | --- |
| `~/.config/gito/config.json`의 `hooks` | 신뢰함 | 사용자 본인이 쓴 파일. 설정을 정의한 사람이 곧 실행하는 사람입니다 |
| `./gito.json`(저장소)의 `hooks` | 신뢰하지 않음 | 처음에는 목록에 "신뢰 필요" 상태로만 표시되고 실행되지 않음 |

저장소 훅을 허용하는 방식으로 두 가지를 비교합니다.

- **A. 저장소 훅 전체 금지**: 가장 안전하고 단순합니다. 팀 공용 훅(스토리 3)을 포기합니다.
- **B. 저장소 단위 옵트인 + 내용 해시 고정 (trust on first use를 변형한 방식, 제안)**: 사용자가 `gito hooks trust`(또는 확인 화면의 `t`)로 허용하면, 저장소의 정규화된 절대 경로와 `hooks` 섹션의 SHA-256 해시를 신뢰 저장소에 기록합니다. 해시가 바뀌면 허용이 풀리고 다시 확인합니다.
- **C. 첫 사용 시 자동 신뢰(순수 TOFU)**: 편하지만 "처음 열었을 때"가 이미 악성일 수 있어 비채택입니다. B는 처음 사용에도 명시적 확인과 내용 표시를 요구한다는 점에서 다릅니다.

제안은 **A를 기본값으로 하고 B를 사용자 설정의 옵트인 스위치 하나로 켜는 방식**입니다.

```json
{ "hooks_policy": { "allow_repo_hooks": true } }
```

- `hooks_policy`는 사용자 설정(`~/.config/gito/config.json`)에서만 읽습니다. 저장소 `gito.json`에 있는 `hooks_policy`는 무시하고 경고를 표시합니다(저장소가 스스로를 신뢰하게 만들 수 없게 함).
- 신뢰 저장소는 `~/.config/gito/trusted-hooks.json`(권한 0600, `atomicWrite` 방식)이며 gito가 쓰는 파일은 이것뿐입니다. 항목은 `{ "repo": "<정규화된 절대 경로>", "sha256": "<hooks 섹션 정규화 JSON의 해시>", "trusted_at": "..." }`입니다.
- 정규화: 저장소 루트는 `git rev-parse --show-toplevel` 후 `filepath.EvalSymlinks`와 `filepath.Clean`을 적용한 값입니다. 해시 대상은 파일 전체가 아니라 `hooks` 섹션을 키 순서로 다시 직렬화한 JSON이어서, 다른 설정 필드의 변경은 신뢰에 영향이 없습니다.
- 신뢰 확인은 실행 직전에 매번 다시 수행합니다(TOCTOU 완화). 확인 화면에 표시한 정의와 실행하는 정의가 같은 메모리 객체여야 합니다.
- 저장소 `gito.json`의 위치는 현재처럼 CWD가 아니라 저장소 루트(`git rev-parse --show-toplevel`)에서만 찾습니다. 하위 디렉터리에서 실행했을 때 의도치 않은 파일을 읽지 않도록 하기 위해서입니다. 기존 `Load()`의 CWD 동작은 바꾸지 않고, 훅 로더가 별도 경로 규칙을 씁니다(Q4).

> **주의: 신뢰 해시의 범위.** 신뢰 해시는 `hooks` 섹션만 덮습니다. 신뢰한 `./scripts/x.sh` 같은 저장소 내 스크립트는 `git pull` 등으로 내용이 바뀌어도 재승인 없이 실행됩니다. 따라서 승인 화면과 SECURITY.md는 이 한계를 명시해야 합니다("훅이 가리키는 파일의 내용은 검증하지 않습니다").

두 출처가 같은 이름의 훅을 정의하면 사용자 설정이 우선하고, 저장소 훅은 가려집니다. 저장소 훅이 사용자 훅을 덮어쓰는 일은 없습니다.

### 5.3 실행 파일 해석

- `command`는 두 형태만 허용합니다.
  1. 절대 경로(예: `/usr/local/bin/lint`, Windows는 `C:\tools\lint.exe`).
  2. 경로 구분자가 없는 이름(예: `make`). 이 경우 `exec.LookPath`로 `PATH`에서 찾습니다.
- 경로 구분자가 있는 상대 경로(`./scripts/lint.sh`, `../x`)는 사용자 설정에서는 허용하지만 "저장소 루트 기준"으로 해석해 실제 경로를 확인 화면에 표시합니다. 저장소 훅에서는 상대 경로를 저장소 루트 안으로 제한하고, `EvalSymlinks` 후 루트 밖을 가리키면 거부합니다.
- Go 1.19 이후 `exec.LookPath`는 현재 디렉터리에서 찾은 결과에 `exec.ErrDot`을 반환합니다. 이 오류를 무시하지 않고 실패로 처리합니다. Windows에서 CWD의 실행 파일이 먼저 실행되는 문제(`NoDefaultCurrentDirectoryInExePath` 계열)를 막기 위한 장치입니다.
- 해석된 실제 경로를 확인 화면에 보여 줍니다.
- `command`가 `sh`, `bash`, `cmd`, `powershell` 같은 셸 인터프리터이고 `args`에 `-c`나 `/c` 같은 문자열 실행 옵션이 있는 경우를 막을 수는 없습니다. 이것은 사용자가 의도한 선택이므로, 사용자 설정에서는 허용하고 저장소 훅에서는 검증 단계에서 거부합니다(알려진 셸 이름과 `-c`, `-Command`, `/c`, `-EncodedCommand`를 기준으로 한 휴리스틱이며, 우회 가능성을 문서에 명시합니다. Q3).

### 5.4 인자와 치환

- `args`는 문자열 배열이고 각 원소는 그대로 하나의 인자가 됩니다. 공백 분할, 글로브 확장, 따옴표 처리, 환경 변수 확장은 하지 않습니다.
- 지원하는 치환은 닫힌 목록의 자리표시자뿐이며, 원소 전체가 아닌 부분 문자열에서도 치환됩니다. 지원 목록(제안):

| 자리표시자 | 값 |
| --- | --- |
| `{repo}` | 저장소 루트 절대 경로 |
| `{branch}` | 현재 브랜치 이름 (detached면 빈 문자열) |
| `{head}` | `HEAD` 커밋 해시 |
| `{file}` | 선택한 파일(해당 화면에서 실행할 때만) |
| `{commit}` | 선택한 커밋 해시(로그 화면에서 실행할 때만) |

- 알 수 없는 자리표시자나 닫히지 않은 `{`는 설정 검증 단계에서 오류로 처리합니다. 치환은 재귀하지 않습니다. 치환된 값 안의 `{...}`는 다시 해석하지 않습니다.
- 치환된 값이 `-`로 시작하는 경우를 막는 책임은 훅 작성자에게 있지만, gito는 `{branch}`, `{file}`, `{commit}` 값이 `-`로 시작하면 실행을 거부합니다. 이는 `internal/git/validate.go`의 `ValidateRefName`이 `-`로 시작하는 이름을 거부하는 기존 정책과 일치합니다. 훅 쪽에서 `--` 뒤에 `{file}`을 두는 식으로 쓰는 것을 문서화 예제로 보여 줍니다.
- 값에 NUL 바이트가 있으면 거부합니다(`exec`가 어차피 오류를 내지만 오류 메시지를 명확히 합니다).
- 선택한 값을 파일이나 커밋 메시지 본문처럼 길고 위험한 텍스트로 넘기고 싶은 경우에는 인자가 아니라 환경 변수(5.5)나 표준 입력을 씁니다. 1차에서는 인자와 환경 변수만 지원합니다.

### 5.5 환경 변수

- 기본값은 상속하지 않는 것입니다. 자식 프로세스는 다음의 최소 집합과 gito가 설정한 변수만 받습니다: `PATH`, `HOME`(Windows는 `USERPROFILE`과 `SYSTEMROOT`, `TEMP`, `TMP`), `LANG`, `LC_*`, `TERM`, `TMPDIR`, `USER`.
- 사용자가 `env_passthrough`에 변수 이름을 나열하면 그 변수만 추가로 상속합니다. 저장소 훅의 `env_passthrough`는 무시합니다. 저장소가 사용자의 비밀을 요청할 수 없게 하기 위해서입니다.
- 항상 제외하는 변수: `ORCAROUTER_API_KEY`, `GITO_AI_API_KEY` 및 `*_TOKEN`, `*_SECRET`, `*_KEY`, `*_PASSWORD`로 끝나는 이름. 사용자 설정의 `env_passthrough`에 직접 나열한 경우에만 예외로 전달합니다.
- gito가 설정하는 변수(`GITO_HOOK=1`, `GITO_REPO`, `GITO_BRANCH`, `GITO_HEAD`, 해당 시 `GITO_FILE`, `GITO_COMMIT`)는 치환 자리표시자와 같은 값이며 인자 대신 환경 변수로 받고 싶은 훅을 위한 것입니다.
- 훅 정의의 `env`(키-값)로 고정 변수를 추가할 수 있습니다. 저장소 훅의 `env`에서는 `PATH`, `IFS`, `LD_*`, `DYLD_*`, `GIT_*`, `GITO_*`와, 무해해 보이는 명령이 다른 코드를 읽게 만드는 변수(`BASH_ENV`, `ENV`, `ZDOTDIR`, `PROMPT_COMMAND`, `SHELLOPTS`, `BASHOPTS`, `NODE_OPTIONS`, `NODE_PATH`, `PYTHONSTARTUP`, `PYTHONPATH`, `PYTHONHOME`, `PERL5OPT`, `PERL5LIB`, `PERLLIB`, `RUBYOPT`, `RUBYLIB`, `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `JDK_JAVA_OPTIONS`, `GCONV_PATH`) 설정을 거부합니다. `PATH` 변경으로 5.3의 해석 규칙이 우회되거나 동적 로더·셸·인터프리터가 저장소의 코드를 몰래 읽는 것을 막기 위해서입니다. 신뢰 화면과 실행 확인 화면은 `env`와 `cwd`를 함께 보여 줍니다.
- git을 호출하는 훅이 있어도 `GIT_DIR` 등을 gito가 임의로 지정하지 않습니다.

### 5.6 작업 디렉터리와 입출력

- 기본 작업 디렉터리는 저장소 루트입니다. `cwd`는 저장소 루트 기준 상대 경로만 허용하며, `EvalSymlinks` 후 루트 밖이면 거부합니다. 사용자 설정 훅은 절대 경로 `cwd`도 허용합니다.
- 표준 입력은 기본적으로 닫힌 상태(`os.DevNull`)입니다. `output: "terminal"`일 때만 터미널 입력을 연결합니다.
- 표준 출력과 오류는 `capture` 모드에서 파이프로 받습니다.

### 5.7 타임아웃, 출력 한도, 표시 안전

- 기본 타임아웃 60초이며 훅마다 `timeout_sec`로 바꿀 수 있고 상한은 600초입니다. `context.WithTimeout`과 `exec.CommandContext`를 쓰고, 취소 시 프로세스 그룹 전체를 종료합니다(POSIX는 `Setpgid`와 그룹에 시그널, Windows는 `taskkill /T` 또는 Job Object; 구현 PR에서 확정, Q6). `terminal` 모드는 사용자가 직접 상호작용하므로 타임아웃을 적용하지 않습니다.
- `capture` 모드 출력은 합계 1 MiB까지만 보관하고 초과분은 버린 뒤 "출력이 잘렸습니다"를 표시합니다. 읽기 루틴은 한도 이후에도 파이프를 계속 비워 자식이 쓰기에서 막히지 않게 합니다.
- 출력과 확인 화면에 표시하는 문자열은 C0 제어 문자(탭과 개행 제외)와 ESC 시퀀스를 제거해 터미널 화면 조작을 막습니다.
- 훅 실행은 한 번에 하나만 허용합니다. 실행 중에 다른 훅을 시작할 수 없습니다.
- 종료 코드가 0이 아니면 오류로 표시하되 gito 자체는 종료하지 않습니다.

### 5.8 기록과 감사

- 실행 기록은 파일로 남기지 않습니다(텔레메트리 없음 원칙). 화면에는 실행한 정확한 명령줄과 출처를 마지막 결과에 남깁니다.
- SECURITY.md의 위협 모델 절에 "훅은 사용자가 허용한 명령을 사용자 권한으로 실행한다"는 항목과 취약점 보고 범위를 추가합니다(구현 PR에 포함).

## 6. 설정 스키마

### 사용자 설정 `~/.config/gito/config.json`

```json
{
  "hooks_policy": {
    "allow_repo_hooks": false
  },
  "hooks": [
    {
      "name": "lint",
      "title": "린트 실행",
      "command": "make",
      "args": ["lint"],
      "output": "capture",
      "timeout_sec": 120
    },
    {
      "name": "pr",
      "title": "PR 만들기",
      "command": "gh",
      "args": ["pr", "create", "--head", "{branch}", "--fill"],
      "output": "terminal",
      "env_passthrough": ["GH_TOKEN"],
      "confirm": true
    },
    {
      "name": "show-file-log",
      "title": "파일 로그",
      "command": "git",
      "args": ["log", "--oneline", "--", "{file}"],
      "context": "file"
    }
  ]
}
```

### 저장소 `gito.json`

```json
{
  "hooks": [
    {
      "name": "test",
      "title": "테스트",
      "command": "go",
      "args": ["test", "./..."],
      "timeout_sec": 300
    }
  ]
}
```

### 필드

| 필드 | 필수 | 설명 |
| --- | --- | --- |
| `name` | 예 | `gito run <name>`에 쓰는 식별자. 정규식 `^[a-z][a-z0-9-]{0,31}$`. 내장 명령과 달리 별도 이름 공간이라 충돌하지 않지만 같은 출처 안에서는 유일해야 함 |
| `title` | 아니오 | 메뉴 표시 이름. 기본값은 `name`. 길이 80자 제한, 제어 문자 제거 |
| `command` | 예 | 5.3의 규칙을 따르는 실행 파일 |
| `args` | 아니오 | 문자열 배열. 자리표시자는 5.4의 닫힌 목록만 허용 |
| `output` | 아니오 | `capture`(기본) 또는 `terminal` |
| `timeout_sec` | 아니오 | 기본 60, 최대 600. `capture`에만 적용 |
| `cwd` | 아니오 | 5.6 |
| `env` | 아니오 | 추가 고정 변수. 저장소 훅은 제한 |
| `env_passthrough` | 아니오 | 사용자 설정에서만 유효 |
| `confirm` | 아니오 | 기본 `true`. 저장소 훅에서는 `false`를 무시하고 항상 확인 |
| `context` | 아니오 | `global`(기본), `file`, `commit`. `file`과 `commit` 훅은 해당 값이 있는 화면에서만 노출되며, 1차 범위는 `global`만 |

### 검증

`config.Validate`와 같은 방식으로 `ValidateHooks(hooks []Hook, source Source) error`를 추가합니다. 중복 이름, 알 수 없는 `output`, 범위를 벗어난 `timeout_sec`, 알 수 없는 자리표시자, 출처 제한 위반(저장소 훅의 `env_passthrough` 등)을 오류로 보고합니다. `Save`는 `hooks`와 `hooks_policy`를 `keys`처럼 건드리지 않고 보존합니다. 검증 오류가 있는 훅은 목록에서 비활성 상태로 사유와 함께 표시합니다. `gito config` 화면에서 훅 편집은 하지 않습니다(1차 범위 밖).

## 7. 테스트 전략

### 순수 Go 단위 테스트 (Windows CI에서도 실행)

- 설정 파싱과 `ValidateHooks`: 중복 이름, 잘못된 자리표시자, 한도 초과, 출처별 제한.
- 자리표시자 치환: `-`로 시작하는 값 거부, NUL 거부, 재귀하지 않음, 이스케이프되지 않은 `{`.
- 환경 변수 구성: 허용 목록, 비밀 접미사 제외, `env_passthrough`의 저장소 훅 무시. `os.Environ` 대신 주입한 환경 슬라이스로 테스트합니다.
- 실행 파일 해석: 상대 경로의 저장소 루트 이탈 거부, `ErrDot` 처리, 절대 경로 허용. 임시 디렉터리에 만든 심볼릭 링크 케이스는 Windows에서 권한이 없을 수 있어 `t.Skip`으로 사유를 적습니다.
- 신뢰 저장소: 해시 계산이 키 순서와 공백에 무관한지, 내용이 바뀌면 신뢰가 풀리는지, 저장소 경로 정규화, 파일 권한 0600(POSIX만 검사).
- 출력 정리: 제어 문자와 ESC 시퀀스 제거, 1 MiB 한도와 잘림 표시.

### 프로세스 실행 테스트

- 실제 자식 프로세스는 외부 명령에 의존하지 않도록 테스트 바이너리 자신을 다시 실행하는 패턴(`os.Args[0]` + `-test.run=TestHelperProcess` + 환경 변수)을 씁니다. `sh`나 `echo` 같은 외부 명령은 쓰지 않아 Windows에서도 동작합니다.
- 검증 항목: 인자가 셸 해석 없이 그대로 전달됨(`$(touch x)`, `;`, `&&`가 들어간 인자가 그대로 도착), 환경 변수 비상속, 타임아웃에서 종료, 출력 한도 초과 시 자식이 멈추지 않음, 작업 디렉터리.
- 프로세스 그룹 종료 테스트는 POSIX와 Windows 구현이 다르므로 OS별 파일(`hook_unix.go`, `hook_windows.go`)로 나누고, 해당 OS 전용 테스트를 둡니다. Windows 전용 동작은 windows-latest 러너에서만 검증됩니다.

### UI 테스트

- `internal/ui/uitest_test.go` 헬퍼로 확인 화면의 이동, 실행, `esc` 취소, 신뢰 필요 상태, 오류 표시를 검증합니다. 실행기는 함수 변수로 주입해 실제 프로세스를 띄우지 않습니다.
- 메뉴 테스트(`internal/ui/menu_test.go`)에 훅 항목이 내장 명령 뒤에 나타나고 번호 단축키가 내장 명령에만 적용되는 케이스를 추가합니다.

### Windows CI

windows-latest는 build와 `go test`(-race 제외)를 실행합니다(`.github/workflows/ci.yml`). 위 순수 Go 테스트와 helper-process 테스트는 모두 Windows에서 돌도록 작성합니다. POSIX 전용인 부분(심볼릭 링크, 권한 비트, 프로세스 그룹)은 `runtime.GOOS` 분기와 `t.Skip(사유)`를 쓰며 사유를 로드맵 완료 기준(건너뛰는 테스트에 사유 명시)과 같은 방식으로 적습니다. 또한 CI는 `go vet`과 gosec(G204)를 실행하므로, 훅 실행 코드의 `#nosec G204`에는 사유와 5절의 어떤 규칙이 입력을 제한하는지 적습니다.

## 8. 단계별 출시 계획 (PR 단위)

| 단계 | 내용 | 크기 |
| --- | --- | --- |
| 0 | 이 설계 문서 승인. SECURITY.md 위협 모델 초안 문구 합의 | S |
| 1 | `internal/config`에 `Hook` 타입, `hooks`와 `hooks_policy` 파싱, `ValidateHooks`, `Save`가 섹션을 보존하는 것 확인. 실행 코드 없음 | M |
| 2 | `internal/hooks`(새 패키지, TUI import 없음): 자리표시자 치환, 환경 구성, 실행 파일 해석, 순수 Go 단위 테스트 | M |
| 3 | `internal/hooks`: 프로세스 실행기(`capture`, 타임아웃, 출력 한도, 프로세스 그룹 종료, OS별 파일)와 helper-process 테스트 | M |
| 4 | 신뢰 저장소(`trusted-hooks.json`), 저장소 루트의 `gito.json` 훅 로더, 해시 고정 | M |
| 5 | `gito hooks`(목록, 신뢰 상태, `trust`/`untrust`)와 `gito run <name>`, 확인 화면과 결과 뷰어 UI, i18n 4개 언어, `docs/commands.md` | M |
| 6 | 메뉴 통합(구분선 아래 훅 표시), `completion.go`의 `run <name>` 자동완성 | S |
| 7 | `output: "terminal"` 모드(`tea.ExecProcess` 도입) | S |
| 8 | SECURITY.md, README, 사용자 가이드 문서, CHANGELOG, 로드맵 체크박스 | S |

합계 L(1주 이상)입니다. 1~3단계만으로는 사용자에게 보이는 기능이 없고 실행 경로도 열리지 않습니다. 저장소 훅 지원(4단계)은 사용자 훅만 먼저 출시한 뒤 분리해서 출시할 수도 있습니다(Q1).

## 9. 검토한 대안

| 대안 | 장점 | 단점 | 판단 |
| --- | --- | --- | --- |
| A. 셸 문자열(`"cmd": "make lint && echo ok"`)을 `sh -c`로 실행 | 작성이 쉽고 파이프를 쓸 수 있음 | 치환 값이 셸에 해석되어 주입 경로가 생김. Windows와 POSIX가 다름. CONTRIBUTING의 "셸 문자열 금지" 규칙과 충돌 | 비채택 |
| B. 인자 배열만 허용 (제안) | 주입 경로가 없고 OS 차이가 작음 | 파이프나 리다이렉션이 필요하면 사용자가 스크립트 파일을 만들어야 함 | 채택 |
| C. 저장소 훅 완전 금지 | 가장 단순하고 안전함 | 팀 공유 불가 | 기본값으로 채택(5.2) |
| D. 저장소 훅을 해시 고정 옵트인으로 허용 | 팀 공유 가능. 변경 시 재확인 | 신뢰 저장소 구현과 UX가 늘어남 | 사용자 설정 스위치 뒤에서 허용 |
| E. 순수 TOFU(처음 보고 자동 신뢰) | 마찰이 적음 | 처음 열 때 이미 악성일 수 있음 | 비채택 |
| F. git 별칭(`git config alias`)이나 `.git/hooks` 활용 | 새 기능이 필요 없음 | 메뉴 통합이 안 되고 gito가 별칭을 파싱해야 함. 별칭은 셸을 거칠 수 있음 | 비채택 |
| G. 실행 파일 허용 목록(`allowed_commands`)을 별도 설정으로 요구 | 실행 가능한 프로그램을 더 좁게 제한 | 설정이 이중화되어 번거롭고, 사용자 설정은 이미 신뢰 대상임 | 저장소 훅에만 적용하는 방안을 Q2에서 질문 |
| H. 플러그인(WASM, Lua 등) | 샌드박싱 가능 | 의존성과 복잡도가 큼. 비목표 | 비채택 |
| I. 환경 변수 전부 상속 | 구현이 단순하고 도구 호환성 높음 | API 키 유출 위험 | 비채택, 최소 집합과 `env_passthrough` 사용 |

## 10. 메인테이너에게 묻는 질문 (모두 결정됨, 11절 참조)

1. [결정됨] 1차 릴리스를 사용자 설정 훅만으로 제한하고, 저장소 훅(해시 고정 신뢰)은 별도 릴리스로 미룰까요? 또는 처음부터 5.2의 B안을 포함할까요?
2. [결정됨] 저장소 훅에만 `allowed_commands` 같은 실행 파일 허용 목록을 사용자 설정에서 요구하는 방안(대안 G)이 필요할까요?
3. [결정됨] 저장소 훅에서 셸 인터프리터와 `-c`류 옵션을 거부하는 휴리스틱(5.3)이 우회 가능성을 감수할 만큼 가치가 있을까요? 아니면 저장소 훅은 항상 확인만 하고 이 검사는 빼는 편이 나을까요?
4. [결정됨] 저장소 `gito.json`을 훅 로더가 저장소 루트에서만 찾도록 하면 기존 `Load()`(CWD 기준)와 동작이 달라집니다. 이 차이를 허용할까요, 아니면 `Load()`도 함께 루트 기준으로 바꿀까요(기존 사용자에게 영향)?
5. [결정됨] 훅 호출 방식을 `gito run <name>` 별도 서브커맨드로 둘까요, 내장 명령처럼 `gito <name>`으로도 허용할까요? 후자는 `isKnown`과 `argCommands`, 자동완성을 모두 바꿉니다.
6. [결정됨] Windows에서 프로세스 트리 종료 방식(`taskkill /T` 대 Job Object)과 1차 지원 범위(Windows 훅을 1차에 포함할지)를 어떻게 할까요?
7. [결정됨] `output: "terminal"` 모드를 1차에 포함할까요? 이는 `tea.ExecProcess`를 저장소에 처음 도입하는 변경입니다.
8. [결정됨] 신뢰 저장소 위치를 `~/.config/gito/trusted-hooks.json`로 고정해도 될까요? `XDG_CONFIG_HOME` 지원이 필요한가요? 현재 `internal/config`는 `~/.config/gito`를 홈 디렉터리 기준으로 고정해 씁니다.
9. [결정됨] 훅이 `context: "file"`이나 `"commit"`처럼 화면별로 값을 받는 기능을 1차에 포함할까요? 포함하면 `status`, `log` 화면의 키 바인딩과 모델을 수정해야 합니다.

## 11. 결정 사항

위 질문(Q1~Q9)에 대해 채택한 기본값입니다.

- Q1: 첫 릴리스는 사용자 설정 훅을 제공하고, 저장소 훅은 `hooks_policy.allow_repo_hooks`(기본 `false`) 뒤에서만 허용합니다. 저장소 훅은 SHA-256 해시로 고정한 신뢰를 요구합니다(5.2의 A안 기본값에 B안 옵트인).
- Q2: `allowed_commands` 허용 목록은 도입하지 않습니다.
- Q3: 저장소 훅에 대해 셸 인터프리터와 `-c`류 옵션을 거부하는 휴리스틱을 유지합니다. 우회 가능하다는 점을 문서에 명시합니다.
- Q4: 훅 로더는 저장소 루트의 `gito.json`만 찾습니다. 기존 `config.Load()`의 CWD 동작은 바꾸지 않습니다.
- Q5: `gito run <name>` 서브커맨드만 제공하고 `gito <name>`은 제공하지 않습니다.
- Q6: Windows는 최선 노력으로 포함합니다. 프로세스 트리 종료는 `taskkill /T /F`, POSIX는 `Setpgid`를 씁니다.
- Q7: `output: "terminal"`은 포함하되 이후 단계(7단계)에서 `tea.ExecProcess`로 구현합니다.
- Q8: 신뢰 저장소는 `~/.config/gito/trusted-hooks.json`로 고정하고 `XDG_CONFIG_HOME`은 지원하지 않습니다.
- Q9: `context`는 첫 릴리스에서 `global`만 지원합니다. `file`과 `commit`은 검증 단계에서 미지원으로 거부합니다.
