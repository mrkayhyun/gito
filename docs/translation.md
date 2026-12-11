# 커뮤니티 번역 가이드

이 문서는 gito에 새 언어를 추가하는 절차를 설명합니다. 이 가이드만 보고 새 로케일 PR을 만들 수 있는 것이 목표입니다.

## 현재 상태

gito는 4개 언어를 지원합니다: 영어(`en`), 한국어(`ko`), 일본어(`ja`), 중국어(`zh`). 모든 UI 문자열은 `internal/i18n`에 있으며, 언어별 메시지 테이블은 `internal/i18n/messages.go`에 있습니다. 영어(`en`)가 기준 키 집합입니다. 작성 시점 기준 키는 155개입니다(HEAD `3196a2b` 기준. 키 수는 늘어날 수 있으니 아래의 누락 확인 절차로 직접 세어 보세요).

## 언어 감지와 폴백

새 로케일을 추가하기 전에 동작 방식을 알아두세요. 자세한 내용은 `internal/i18n/i18n.go`의 패키지 문서와 `T` 함수를 보세요.

- 감지 우선순위(먼저 비어 있지 않은 값이 이깁니다): `GITO_LANG` → `LC_ALL` / `LC_MESSAGES` → `LANG`. `gito.json`의 `"lang"` 필드가 이보다 우선합니다(`main.go`에서 `i18n.Init()` 뒤에 적용됩니다).
- 로케일 문자열은 앞부분의 언어 태그만 봅니다. `ja_JP.UTF-8`, `zh-Hant`, `ko_KR`은 각각 `ja`, `zh`, `ko`로 취급합니다. 대소문자를 구분하지 않고 앞뒤 공백도 무시합니다.
- 지원하지 않는 언어는 영어로 폴백합니다. 키가 해당 언어에 없으면 영어로, 영어에도 없으면 키 자체가 그대로 표시됩니다. 그래서 누락된 번역이 있어도 화면이 비지 않고 눈에 띄게 됩니다. 반대로 말하면, 누락은 실행 시점에 조용히 넘어가므로 PR 전에 아래의 누락 확인 절차를 반드시 거치세요.

## 새 로케일 추가 절차

아래에서 `xx`는 새 언어의 ISO 639-1 코드(예: 프랑스어 `fr`, 독일어 `de`, 스페인어 `es`)입니다. 대문자가 아닌 소문자 두 글자를 씁니다.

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
3. 복사한 값들을 새 언어로 번역합니다. 키(`"menu.prompt"` 같은 부분)는 절대 바꾸지 않습니다. 키는 코드에서 참조하는 고정 식별자입니다.
4. 파일 맨 위의 주석 "Keep the four tables in sync when adding new keys."에서 언어 개수를 새 개수에 맞게 고칩니다.
5. 번역할 줄 모르는 키가 있으면 영어 문장을 그대로 두고 PR 본문에 어느 키를 번역하지 못했는지 적습니다. 누락된 키보다 영어 문장이 낫습니다. 네이티브 스피커가 나중에 이어서 고칠 수 있습니다([CONTRIBUTING.md](../CONTRIBUTING.md)의 "Adding a new command" 3단계와 같은 원칙입니다).

### 3. `internal/i18n/i18n_test.go` — 테스트를 고칩니다

1. `TestParse`의 케이스 표에 새 언어를 추가합니다. 최소한 코드 자체와, 지역·인코딩이 붙은 형태를 넣습니다.
   ```go
   {"fr", Fr},
   {"fr_FR.UTF-8", Fr},
   ```
2. **주의: 기존 테스트가 여러분의 언어 코드를 "지원하지 않는 언어"의 예시로 쓰고 있을 수 있습니다.** `TestParse`의 `{"fr", En}` 같은 케이스, `TestDetect_UnsupportedLocaleFallsBackToEnglish`의 `fr_FR.UTF-8`, `TestSetLang`의 `SetLang(Lang("fr"))`가 그 예입니다. 새 언어가 지원 언어가 되면 이 케이스들은 실패합니다. 이 경우 아직 지원하지 않는 다른 코드(예: `de`)로 예시를 바꾸세요. 테스트를 지우지 말고 예시 코드만 바꿉니다.
3. `TestDetect_Precedence`에 새 언어를 끼워 넣을 필요는 없지만, 넣으면 감지 우선순위를 새 언어에서도 확인할 수 있습니다.

### 4. 언어를 나열한 다른 곳을 고칩니다

새 언어가 지원 언어 목록에 나타나는 곳이 더 있습니다. 검색(`grep -rn '"ko"' --include="*.go" --include="*.md" .`)으로 빠진 곳이 없는지 확인하세요.

- `internal/config/config.go`: `Lang` 필드의 주석에 나열된 코드 목록(`"en"`, `"ko"`, `"ja"`, `"zh"`)에 새 코드를 추가합니다.
- `README.md`: `lang` 필드 설명(`en` / `ko` / `ja` / `zh`)에 새 코드를 추가합니다.
- [CONTRIBUTING.md](../CONTRIBUTING.md): "Add each key to all four maps"라는 문장에서 언어 개수를 새 개수에 맞게 고칩니다.
- 새 명령을 함께 추가하는 PR이라면 [CONTRIBUTING.md](../CONTRIBUTING.md)의 "Adding a new command" 3단계를 따르세요. 새 명령의 문자열 키는 모든 언어 맵에 넣어야 합니다.

## 누락 키 확인 방법

PR을 내기 전에 새 언어의 키 집합이 영어와 완전히 같은지 확인합니다. 아래 스크립트는 `messages.go`에서 언어별 키를 뽑아 영어와 비교합니다. 줄 번호에 의존하지 않으므로 파일이 바뀌어도 그대로 쓸 수 있습니다.

```bash
extract_keys() { # $1 = 언어 코드 (예: en, fr)
  awk -v lang="$1" '
    $0 ~ "^var " lang " = map" {inmap=1; next}
    inmap && /^}/ {inmap=0}
    inmap && /^\t"/ { match($0, /"[^"]+"/); print substr($0, RSTART+1, RLENGTH-2) }
  ' internal/i18n/messages.go | sort -u
}

for l in en ko ja zh fr; do extract_keys $l > /tmp/keys-$l.txt; done
for l in ko ja zh fr; do
  echo "== $l: 영어에 있는데 $l에 없는 키 =="
  comm -23 /tmp/keys-en.txt /tmp/keys-$l.txt
  echo "== $l: 영어에 없는데 $l에만 있는 키 =="
  comm -13 /tmp/keys-en.txt /tmp/keys-$l.txt
done
```

두 `comm` 출력이 모두 비어 있어야 합니다. 뭔가 나오면 다음과 같이 해석합니다.

- **영어에만 있는 키**: 새 언어 맵에 빠진 키입니다. 번역해서 추가하세요.
- **새 언어에만 있는 키**: 오타가 있거나, 영어에 없는 키를 새로 만든 것입니다. 키를 고치거나 영어 맵에도 같은 키를 추가하세요(새 문자열 키를 추가하는 경우는 [CONTRIBUTING.md](../CONTRIBUTING.md)의 "Adding a new command" 3단계를 보세요).

참고로 현재(HEAD `3196a2b`)는 네 언어가 모두 155개 키로 동기화되어 있습니다. 확인 절차를 새 언어 하나만 아니라 모든 언어에 대해 돌리는 이유가 이것입니다. 기존 언어의 누락까지 함께 잡을 수 있습니다.

## 검증 절차

이 문서를 따라 새 로케일을 추가한 뒤에는 다음을 실행합니다. 문서만 바꾸는 PR에는 Go 검사가 직접 걸리지 않지만, 새 로케일 PR은 Go 코드를 바꾸므로 아래 검사가 모두 필요합니다([CONTRIBUTING.md](../CONTRIBUTING.md)의 "Before you open a pull request"와 같습니다).

```bash
gofmt -l .              # 아무것도 출력되지 않아야 합니다
go build ./...
go vet ./...
go test -race ./internal/i18n/
```

마지막으로 새 언어가 실제로 감지되는지 손으로 확인합니다.

```bash
GITO_LANG=fr go run . version   # 새 언어 코드로 바꿔 실행합니다
```

`GITO_LANG`에 새 언어 코드를 넣고 메뉴나 명령을 실행해 번역된 문자열이 나오는지 확인하면 더 확실합니다. 키가 빠져 있어도 영어로 폴백되어 실행은 되므로, 눈으로 확인하는 단계가 중요합니다.

## PR을 낼 때

- 커밋 메시지는 [Conventional Commits](https://www.conventionalcommits.org/)를 따릅니다. 새 언어 추가는 `feat(i18n): add French (fr) locale` 같은 형태가 됩니다. 문서만 바꾸는 PR은 `docs:`로 시작합니다.
- PR은 하나의 논리적 변경만 담습니다. 새 언어 하나가 하나의 PR입니다.
- 번역하지 못하고 영어로 남긴 키가 있으면 PR 본문에 키 이름을 적습니다.
- 관련 이슈가 있으면 본문에 `Fixes #<번호>`를 넣어 이슈를 닫습니다.
