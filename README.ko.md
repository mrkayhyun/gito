<div align="center">

# gito

**터미널에서 필요한 Git 작업만 골라 실행하세요.**

같은 파일에서 필요한 부분만 커밋하고, 변경 이력을 검색하고, 충돌을 한 구간씩 해결하세요.

[![CI](https://github.com/mrkayhyun/gito/actions/workflows/ci.yml/badge.svg)](https://github.com/mrkayhyun/gito/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mrkayhyun/gito?sort=semver)](https://github.com/mrkayhyun/gito/releases)
[![Release downloads](https://img.shields.io/github/downloads/mrkayhyun/gito/total?label=release%20downloads)](https://github.com/mrkayhyun/gito/releases)
[![MIT](https://img.shields.io/badge/license-MIT-yellow.svg)](LICENSE)

[English](README.md) · 한국어

[설치](#설치) · [명령어 19개](#명령어) · [단축키](docs/commands.md) · [FAQ(영문)](docs/faq.md) · [lazygit·gitui 비교(영문)](docs/comparison.md) · [기여 방법](CONTRIBUTING.md)

<img src="docs/demo.gif" alt="gito에서 server.toml의 두 번째 변경 구간만 스테이징하고 timeout을 검색해 커밋을 연 뒤, gito graph에서 병합된 브랜치를, gito log에서 병합 배지와 그래프 레인, 병합 필터를 보고 병합 커밋의 부모별 변경 내용을 여는 모습" width="920">

</div>

## 설치

먼저 터미널에서 `git`을 실행할 수 있는지 확인하세요. 아래 방법 중 하나로 gito를 설치하면 됩니다.

| 환경 | 설치 방법 |
| --- | --- |
| macOS 또는 Linux에서 Homebrew 사용 | `brew install mrkayhyun/tap/gito` |
| Go 1.25 이상 | `go install github.com/mrkayhyun/gito@latest` |
| macOS, Linux, Windows | [최신 릴리스](https://github.com/mrkayhyun/gito/releases/latest)에서 운영체제와 CPU에 맞는 파일을 내려받아 압축을 풀고 실행 파일을 `PATH`에 추가합니다. |

`gito version`으로 설치를 확인하세요. `go install`로 설치했고 `GOBIN`을 따로 지정하지 않았다면 `$(go env GOPATH)/bin`을 `PATH`에 추가하세요.

## Git 저장소에서 시작하기

`gito`를 실행해 메뉴에서 작업을 고르거나 원하는 명령을 바로 입력하세요. 작업을 마치고 화면을 닫으면 셸로 돌아옵니다. SSH에서도 사용할 수 있고 한국어·영어·일본어·중국어를 지원합니다.

```bash
gito status       # 스테이징할 변경 사항 검토
gito log src/     # 특정 디렉터리의 변경 이력 검색
gito blame main.go
```

### 파일의 일부만 스테이징하기

데모에서는 `server.toml`에서 작업자 수와 로그 수준을 함께 바꿨습니다. 다음 커밋에는 로그 수준 변경만 담아 보겠습니다.

1. `gito status`에서 수정한 텍스트 파일을 선택하고 `d`를 누릅니다.
2. `n`으로 다음 변경 구간(hunk)을, `p`로 이전 구간을 선택합니다. 방향키는 화면만 스크롤합니다. 선택한 구간에는 `▶`가 표시됩니다.
3. `Space`로 선택한 구간만 스테이징하고 `q`로 목록에 돌아갑니다. 다른 변경이 남아 있으면 같은 파일이 **Staged**와 **Unstaged**에 모두 보입니다. **Staged**에서 같은 방법으로 특정 구간의 스테이징을 해제할 수 있습니다.

작업 파일은 그대로 유지됩니다. 미리보기 이후 파일이나 인덱스가 바뀌었다면 `r`로 새로고침하고 다시 확인하세요. 파일 생성·삭제, 스테이징된 이름 변경, 바이너리, 모드 변경, 심볼릭 링크, 서브모듈, 충돌은 파일 단위 작업이나 Git 명령을 사용하세요.

### 커밋 검색하기

`gito log`에서 `/`를 누르고 커밋 제목, 작성자, 해시 중 하나를 입력하세요. 데모에서는 `timeout`으로 커밋 9개 중 1개를 찾습니다. `Enter`를 누르면 검색이 확정되고 필요한 경우 아직 불러오지 않은 이력까지 검색합니다. 다시 `Enter`를 누르면 해당 커밋의 변경 내용을 볼 수 있습니다.

### 병합과 브랜치 구조 보기

`gito graph`를 실행하면 브랜치와 병합이 레인으로 그려지고, 커밋마다 브랜치, 태그, HEAD가 표시됩니다. `gito log`에서는 병합 커밋 앞에 `[merge ×2 ← feature/metrics]` 같은 배지가 붙습니다. `t`를 누르면 목록 옆에 같은 레인을 그리고, `m`을 누르면 병합 커밋만 보거나 병합 커밋을 뺍니다. 병합 커밋의 상세 화면에서 `p`를 누르면 결합 diff에서 각 부모와의 diff로 차례로 바뀝니다. 데모에서는 기능 브랜치 두 개를 `main`에 병합했습니다.

### 충돌 해결하기

리베이스나 체리픽 중 충돌이 나면 [충돌 해결 화면](docs/commands.md#conflict)이 열립니다. 진행 중인 병합을 포함해 `gito conflict`로 다시 열 수 있습니다. 화면에 표시된 양쪽 이름을 확인하고 구간별로 `o`, `t`, `b`(양쪽)를 선택한 뒤 `w`로 파일을 저장하고 스테이징합니다. 모든 충돌을 해결한 뒤 `c`로 작업을 이어가거나 `A`로 중단할 수 있습니다. `q`로 화면만 닫으면 진행 상태가 유지됩니다.

## 명령어

런처에는 기본 명령 19개가 표시됩니다. `gito hooks`와 `gito run <name>`은 셸에서 직접 실행하세요. 메뉴에서 이동하려면 `↑`와 `↓`를, 처음 10개 항목을 바로 실행하려면 `1`~`9`와 `0`을 사용합니다.

| 명령 | 기능 | 주요 키 |
| --- | --- | --- |
| [`status`](docs/commands.md#status) | 파일 전체 또는 선택한 변경 구간만 스테이징 | `d` 차이 보기 · `n` / `p` 구간 이동 · `Space` 적용 |
| [`commit`](docs/commands.md#commit) | 5단계로 커밋 메시지 작성 | `y` 커밋 · `e` 편집 · 확인 화면에서 `a` 이전 커밋 수정 |
| [`log [option] [path...]`](docs/commands.md#log) | 제목·작성자·해시·변경 내용·날짜로 커밋 검색 | `/` 검색 · `m` 병합 필터 · `t` 그래프 · `Enter` 검색 확정 후 다시 눌러 상세 보기 |
| [`branch`](docs/commands.md#branch) | 브랜치 검색·전환·생성·이름 변경·삭제 | `Enter` 전환 · `Ctrl+B` 생성 · `Ctrl+R` 이름 변경 |
| [`diff`](docs/commands.md#diff) | 브랜치나 태그 두 개 비교 | `Enter`로 기준과 대상을 차례로 선택 |
| [`stash`](docs/commands.md#stash) | 추적 중인 파일의 변경 사항을 임시 저장하거나 복원 | `s` 파일 선택 · 선택 화면에서 `h` 구간 보기 · `p` 복원 후 제거 |
| [`tag`](docs/commands.md#tag) | 태그 생성·푸시·삭제 | `c` 생성 · `p` 푸시 · `d` 상세 보기 |
| [`remote`](docs/commands.md#remote) | 원격 변경 사항을 가져오고 커밋 차이 확인 | `f` 선택한 원격에서 가져오기 · `F` 전체 · `r` 새로고침 |
| [`reflog`](docs/commands.md#reflog) | 이전 커밋을 새 브랜치로 복구 | `b` 선택한 지점에서 브랜치 생성 |
| [`blame [file]`](docs/commands.md#blame) | 각 줄을 마지막으로 변경한 커밋 확인 | `Enter` 파일 선택 |
| [`graph`](docs/commands.md#graph) | 브랜치와 병합을 선으로 그린 커밋 그래프, 브랜치·태그·HEAD 표시 | `Enter` 상세 · `a` 원격 브랜치 |
| [`sync`](docs/commands.md#sync) | 현재 브랜치 fetch, fast-forward pull, push. 브랜치 이름을 입력하면 lease 조건으로 강제 push | `f` fetch · `l` pull · `p` push · `P` 강제 push |
| [`pr`](docs/commands.md#pr) | 현재 브랜치의 GitHub PR 상태 보기, 내 PR과 리뷰 요청 받은 PR 목록, PR 체크아웃, 새 PR 만들기 (`gh` 사용) | `tab` 보기 전환 · `c` 체크아웃 · `n` 새 PR |
| [`rebase`](docs/commands.md#rebase) | 커밋 순서 변경·합치기·메시지 수정·제외 | `K` / `J` 이동 · `Enter` 검토 · `y` 실행 |
| [`cherry-pick`](docs/commands.md#cherry-pick) | 다른 브랜치에서 선택한 커밋 적용 | `Space` 선택 · `Enter` 검토 · `y` 실행 |
| [`conflict`](docs/commands.md#conflict) | 병합·리베이스·체리픽 충돌 해결 | `o` / `t` / `b` 한쪽 또는 양쪽 선택 · `w` 저장 후 스테이징 |
| [`undo`](docs/commands.md#undo) | 이전 HEAD로 되돌리기 | `s` soft · `h` hard · `y` 확인 |
| [`worktree`](docs/commands.md#worktree) | 워크트리 추가·삭제 | `a` 추가 · `n` 새 브랜치 · `D` 삭제 |
| [`config`](docs/commands.md#config) | 언어·테마·커밋 유형 설정 | `←` / `→` 변경 · `s` 저장 |
| [`hooks`](docs/commands.md#hooks) | 훅 목록 확인 및 저장소 훅 신뢰 관리 | `t` 신뢰 · `u` 해제 |
| [`run <name>`](docs/commands.md#run) | 실행할 훅의 명령과 인자 확인 후 실행 | `y` 실행 · `Esc` 취소 |

`gito undo`는 브랜치 전환 직후에는 실행되지 않습니다. 이전 브랜치로 돌아가려면 `git switch -`를 사용하세요. `hard`는 커밋하지 않은 변경을 잃을 수 있으므로 먼저 `gito status`로 확인하세요.

`gito help`로 전체 명령을 확인하세요. `gito config`는 저장소 밖에서도 실행됩니다. 설치 후 무언가 동작하지 않으면 [`gito doctor`](docs/commands.md#doctor)를 실행하세요. git, 설정 파일, 훅, AI 제공자 설정을 점검하며 키 값은 출력하지 않습니다. 일반 목록에서는 `Esc`로 나가고, 상세 화면에서는 `q` 또는 `Esc`로 돌아갑니다.

### 셸 자동완성

```bash
# bash (~/.bashrc)
source <(gito completion bash)
# zsh (~/.zshrc, compinit 이후)
source <(gito completion zsh)
# fish
gito completion fish > ~/.config/fish/completions/gito.fish
```

## 설정 (선택)

커밋 타입을 팀 규칙에 맞게 정의할 수 있습니다. 다음 순서로 설정을 찾습니다.

1. `./gito.json` (현재 디렉터리에서 우선 적용)
2. `~/.config/gito/config.json`

```json
{
  "lang": "ko",
  "theme": "auto",
  "commit_types": [
    {"key": "feat",  "label": "feat      새로운 기능"},
    {"key": "fix",   "label": "fix       버그 수정"},
    {"key": "docs",  "label": "docs      문서 변경"}
  ]
}
```

`"protected_branches": ["main", "release/*"]`를 넣으면 일치하는 브랜치를 `gito branch`에서 삭제할 수 없고 `gito sync`에서 강제 push할 수 없습니다. `*`는 `/`를 넘어 일치하지 않습니다. 설정 파일은 하나만 읽으므로, 저장소에 `./gito.json`이 있으면 그 파일에도 넣으세요.

설정 파일을 직접 편집하는 대신 `gito config`로 `lang`, `theme`, `commit_types`를 TUI에서 바꿀 수 있습니다.
위 파일에 저장하며(없으면 `~/.config/gito/config.json`을 만듭니다) 다른 키는 그대로 두고, 변경 내용은 다음 실행부터 적용됩니다.

설정이 없으면 Conventional Commits 기반 기본값(feat/fix/docs/style/refactor/test/chore)을 사용합니다.

색상은 터미널 배경(라이트/다크)에 맞춰 자동으로 바뀝니다. 터미널이 배경색을 알려주지 않는 환경(일부 SSH/tmux)에서는
`"theme": "light"` / `"dark"` 또는 `GITO_THEME=light|dark`로 지정하세요(환경변수가 우선). `NO_COLOR=1`이면 색을 끕니다.

`lang`은 `GITO_LANG`과 시스템 언어보다 우선합니다. `keys.menu`로 [런처 키](docs/commands.md#launcher-menu)를 바꿀 수 있습니다.

### 커밋 메시지 제안 (선택)

[AI 제공자 설정](docs/ai-commit.md)을 마친 뒤 `gito commit`의 **유형 선택** 화면에서 `a`를 누르면 스테이징한 변경 내용이 설정한 모델로 전송됩니다. 먼저 `git diff --cached`로 민감한 정보가 없는지 검토하세요. **최종 확인** 화면의 `a`는 이전 커밋을 수정합니다.

## 사용자 정의 훅

직접 등록한 명령을 gito에서 실행할 수 있습니다. 훅은 런처 메뉴의 내장 명령 아래에 표시되며(번호 단축키 없음), `gito run <name>`으로 바로 실행할 수도 있습니다. 훅은 사용자가 선택할 때만 실행되고, 스스로 실행되지 않습니다.

```json
{
  "hooks_policy": {"allow_repo_hooks": false},
  "hooks": [
    {"name": "lint", "title": "린트 실행", "command": "make", "args": ["lint"], "timeout_sec": 120},
    {"name": "pr", "command": "gh", "args": ["pr", "create", "--head", "{branch}", "--fill"], "output": "terminal"}
  ]
}
```

- `command`와 `args`는 셸 문자열이 아니라 인자 배열입니다. 치환 자리표시자는 `{repo}`, `{branch}`, `{head}`입니다.
- `output`은 `capture`(기본, 출력을 스크롤 뷰어에 표시, 기본 타임아웃 60초와 최대 600초, 출력 1 MiB 제한, `esc`로 취소) 또는 `terminal`(터미널을 훅에 넘김, 타임아웃 없음)입니다.
- 훅은 최소한의 환경 변수만 받습니다. 비밀 값처럼 보이는 변수는 사용자 훅의 `env_passthrough`에 적은 경우에만 전달됩니다.
- 실행 전에 확인 화면이 정확한 명령줄을 보여 줍니다.
- `~/.config/gito/config.json`의 훅은 본인이 쓴 것으로 취급합니다. 저장소 `gito.json`의 훅은 사용자 설정에서 `hooks_policy.allow_repo_hooks`를 `true`로 켜고 `gito hooks`에서 `t`로 저장소를 신뢰하기 전에는 비활성입니다. 신뢰는 `hooks` 섹션에만 적용되므로 훅이 호출하는 스크립트의 변경은 검증하지 않습니다. 자세한 내용은 [SECURITY.md](SECURITY.md)와 [docs/commands.md](docs/commands.md#hooks)(영어)를 보세요.

## 소스에서 빌드하기

```bash
git clone https://github.com/mrkayhyun/gito && cd gito
go build -o gito .
./gito version
```

선택 사항으로 `./install.sh`를 실행하면 `~/.local/bin`에 설치하고 `~/.zshrc`에 `PATH` 설정을 추가합니다. `INSTALL_DIR`로 경로를 변경할 수 있습니다. 제거하려면 같은 경로를 지정하고 `./install.sh --uninstall`을 실행하세요.

## 개발

Go와 [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss)를 사용합니다. 화면별 모델은 `internal/ui`, Git 명령 실행은 `internal/git`에 있습니다. [한글 번역 가이드](docs/translation-guide.ko.md)와 [데모 녹화 방법](docs/README.md)을 참고하세요.

```bash
go build ./...     # 빌드
go vet ./...       # 정적 분석
go test -race ./...      # 테스트 (git 계층은 임시 저장소로 검증)
```

`internal/git`의 함수는 실제 임시 Git 저장소를 생성해 end-to-end로 테스트합니다.
새 git 헬퍼를 추가할 때는 대응하는 테스트를 함께 작성해 주세요.

## 기여

이슈와 풀 리퀘스트를 환영합니다. 자세한 내용은 [CONTRIBUTING.md](CONTRIBUTING.md)를 참고하세요.

앞으로의 계획과 우선순위는 [로드맵](docs/ROADMAP.md)에서 확인할 수 있습니다.

보안 문제는 공개 이슈 대신 비공개로 제보해 주세요. [SECURITY.md](SECURITY.md)에 절차가 있습니다.

## 라이선스

[MIT](LICENSE) © mrkayhyun
