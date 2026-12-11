# gito

[English](README.md) · 한국어

**gito**는 터미널을 떠나지 않고 자주 쓰는 Git 작업을 대화형 TUI로 처리하는 경량 Git 헬퍼입니다. Go와 [Bubble Tea](https://github.com/charmbracelet/bubbletea) / [Lip Gloss](https://github.com/charmbracelet/lipgloss)로 만들어졌습니다.

```
gito - TUI git helper

Usage:
  gito commit    Interactive commit wizard (5-step, config-driven types)
  gito log       Scrollable log viewer  (↑/↓ navigate, enter: detail)
  gito branch    Fuzzy branch switcher / create / rename / delete
  gito status    Interactive stage / unstage / diff / discard
  gito stash     Stash list  (pop / apply / show diff / drop)
  gito tag       Tag manager (create / delete / push / show diff)
  gito remote    Remote list (fetch / ahead-behind status)
  gito diff      Compare two refs (branch/tag) and view the diff
  gito reflog    Browse reflog and recover commits into a new branch
  gito blame     Pick a file and view line-by-line blame
```

---

## 이 프로젝트를 만드는 목적

일상적인 Git 작업 대부분은 **"기억해야 할 명령과 플래그"** 때문에 느려집니다.
`git rebase -i`, `git reflog`, `git commit --amend`, `git push origin --delete <tag>` 같은
명령들은 강력하지만, 매번 정확한 문법을 떠올려야 하고 실수하면 되돌리기 어렵습니다.

gito의 목적은 이 마찰을 없애는 것입니다.

- **탐색 가능한 인터페이스**: 명령을 외우는 대신 목록에서 고르고 키 힌트를 따라갑니다.
- **안전한 기본값**: 파괴적인 작업(브랜치 삭제, 태그 원격 삭제 등)은 항상 확인 단계를 거칩니다.
- **터미널 네이티브**: 별도 GUI 앱 없이, SSH 세션이나 원격 서버에서도 그대로 동작합니다.
- **빠른 실행**: 단일 정적 바이너리로 배포되며 의존성이 없습니다.

## 왜 또 다른 Git 도구인가

이미 `lazygit`, `tig`, `gitui` 같은 훌륭한 도구가 있습니다. gito는 그것들을 대체하기보다,
다음과 같은 다른 지향점을 가집니다.

1. **명령 단위의 작은 도구 모음** — 하나의 거대한 대시보드가 아니라, `gito commit`, `gito tag`처럼
   목적이 분명한 하위 명령으로 나뉩니다. 필요한 화면에 바로 진입하고 끝나면 셸로 돌아옵니다.
2. **읽기 쉬운 최소 코드베이스** — 각 명령이 독립된 Bubble Tea 모델 하나로 구현되어,
   Go/TUI 입문자가 코드를 읽고 기여하기 쉽도록 설계했습니다. (학습·교육용으로도 적합)
3. **설정 기반 커밋 컨벤션** — 팀의 커밋 타입 규칙을 `gito.json`으로 정의해 커밋 마법사에 그대로 반영합니다.

## 프로젝트 개요

gito는 세 개의 계층으로 구성된 단순한 아키텍처를 따릅니다.

```
main.go                 // 서브커맨드 라우팅 + help
└── internal/
    ├── git/            // git CLI를 감싸는 얇은 함수 계층 (부수효과 격리 + 테스트 대상)
    ├── ui/             // 각 명령의 Bubble Tea 모델 (Model/Update/View)
    ├── config/         // gito.json / ~/.config/gito 로딩
    └── style/          // Lip Gloss 공용 스타일 팔레트
```

- **`internal/git`**: 모든 `git` 하위 프로세스 호출을 이 계층에 격리합니다. UI는 여기 함수만 호출하며,
  이 계층은 실제 임시 저장소를 만들어 단위 테스트합니다.
- **`internal/ui`**: 명령마다 `xxxModel`을 두고 `list → detail/input` 패턴(목록 pane + 상세/입력 pane)을
  반복 사용해 일관된 조작감을 제공합니다.
- **설계 원칙**: 상태는 모델에, 부수효과는 git 계층에. UI는 순수 함수(`Update`)로 유지해 테스트와 추론이 쉽습니다.

### 명령별 기능 요약

| 명령 | 설명 | 주요 키 |
|------|------|---------|
| `commit` | 5단계 커밋 마법사(타입→스코프→제목→본문→확인), `gito.json`으로 타입 커스터마이즈 | `y` 커밋, `a` amend, `e` 편집 |
| `log` | 스크롤 가능한 커밋 로그, 상세 diff 보기, 제목·작성자·해시로 검색(enter 시 전체 히스토리 검색), `gito log <경로>...`로 해당 경로를 변경한 커밋만 보기 | `↑/↓` 이동, `/` 검색, `enter` 상세, `g/G` 처음/끝 |
| `branch` | 퍼지 필터 브랜치 전환 + 생성/이름변경/삭제 | `enter` 전환, `^b` 생성, `^r` 이름변경, `^d` 삭제, `^x` 강제삭제 |
| `status` | 파일 또는 텍스트 hunk 단위 스테이징/언스테이징, diff/discard | `space` 토글, `a` 전체 스테이지, `d` diff, `D` discard; diff에서 `n/p` hunk 선택, `space` 적용 |
| `stash` | 스태시 목록 관리 | `p` pop, `a` apply, `d` diff, `D` drop |
| `tag` | 태그 생성(경량/주석)/삭제/원격 push | `c` 생성, `p` push, `P` 원격삭제, `D` 삭제 |
| `remote` | 원격 목록, fetch, upstream ahead/behind | `f` fetch, `F` fetch all, `r` 새로고침 |
| `diff` | 두 ref(브랜치/태그) 선택 후 비교 | `enter` 선택(base→target) |
| `reflog` | reflog 탐색 및 커밋 복구(비파괴적: 새 브랜치 생성) | `b` 이 지점으로 브랜치 생성 |
| `blame` | 파일 선택 후 라인별 blame, `gito blame <파일>`로 바로 열기 | `enter` blame 보기 |
| `undo` | 이전 HEAD로 되돌리기(soft/hard), 브랜치 전환 직후에는 차단 | `s` soft, `h` hard, `y` 확인 |
| `config` | `lang`, `theme`, `commit_types`를 TUI로 바꿔 설정 파일에 저장(저장소 밖에서도 실행 가능) | `←/→` 변경, `enter` 열기, `s` 저장 |
| `hooks` | 사용자 정의 훅을 출처와 신뢰 상태와 함께 나열하고, 저장소 훅의 신뢰를 허용/해제 | `enter` 실행, `t` 신뢰, `u` 신뢰 해제 |
| `run <name>` | 사용자 정의 훅 하나를 확인 화면을 거쳐 실행 | `y`/`enter` 실행, `esc` 취소 |

명령별 키 바인딩 표는 [docs/commands.md](docs/commands.md)(영어)에 있습니다.

`gito undo`는 브랜치 전환 직후의 reset을 차단합니다. 이때 이전 HEAD로 reset하면
현재 브랜치가 다른 브랜치의 커밋으로 이동하기 때문입니다. 이전 브랜치로 돌아가려면
`git switch -`를 사용하고, 복구 지점을 직접 고르려면 `gito reflog`를 사용하세요.

### 파일의 일부만 스테이징하기

`gito status`에서 수정된 텍스트 파일을 선택하고 `d`를 누르세요. `n` / `p`로
다음 / 이전 hunk(변경 덩어리)를 선택하고 `space`로 스테이지합니다. **Staged**
목록의 파일을 열면 같은 키로 hunk를 언스테이지할 수 있습니다. 선택한 hunk는
`▶`로 표시되며, 방향키는 선택을 바꾸지 않고 화면만 스크롤합니다.

작업 파일은 그대로 유지하고 index만 변경합니다. 적용 후 diff는 자동으로 갱신됩니다.
미리보기 이후 파일이나 index가 바뀌면 적용을 중단하므로, `r`로 새로고침하고 다시 확인하세요.

일반 텍스트 파일의 수정을 지원합니다. 파일 생성/삭제, 스테이징된 이름 변경, binary,
파일 모드 변경, 심볼릭 링크, 서브모듈, 충돌은 이 화면에서 보기 전용이며 파일 단위 작업이나 Git을 사용하세요.

## 설치

### 1) Homebrew (macOS / Linux)

```bash
brew install mrkayhyun/tap/gito
```

### 2) go install

```bash
go install github.com/mrkayhyun/gito@latest
```

### 3) 설치 스크립트 (zsh)

저장소에서 빌드하고 `~/.local/bin`에 설치한 뒤 `~/.zshrc`의 PATH까지 자동 설정합니다.

```bash
git clone https://github.com/mrkayhyun/gito && cd gito
./install.sh
source ~/.zshrc   # 또는 새 터미널 열기
```

- 설치 위치 변경: `INSTALL_DIR=/usr/local/bin ./install.sh`
- 제거: `./install.sh --uninstall` (바이너리 + `~/.zshrc` 블록 삭제)
- `~/.zshrc`에는 마커 블록만 추가되며, 여러 번 실행해도 중복되지 않습니다(멱등).

### 4) 릴리스 바이너리 / 수동 빌드

[Releases 페이지](https://github.com/mrkayhyun/gito/releases)에서 OS/arch에 맞는 아카이브를
내려받아 압축을 풀고 `gito` 바이너리를 `PATH`에 두어도 됩니다. 직접 빌드하려면:

```bash
# 소스에서 빌드
git clone https://github.com/mrkayhyun/gito && cd gito
go build -o gito .

# 또는 go install
go install .
```

빌드 산출물은 의존성 없는 단일 바이너리입니다. `PATH`에 두고 사용하세요.
버전을 새기려면: `go build -ldflags "-X main.version=v1.0.0" -o gito .`

## 사용법

Git 저장소 안에서 원하는 하위 명령을 실행합니다.

```bash
gito status     # 변경 파일 스테이징/확인
gito commit     # 대화형 커밋 작성
gito log        # 히스토리 탐색
gito log src/   # src/를 변경한 커밋만
gito blame main.go   # 파일 blame 바로 열기
gito diff       # 두 브랜치/태그 비교
```

### 셸 자동완성

```bash
# bash (~/.bashrc)
source <(gito completion bash)
# zsh (~/.zshrc, compinit 이후)
source <(gito completion zsh)
# fish
gito completion fish > ~/.config/fish/completions/gito.fish
```

### 런처 메뉴

명령 이름을 외우지 않아도 됩니다. 인자 없이 `gito`만 실행하면 **대화형 런처 메뉴**가 열리고,
화살표(`↑/↓`)로 명령을 고르거나 숫자(`1`~`9`, `0`은 10번째)로 바로 선택해 실행할 수 있습니다.

```bash
gito            # 런처 메뉴 열기
gito menu       # (명시적으로) 런처 메뉴 열기
```

### 기타 명령

```bash
gito help       # 전체 명령 도움말 (gito -h / --help 동일)
gito version    # 버전 출력 (gito -v / --version 동일)
```

git 저장소가 아닌 곳에서 명령을 실행하면 친절한 안내 메시지를 출력하고 종료합니다.

### 종료 키 규칙

- 모든 목록 화면: `esc` 또는 `ctrl+c`로 종료 (필터가 없는 화면은 `q`로도 종료)
- 상세/diff 보기 화면: `q` 또는 `esc`로 목록으로 돌아가기


## 설정 (선택)

커밋 타입을 팀 규칙에 맞게 정의할 수 있습니다. 다음 순서로 설정을 찾습니다.

1. `./gito.json` (프로젝트 루트, 우선)
2. `~/.config/gito/config.json`

```json
{
  "theme": "auto",
  "commit_types": [
    {"key": "feat",  "label": "feat      새로운 기능"},
    {"key": "fix",   "label": "fix       버그 수정"},
    {"key": "docs",  "label": "docs      문서 변경"}
  ]
}
```

설정 파일을 직접 편집하는 대신 `gito config`로 `lang`, `theme`, `commit_types`를 TUI에서 바꿀 수 있습니다.
위 파일에 저장하며(없으면 `~/.config/gito/config.json`을 만듭니다) 다른 키는 그대로 두고, 변경 내용은 다음 실행부터 적용됩니다.

설정이 없으면 Conventional Commits 기반 기본값(feat/fix/docs/style/refactor/test/chore)을 사용합니다.

색상은 터미널 배경(라이트/다크)에 맞춰 자동으로 바뀝니다. 터미널이 배경색을 알려주지 않는 환경(일부 SSH/tmux)에서는
`"theme": "light"` / `"dark"` 또는 `GITO_THEME=light|dark`로 지정하세요(환경변수가 우선). `NO_COLOR=1`이면 색을 끕니다.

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

## 개발

```bash
go build ./...     # 빌드
go vet ./...       # 정적 분석
go test ./...      # 테스트 (git 계층은 임시 저장소로 검증)
```

`internal/git`의 함수는 실제 임시 Git 저장소를 생성해 end-to-end로 테스트합니다.
새 git 헬퍼를 추가할 때는 대응하는 테스트를 함께 작성해 주세요.

## 기여

이슈와 풀 리퀘스트를 환영합니다. 자세한 내용은 [CONTRIBUTING.md](CONTRIBUTING.md)를 참고하세요.

앞으로의 계획과 우선순위는 [로드맵](docs/ROADMAP.md)에서 확인할 수 있습니다.

보안 문제는 공개 이슈 대신 비공개로 제보해 주세요. [SECURITY.md](SECURITY.md)에 절차가 있습니다.

## 라이선스

[MIT](LICENSE) © mrkayhyun
