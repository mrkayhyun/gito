# 커뮤니티 번역 가이드

[English](translation-guide.md) · 한국어

프랑스어(`fr`)를 예로 들어 gito에 새 UI 언어를 추가하고 누락된 번역을 찾는 방법을 설명합니다. 작업을 시작하기 전에 관련 이슈에 댓글을 남기거나 새 이슈를 열어 중복 작업을 피하세요. 다른 언어를 추가할 때는 `fr`을 해당 언어의 ISO 639-1 소문자 두 글자 코드로 바꾸세요.

## 언어 감지와 폴백

현재 영어(`en`), 한국어(`ko`), 일본어(`ja`), 중국어(`zh`)를 지원합니다. [언어 감지 코드](../internal/i18n/i18n.go)와 [메시지 테이블](../internal/i18n/messages.go)에서 다음 동작을 확인할 수 있습니다.

- `Detect()`는 `GITO_LANG` → `LC_ALL` → `LC_MESSAGES` → `LANG` 순으로 **처음 인식한 언어**를 선택합니다. 지원하지 않는 값은 건너뛰며, 인식한 언어가 없으면 영어를 사용합니다. 설정 파일에 `lang` 값이 있으면 시작할 때 감지 결과를 덮어씁니다.
- 로케일 문자열은 앞부분의 언어 태그만 봅니다. `ja_JP.UTF-8`, `zh-Hant`, `ko_KR`은 각각 `ja`, `zh`, `ko`로 취급합니다. 대소문자를 구분하지 않고 앞뒤 공백도 무시합니다.
- `T`는 선택한 언어에 키가 없으면 영어 문구를, 영어에도 없으면 키 자체를 표시합니다. 따라서 화면에 영어가 나온다고 해서 모든 키가 등록되었다고 볼 수는 없습니다.

## 새 로케일 추가 절차

### 1. `internal/i18n/i18n.go` — 언어를 등록합니다

1. 언어 상수를 추가합니다. 기존 상수 옆에 둡니다.
   ```go
   Fr Lang = "fr"
   ```
2. `SetLang`의 `switch`에 새 코드를 추가합니다. 지원하지 않는 값은 무시(no-op)되므로, 여기에 빠지면 `gito.json`의 `"lang"`으로 새 언어를 고를 수 없습니다.
   ```go
   case En, Ko, Ja, Zh, Fr:
   ```
3. `parse`의 `switch`에 새 코드를 추가합니다. 여기에 빠지면 환경 변수로 새 언어를 감지할 수 없습니다.
   ```go
   case "fr":
       return Fr, true
   ```
4. 파일 맨 위의 패키지 문서를 고칩니다. "supports four languages"라는 문장을 새 언어 수와 목록에 맞게 바꿉니다.

### 2. `internal/i18n/messages.go` — 메시지 테이블을 추가합니다

1. 파일 맨 위의 `catalog` 맵에 새 언어를 등록합니다.
   ```go
   Fr: fr,
   ```
2. `en` 맵 전체를 복사해 새 맵을 만듭니다. 섹션 주석(`// ── menu (menu.go) ──` 같은 구분선)과 키 순서는 그대로 두면 리뷰할 때 영문과 나란히 비교하기 쉽습니다.
   ```go
   var fr = map[string]string{
       // ── errors / cli (main.go) ─────────────────────────────────────────────
       "err.unknown_command": "commande inconnue : ",
       // ...
   }
   ```
3. 복사한 값들을 새 언어로 번역합니다. `%s`, `%d` 같은 형식 지정자의 순서와 개수, `enter`와 `esc` 같은 키 이름을 유지하세요. 키(`"menu.prompt"` 같은 부분)는 절대 바꾸지 않습니다. 키는 코드에서 참조하는 고정 식별자입니다.
4. 파일 맨 위의 주석 "Keep the four tables in sync when adding new keys."에서 언어 개수를 새 개수에 맞게 고칩니다.
5. 번역할 줄 모르는 키가 있으면 영어 문장을 그대로 두고 PR 본문에 어느 키를 번역하지 못했는지 적습니다. 누락된 키보다 영어 문장이 낫습니다. 네이티브 스피커가 나중에 이어서 고칠 수 있습니다([CONTRIBUTING.md](../CONTRIBUTING.md)의 "Adding a new command" 3단계와 같은 원칙입니다).

### 3. 설정 화면에 언어를 등록합니다

[내부 설정 코드](../internal/config/save.go)의 `Languages` 목록 끝에 `"fr"`을 추가합니다. 이 목록은 `gito config`의 선택지와 저장 시 유효성 검사에 함께 쓰입니다. 등록을 빠뜨리면 환경 변수로는 프랑스어가 표시되어도 설정 화면에서 선택하거나 저장할 수 없습니다.

### 4. 기존 테스트의 가정을 확인합니다

1. [언어 테스트](../internal/i18n/i18n_test.go)의 `TestParse`의 케이스 표에 새 언어를 추가합니다. 최소한 코드 자체와, 지역·인코딩이 붙은 형태를 넣습니다.
   ```go
   {"fr", Fr},
   {"fr_FR.UTF-8", Fr},
   ```
2. **기존 미지원 언어 예시를 교체하세요.** `TestParse`의 `{"fr", En}` 같은 케이스, `TestDetect_UnsupportedLocaleFallsBackToEnglish`의 `fr_FR.UTF-8`, `TestSetLang`의 `SetLang(Lang("fr"))`가 그 예입니다. 새 언어가 지원 언어가 되면 이 케이스들은 실패합니다. 이 경우 아직 지원하지 않는 다른 코드(`de` 등)로 예시를 바꾸세요. 테스트를 지우지 말고 예시 코드만 바꿉니다.
3. [설정 검증 테스트](../internal/config/save_test.go)의 `TestValidate`에서도 `{Lang: "fr"}`를 잘못된 값으로 사용합니다. 아직 지원하지 않는 값으로 교체하고, `fr`이 유효한지 확인하세요.
4. [화면 테스트](../internal/ui/config_test.go)의 `TestConfigCycleLangAndTheme`은 언어 목록을 거꾸로 순환할 때 마지막 항목이 `zh`라고 가정합니다. `fr`을 끝에 붙였다면 기대값과 오류 문구를 함께 바꾸세요.

### 5. 언어 목록이 있는 문서를 갱신합니다

`internal/config/config.go`의 `Lang` 주석, [README](../README.md), [기여 가이드](../CONTRIBUTING.md), [PR 체크리스트](../.github/PULL_REQUEST_TEMPLATE.md)에서 언어 코드와 지원 언어 수를 확인하세요. 영문과 한글 번역 가이드도 함께 갱신합니다.

## 누락 키 확인 방법

저장소 루트에서 아래 테스트를 실행하세요. `TestCatalogKeyParity`가 `catalog`에 등록된 각 언어의 키를 영어와 양방향으로 비교합니다. 새 언어가 `catalog`에 빠져 있으면 검사 대상에서도 빠지므로 2단계의 `Fr: fr,`부터 확인하세요.

```bash
go test ./internal/i18n/... -run TestCatalogKeyParity -v
```

- **영어에만 있는 키**: 새 언어 맵에 빠진 키입니다. 번역해서 추가하세요.
- **새 언어에만 있는 키**: 오타가 있거나, 영어에 없는 키를 새로 만든 것입니다. 키를 고치거나 영어 맵에도 같은 키를 추가하세요(새 문자열 키를 추가하는 경우는 [CONTRIBUTING.md](../CONTRIBUTING.md)의 "Adding a new command" 3단계를 보세요).

예를 들어 `language fr is missing key "err.unknown_command"`가 나오면 `fr` 맵에 해당 키와 번역을 추가한 뒤 다시 실행합니다. 영어 문구가 그대로 남았는지는 별도로 검토하세요.

## 검증 절차

```bash
gofmt -l .              # 아무것도 출력되지 않아야 합니다
go build ./...
go vet ./...
go test ./internal/i18n/... ./internal/config/... ./internal/ui/...
go test -race ./...
```

설정 파일의 `lang`이 감지 결과를 덮어쓰지 않는 환경에서 메뉴와 상태 화면을 확인하세요. `gito config`에서도 프랑스어가 선택지에 표시되는지 확인합니다.

```bash
GITO_LANG=fr go run .
GITO_LANG=fr go run . status
```

## PR을 낼 때

- 커밋 메시지는 [Conventional Commits](https://www.conventionalcommits.org/)를 따릅니다. 새 언어 추가는 `feat(i18n): add French (fr) locale` 같은 형태가 됩니다. 문서만 바꾸는 PR은 `docs:`로 시작합니다.
- PR은 하나의 논리적 변경만 담습니다. 새 언어 하나가 하나의 PR입니다.
- 번역하지 못하고 영어로 남긴 키가 있으면 PR 본문에 키 이름을 적습니다.
- 관련 이슈가 있으면 본문에 `Fixes #<번호>`를 넣어 이슈를 닫습니다.
