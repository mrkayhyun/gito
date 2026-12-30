# gito 완성도 향상 계획

작성 기준: 원격 `main` 597b93d(`chore: release v1.6.0 (#76)`), 2026-12-28. 이 문서는 [ROADMAP.md](../ROADMAP.md)의 항목을 바꾸지 않고, "지금 무엇이 덜 끝났고 무엇부터 할지"를 한 장에 모은 실행 계획입니다. 규모는 ROADMAP과 같은 기준입니다: S(하루 이내), M(며칠), L(1주 이상). 규모와 효과는 모두 추정입니다.

## 1. 현재 수준

저장소와 GitHub에서 직접 확인한 사실입니다.

| 영역 | 상태 | 근거 |
| --- | --- | --- |
| 기능 | 서브커맨드 19개(commit, log, branch, status, stash, tag, remote, diff, reflog, blame, rebase, cherry-pick, conflict, undo, worktree, config, sync, hooks, run), UI 4개 언어 | `main.go`의 `dispatch`, `internal/i18n/messages.go` |
| 코드 규모 | Go 파일 약 2만 7천 줄(테스트 포함) | `wc -l $(git ls-files '*.go')` |
| 테스트 | 모든 패키지 `go test ./...` 통과. ROADMAP 기준 커버리지는 `internal/git` 약 84%, `internal/ai` 약 80%, `internal/config` 약 89%, `internal/hooks` 약 87% | 로컬 실행, `docs/ROADMAP.md` |
| CI | gofmt, build, vet, `go test -race`, gosec, 설치 스모크, shellcheck. ubuntu·macOS × Go 1.24·stable, Windows는 build와 test | `.github/workflows/ci.yml` |
| 배포 | 태그 기반 GoReleaser, 6개 OS/아키텍처 아카이브, Homebrew tap, `go install`, `install.sh` | `.goreleaser.yaml`, `release.yml` |
| 릴리스 | GitHub 최신 릴리스는 **v1.5.0**(2026-12-11). v1.6.0은 CHANGELOG와 릴리스 PR(#76)까지 병합됐지만 태그가 없습니다 | `gh release list`, `git tag` |
| 문서 | README(영/한), 명령별 키 표, 파괴적 동작 표, AI 커밋 안내, 번역 가이드, 설계 문서 3개 | `docs/` |
| 공개 지표 | 스타 3, 포크 1, 릴리스 자산 다운로드 누적 123회(v1.5.0 21회) | `gh repo view`, releases API, 2026-12-28 |
| 열린 이슈 | 패키징 4건(#43 Scoop, #44 AUR, #45 nix, #46 winget), 지표 기록 1건(#56) | `gh issue list` |
| 열린 PR | #77 gosec 2.29.0 → 2.31.0(Dependabot). CI 실패는 macOS 러너 미배정 때문이며 코드 문제는 아닙니다 | 작업 지시 |

정리하면 기능과 테스트, CI는 개인 오픈소스 도구로서 높은 편이고, 약한 곳은 **배포 채널, 릴리스 실행, 첫 사용자 유입**입니다. 사용자 수가 적은 상태(스타 3)라서 기능을 더하기보다 "찾고, 설치하고, 믿을 수 있게" 만드는 일이 효과가 큽니다(추정).

## 2. 빠진 기능

ROADMAP P4에서 아직 열린 항목 중 사용자가 바로 체감할 것들입니다.

| ID | 항목 | 규모 | 왜 중요한가 |
| --- | --- | --- | --- |
| A2 | `gito merge`(충돌은 기존 충돌 화면으로) | M | 충돌 도우미가 merge를 이미 다루지만 merge를 시작하는 명령이 없습니다 |
| A1 후속 | `--force-with-lease` push와 보호 브랜치 연동 | S~M | v1.7 마일스톤 항목 |
| B3 | `gito doctor` | S | 설치 직후 문제(git 버전, 설정 오류, 훅 신뢰)를 혼자 해결하게 합니다. 온보딩과 직결 |
| G1 후속 | AI로 보낼 diff 미리 보기 화면 | S~M | 가리기와 크기 제한은 끝났고 "무엇이 나가는지 보여 주기"만 남았습니다 |
| G3 | `gito changelog`(Conventional Commits 범위 초안) | M | CHANGELOG를 릴리스 PR에서 손으로 옮기는 현재 절차를 줄입니다 |
| H1 | `gito hooks trust/untrust` | S~M | 훅 신뢰를 CLI로 관리 |
| D1 | 모든 화면의 키 설정 | L | 가장 큰 남은 항목. 화면 단위로 쪼개야 합니다 |
| F1, D2 | `--plain`, `NO_COLOR`, 테마 | M | 접근성과 스크립트 사용 |
| C2 | 브라우저로 열기(`o`) | S | 작은 good first issue 후보 |

## 3. 품질·테스트·CI 과제

| 우선순위 | 과제 | 규모 | 내용 |
| --- | --- | --- | --- |
| 높음 | PR #77 정리 | S | 러너 문제라면 재실행으로 끝납니다. gosec 버전 상승으로 새 경고가 나오는지 확인 후 병합(오너) |
| 높음 | 로컬 커밋 bfed9f8(AI 가리기 경계 테스트) 반영 | S | `ai-mask-boundary` 작업트리에만 있습니다. 검토 후 PR로 올릴지 결정(오너) |
| 중간 | 패키징 매니페스트 검증 테스트 | S | 저장소에 넣는 Scoop/winget/AUR 파일의 버전·URL·해시 형식이 GoReleaser 이름 규칙과 맞는지 `go test`로 고정합니다(이번 작업에서 추가) |
| 중간 | GoReleaser 설정 검사 | S | CI에 `goreleaser check`를 넣으면 릴리스 당일 설정 오류를 미리 잡습니다 |
| 중간 | macOS 러너 의존 줄이기 | S | 러너 미배정으로 PR이 빨갛게 되는 일이 있었습니다. macOS 잡을 필수 검사에서 빼거나 `timeout-minutes`를 두는 방안(오너 결정) |
| 낮음 | Windows `-race` 미실행 | - | 사유가 문서에 있고 Linux가 대신합니다. 현 상태 유지 |
| 낮음 | 대형 저장소 벤치마크(E1 나머지) | M | 10만 커밋 저장소 생성 스크립트와 기준 시간 |

## 4. 문서·온보딩 과제

| 우선순위 | 과제 | 규모 | 내용 |
| --- | --- | --- | --- |
| 높음 | v1.6.0 릴리스 노트 초안 | S | CHANGELOG를 바탕으로 사용자 관점 요약, 동작 변경과 업그레이드 주의점(이번 작업에서 추가) |
| 높음 | README 설치 표에 새 채널 추가 | S | 패키징 이슈의 완료 기준 |
| 중간 | ROADMAP "최신 릴리스 v1.6.0" 표기 정정 | S | 실제 태그는 v1.5.0입니다. v1.6.0 태그를 밀면 저절로 맞습니다 |
| 중간 | FAQ와 "gito vs lazygit" 짧은 비교(I3) | S | 처음 온 사람이 "왜 이걸 쓰나"를 30초 안에 알게 합니다 |
| 중간 | G2 로컬 모델(Ollama) 절 확장 | S | 유료 API 키 없이 AI 기능을 쓰는 길. 코드 변경 없음 |
| 낮음 | man 페이지(I2) | S | 패키지 관리자 사용자가 기대합니다 |

## 5. 배포 과제

열린 이슈 4건이 모두 여기에 해당합니다. 외부 계정이나 저장소가 필요한 부분만 오너에게 남기고, 나머지는 저장소 안에서 준비할 수 있습니다.

| 이슈 | 채널 | 저장소 안에서 할 수 있는 것 | 오너가 해야 하는 것 | 규모 |
| --- | --- | --- | --- | --- |
| #43 | Scoop | `packaging/scoop/gito.json`(autoupdate 포함). bucket 없이 URL로 바로 설치 가능 | bucket 저장소(`scoop-bucket`)를 만들지, GoReleaser `scoops:`로 자동 게시할지 결정 | S |
| #46 | winget | `packaging/winget/` 매니페스트 3종(portable zip) | Windows에서 `winget validate`, microsoft/winget-pkgs에 PR 제출. 패키지 ID(`mrkayhyun.gito`) 확정 | S |
| #44 | AUR | `packaging/aur/PKGBUILD`와 `.SRCINFO` | **이름 충돌**: AUR에 다른 프로젝트(AlvaroHoux/gito)의 `gito-bin`이 이미 있습니다. 패키지 이름(예: `gito-tui-bin`)과 `conflicts` 처리 결정, AUR 계정으로 업로드 | S |
| #45 | nix | `buildGoModule` derivation 초안 | `vendorHash`는 nix가 있는 환경에서 계산해야 합니다. nixpkgs에 올릴지, 저장소 flake로 둘지 결정 | S~M |
| - | 릴리스 자동화 | 릴리스 후 매니페스트 해시를 갱신하는 스크립트 | v1.6.0 태그 push | S |

## 6. 우선순위와 순서

| 순서 | 항목 | 규모 | 오너 승인 필요 |
| --- | --- | --- | --- |
| 1 | v1.6.0 릴리스 노트 초안 | S | 아니오(태그 push는 필요) |
| 2 | Scoop·winget 매니페스트와 README(#43, #46) | S | 아니오(게시는 필요) |
| 3 | AUR PKGBUILD와 README(#44) | S | 아니오(이름과 업로드는 필요) |
| 4 | 매니페스트 검증 테스트와 해시 갱신 스크립트 | S | 아니오 |
| 5 | v1.6.0 태그 push, PR #77 병합, bfed9f8 PR | S | **예** |
| 6 | nix derivation(#45) | S~M | nix 환경 필요 |
| 7 | B3 `gito doctor`, G1 미리 보기 | S~M | 아니오 |
| 8 | FAQ·lazygit 비교, G2 | S | 아니오 |
| 9 | v1.7 마일스톤(A1 강제 push, H1, I2) | M | 신뢰 해시 범위는 예 |
| 10 | A2 merge, D1 화면별 키 | M~L | 아니오 |

핵심 과제 세 가지는 다음과 같습니다.

1. **릴리스를 실제로 내보내기**: v1.6.0이 병합만 되고 태그가 없어 사용자는 아직 v1.5.0을 받습니다.
2. **패키지 채널 4개 열기**: Windows(Scoop, winget)와 Linux(AUR, nix) 사용자가 지금은 아카이브를 손으로 풀어야 합니다.
3. **온보딩 줄이기**: `gito doctor`, FAQ, 비교 문서로 첫 실행에서 막히는 지점을 없앱니다.

## 7. 측정

원격 수집은 하지 않습니다(ROADMAP "하지 않을 일"). 이슈 #56에 분기마다 공개 지표를 남깁니다. 2026-12-28 기준값은 스타 3, 포크 1, 릴리스별 다운로드 v1.5.0 21, v1.4.0 17, v1.3.0 35, v1.2.1 16, v1.2.0 11, v1.1.1 9, v1.0.0 14입니다. 패키지 채널을 연 뒤에는 채널별 설치 수를 알 수 없으므로(Homebrew tap은 통계가 없음) 릴리스 자산 다운로드 증가로 간접 확인합니다. Scoop, winget, AUR은 모두 GitHub 릴리스 자산을 내려받으므로 같은 지표에 잡힙니다.

분기 기록은 `docs/plan/metrics.sh <기간 시작일>`로 만듭니다. 이 스크립트는 `gh api`로 공개 지표를 읽기만 하고 게시하지 않습니다. 2026년 4분기 초안은 [metrics-2026-Q4.md](metrics-2026-Q4.md)에 있습니다.
