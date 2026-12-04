# sumit

[English](README.md) | **한국어**

스테이징된 변경 사항(`git diff --staged`)을 읽고, 산출물(lock 파일, 빌드 결과물, 압축·생성된 파일, 바이너리)을 걸러낸 뒤 짧은 commit 메시지를 AI로 생성합니다:

```
upd: update user data fetch API
```

접두사: `feat` / `new` / `upd` / `fix` / `refactor` / `del`. 

[Conventional Commits](#conventional-commits) 규칙이 필요한 경우 `-m conventional`을 붙이세요.

**Claude**(기본값), **OpenAI**, **OpenRouter** API를 쓰거나, 이미 설치하고 로그인해 둔 **Claude CLI** / **Codex CLI**를 쓸 수 있습니다(API 키 필요 없음).

## 설치

[Releases](https://github.com/SnippetSH/sumit/releases/latest)에서 플랫폼에 맞는 압축 파일을 내려받으세요. Go를 설치할 필요는 없습니다.

| 플랫폼 | 파일 |
|---|---|
| Windows x64 | `sumit-windows-amd64.zip` |
| Windows ARM64 | `sumit-windows-arm64.zip` |
| Linux x64 | `sumit-linux-amd64.tar.gz` |
| Linux ARM64 | `sumit-linux-arm64.tar.gz` |
| macOS Intel | `sumit-darwin-amd64.tar.gz` |
| macOS Apple Silicon | `sumit-darwin-arm64.tar.gz` |

각 압축 파일 안에는 실행 파일과 `README.md`, `README.ko.md`, `LICENSE`가 들어 있습니다. `checksums.txt`에는 각 압축 파일의 SHA-256이 있습니다. 아래 URL은 항상 최신 릴리스를 가리킵니다.

**macOS / Linux** (`darwin-arm64`부분을 위 표의 플랫폼으로 바꾸세요):

```sh
curl -LO https://github.com/SnippetSH/sumit/releases/latest/download/sumit-darwin-arm64.tar.gz
tar -xzf sumit-darwin-arm64.tar.gz
./sumit-darwin-arm64/sumit install
```

**Windows** (PowerShell; ARM 버전은 위 표를 참고해 이름을 수정하세요):

```powershell
Invoke-WebRequest https://github.com/SnippetSH/sumit/releases/latest/download/sumit-windows-amd64.zip -OutFile sumit.zip
Expand-Archive sumit.zip -DestinationPath .
.\sumit-windows-amd64\sumit.exe install
```

`sumit install`은 sumit 실행 파일을 사용자 bin 폴더에 복사하고, `PATH`에 넣기 전에 물어봅니다. `sudo`나 관리자 권한은 필요 없습니다:

| OS | 복사 위치 | PATH |
|---|---|---|
| Windows | `%LOCALAPPDATA%\Programs\sumit\sumit.exe` | 사용자 `PATH`에 추가 |
| macOS / Linux | `~/.local/bin/sumit` | 없으면 `~/.zshrc`, `~/.bashrc`(macOS는 `~/.bash_profile`) 또는 fish의 `config.fish`에 한 줄 추가 |

설치한 뒤에는 터미널을 새로 여세요. 새 버전의 `sumit install`을 실행하면 복사본이 업데이트됩니다. `sumit uninstall`은 복사본과 `PATH` 항목을 지웁니다(설정 파일과 저장된 API 키는 남겨 둡니다. 키는 `sumit key delete`로 지웁니다). 내려받은 압축 파일과 폴더는 설치 후 지워도 됩니다.

**macOS 주의:** 위처럼 `curl`로 내려받으면 Apple 서명 경고가 뜨지 않지만, 브라우저로 내려받아 Finder에서 열 경우 macOS가 "확인되지 않은 개발자"의 앱으로 `sumit`을 막을 수 있습니다. 이때는 아래 명령어로 격리 플래그를 한 번 지우세요:

```sh
xattr -d com.apple.quarantine sumit-darwin-arm64/sumit
```

잘 설치됐는지 확인:
```sh
sumit version
```

## 소스에서 빌드
go 1.27.4 이상이 설치되어 있다면 직접 빌드할 수 있습니다.

```sh
go build -o sumit.exe .
```
또는

```sh
go install .
```
을 실행하세요(`go install .` 은 자동으로 `%USERPROFILE%\go\bin`에 설치됩니다).

## 사용법

```powershell
git add .
sumit
```

`git add` 없이 바로 `sumit`을 실행해도 됩니다. 스테이징된 것이 없으면 작업 트리의 변경 사항을 보여 주고, staging 전 질문을 남깁니다.

```
Run `git add -A` and generate a commit message? [Y/n]:
```

`Y`나 Enter를 누르면 전부 스테이징하고, `n`을 누르면 아무것도 스테이징하지 않고 취소합니다. 작업 트리가 깨끗하면 알려 주고 끝납니다. 이 질문은 `-y`를 붙여도 나옵니다.

### 비밀 정보가 들어 있을 수 있는 파일

`.env`, `.env.local`, `*.pem`, `*.key`, `id_rsa`, `credentials.json`, `service-account*.json`, `.npmrc`, `*.tfvars` 같은 파일은 따로 다룹니다(`.env.example` 같은 템플릿은 문제 없음):

- 내용은 AI에 보내지 않고, 이름만 보냅니다.
- `git add -A` 전에 위험할 수 있는 파일 목록을 보여 주고 `Include the files above that may hold secrets? [y/N]`라고 묻습니다. Enter나 `n`을 누르면 이 파일들만 빼고 나머지를 스테이징합니다.
- 직접 스테이징해 둔 경우에는 `Keep them in the commit? [y/N]`라고 묻습니다. Enter나 `n`을 누르면 스테이징만 해제하고, 파일 자체는 건드리지 않습니다.
- 물어볼 수 없을 때(`-y`를 썼거나, 스크립트나 git hook처럼 입력이 닫혀 있을 때)는 아무것도 스테이징하거나 커밋하지 않고 멈춥니다.

설정의 `sensitive`로 패턴을 직접 추가할 수 있습니다.

---
### 옵션

처음 실행할 때(또는 선택한 제공자의 키가 없거나 CLI가 없을 때)는 아래의 `sumit key` 과정을 실행합니다. 설정은 `%APPDATA%\sumit\config.json`(Linux는 `~/.config/sumit/config.json`, macOS는 `~/Library/Application Support/sumit/config.json`)에 저장됩니다. API 키는 이 파일에 들어가지 않습니다. [키 보관 위치](#키-보관-위치)를 참고하세요.

| 명령 | 하는 일 |
|---|---|
| `sumit` | 메시지 생성 뒤 `Y` 커밋 / `r` 다시 생성 / `c` 맥락 추가 후 다시 생성 / `e` 수정 / `n` 취소 |
| `sumit -y` / `--yes` | 생성 후 묻지 않고 바로 커밋 |
| `sumit -p` / `--print` | 메시지만 출력 |
| `sumit -v` / `--verbose` | 어떤 파일을 보냈고 어떤 파일을 건너뛰었는지, 토큰 사용량(Claude)까지 표시 |
| `sumit -e rs,py` / `--ext` | 지정된 확장자 파일의 diff만 보내고, 나머지 스테이징된 파일(`.toml`, `.md` 등)은 이름만 보냄. 쉼표로 구분(`rs,py,go` 또는 `rs, py, go`) |
| `sumit -m conventional` / `--mode` | 이번 실행만 Conventional Commits 사용. 기본 스타일은 `-m simple`. 줄여서 `-m c` / `-m s` |
| `sumit -b` / `--body` | 헤더 아래에 본문도 작성 (conventional 모드 전용) |
| `sumit --no-body` | `sumit body on`이 저장돼 있어도 이번에는 헤더만 |
| `sumit -c "text"` / `--context` | diff로는 알 수 없는 맥락(이유, 용도, 이슈 번호)을 AI에 전달. 모든 모드에서 동작. 저장되지 않음 |
| `sumit key` | 제공자를 고르고 API 키 설정 (아래 참고) |
| `sumit key delete` | 저장된 API 키 삭제 (먼저 물어봄) |
| `sumit model` | 현재 제공자와 모델 표시 |
| `sumit model <이름>` | 현재 제공자의 모델 변경 |
| `sumit effort` | 현재 effort 표시 |
| `sumit effort m` | effort 설정: `low`/`medium`/`high`(또는 `l`/`m`/`h`), `xhigh`, `max`. 기본값 `low` |
| `sumit mode` | 현재 메시지 모드 표시 |
| `sumit mode c` | 모드 설정: `simple`(기본값) 또는 `conventional`(또는 `s`/`c`) |
| `sumit body` | conventional 모드에서 항상 본문을 붙이는지 표시 |
| `sumit body on` | conventional 모드에서 항상 본문 추가 (`off`로 끄기) |
| `sumit config` | 설정 파일 경로 출력 |
| `sumit install` | sumit을 사용자 bin 폴더에 복사하고 `PATH`에 추가 (설치 참고) |
| `sumit uninstall` | bin 폴더의 복사본과 `PATH` 항목 제거 |
| `sumit version` / `--version` | 버전 출력 |
| `sumit --location` | 지금 실행 중인 sumit이 설치된 위치(실행 파일 전체 경로) 출력 |
| `sumit -h` / `--help` | 사용법 표시 |

옵션은 명령을 위치와 관계없이 자유롭게 조합할 수 있습니다: `sumit -v -e rs,py`, `sumit -e go -p`. 대부분의 설정은 저장되어 다음 실행에도 쓰입니다.

### 맥락 추가하기

diff는 무엇이 바뀌었는지는 보여 주지만 왜 바뀌었는지는 보여 주지 않습니다. 이유는 `-c`로 넘기세요:

```powershell
sumit -c "users were logged out after 5 minutes; fixes #42"
```

플래그 없이, 메시지를 본 뒤 커밋 프롬프트에서 `c`를 눌러도 됩니다. 맥락을 입력하면 그걸 반영해서 다시 만듭니다(Enter는 현재 맥락 유지, `-`는 지우기). Claude에서는 diff가 캐시에 남아 있어서 `r`과 비슷하게 동작합니다.

맥락은 `-`로 시작해도 되지만(`-c "-fix ..."`), `-v`처럼 sumit의 옵션과 정확히 같으면 안 됩니다. 그럴 때는 `--context=-v`처럼 쓰세요.

## Conventional Commits

`sumit -m conventional`(기본값으로 하려면 `sumit mode conventional`)은 [Conventional Commits](https://www.conventionalcommits.org/) 헤더를 작성합니다: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert` 중 하나에, 선택적인 scope와 호환성을 깨는 변경을 뜻하는 `!`가 붙습니다. 기본은 이 한 줄뿐입니다:

```
feat(cli): add conventional commit mode
```

`-b`를 붙이면 본문도 받습니다(해당할 때는 `BREAKING CHANGE:` 푸터도):

```
feat(cli): add conventional commit mode

- add -m/--mode to pick simple or conventional messages per run
- add -b/--body to write a body under the header
- save the default mode and an always-body setting in the config
```

`sumit body on`은 conventional 모드에서 매번 본문을 붙이고, `--no-body`는 한 번만 건너뜁니다. 본문 설정은 simple 모드에서는 아무 효과가 없고, 거기서 `-b`를 쓰면 오류입니다. 메시지에 본문이 있으면 `e`(수정)는 한 줄 입력 대신 메시지가 채워진 git 편집기를 엽니다.

## 제공자와 키

```
> sumit key
Select an AI provider:
  1. Claude (Anthropic) API  (current)  [key saved]
  2. ChatGPT (OpenAI) API
  3. OpenRouter
  4. Claude CLI  (detected)
  5. Codex CLI
Choice [1]: 2
ChatGPT (OpenAI) API key (sk-...):
```

- 제공자를 고르면 그 제공자가 활성 제공자가 됩니다. 제공자마다 키를 따로 저장하므로, 나중에 다시 바꿀 때는 키 프롬프트에서 Enter만 누르면 저장된 키를 그대로 씁니다.
- 키는 보이지 않는 프롬프트에 입력합니다. `sumit key <키>`는 받지 않으므로 키가 셸 기록에 남지 않습니다.
- 키는 접두사로 확인합니다: `sk-ant-`(Claude), `sk-`(OpenAI), `sk-or-`(OpenRouter).
- `(detected)`는 `PATH`에서 찾은 CLI를 표시합니다. [설치된 CLI 사용하기](#설치된-cli-사용하기)를 참고하세요.

### 키 보관 위치

API 키는 OS 자격 증명 저장소에 `sumit`이라는 이름으로 저장됩니다. Windows는 자격 증명 관리자, macOS는 키체인, Linux는 Secret Service(GNOME Keyring, KWallet)입니다. 설정 파일에는 쓰지 않으므로 그 파일은 백업하거나 공유해도 안전합니다. 다만 저장된 다른 로그인 정보와 마찬가지로, 같은 계정으로 실행되는 프로그램은 저장소를 읽을 수 있습니다.

- **자격 증명 저장소가 없는 환경**(서버, WSL, 컨테이너): 키를 설정 파일에 평문으로 저장하고, `sumit key`가 그 사실을 알려 줍니다. 저장소를 쓸 수 있는 곳에서 `sumit key`를 다시 실행하면 키가 저장소로 옮겨집니다.
- **업그레이드**: 이전 버전이 설정 파일에 써 둔 키는 이 버전을 처음 실행할 때 저장소로 옮겨집니다.
- **`SUMIT_API_KEY`**: 이 환경 변수가 있으면 저장된 키 대신 현재 제공자의 키로 씁니다. CI에서 유용합니다.
- **키 지우기**: `sumit key delete`는 저장된 키를 모두 지웁니다. 아무것도 남기고 싶지 않다면 `sumit uninstall` 전에 실행하세요.

| 제공자 | 지원 모델 (첫 번째가 기본값) |
|---|---|
| Claude | `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`, `claude-haiku-5-5` |
| OpenAI | `gpt-6.2-sol`, `gpt-6.2-astra`, `gpt-6.1-terra`, `gpt-6-luna` |
| OpenRouter | 모든 OpenRouter 모델 ID를 그대로 전달 (기본값 `anthropic/claude-sonnet-4.5`) |
| Claude CLI | Claude와 같은 이름. 기본은 CLI 자체의 모델 |
| Codex CLI | Codex가 받는 모든 모델 ID를 그대로 전달. 기본은 CLI 자체의 모델 |

Claude와 OpenAI는 이름으로 모델을 고릅니다(대소문자 무관):

- Claude: `opus`, `fable`, `sonnet`, `haiku`
- OpenAI: `astra`, `sol`, `terra`, `luna`

이름 뒤의 버전은 생략해도 됩니다. 지원하는 버전과 다르면 지원하는 버전으로 저장하고 경고합니다:

```
> sumit model opus 4.8
warning: opus 4.8 is not supported; saved as claude-opus-5-5 (version 5.5)
```

`claude`만 쓰면 `sonnet`, `gpt`만 쓰면 `sol`을 고릅니다. `claude-sonnet-5-5`나 `gpt-6.2-sol` 같은 전체 ID도 됩니다. 그 밖의 이름은 거부됩니다. 이름 없이 `sumit model`을 실행하면 현재 모델과 쓸 수 있는 이름을 보여 줍니다.

제공자마다 모델을 따로 기억합니다. 저장된 모델이 지원 목록에서 빠지면 그렇다고 알려 주고 제공자 기본값을 씁니다. effort는 공통입니다: OpenRouter에서는 `xhigh`와 `max`를 `high`로 보내고, reasoning effort를 지원하지 않는 모델은 그냥 무시합니다.

### 설치된 CLI 사용하기

[Claude Code](https://claude.com/claude-code)(`claude`)나 [Codex](https://github.com/openai/codex)(`codex`)가 설치되어 있고 로그인되어 있다면 `sumit key`에서 고르세요. 그러면 sumit은 API를 부르는 대신 메시지마다 그 CLI를 한 번 실행하므로, CLI 자체의 로그인(구독이나 그 CLI의 키)을 쓰고 sumit은 키를 저장하지 않습니다.

- sumit은 빈 임시 폴더에서 `claude -p`(도구 없음, MCP 서버 없음, 세션 저장 안 함) 또는 `codex exec`(읽기 전용 샌드박스)를 실행하고, 프롬프트는 stdin으로 보냅니다. 저장소의 `CLAUDE.md` / `AGENTS.md`는 읽지 않습니다.
- `sumit model opus`로 CLI의 모델을 정하고, `sumit model default`로 CLI 자체의 기본값으로 되돌립니다.
- effort는 `--effort`(Claude CLI) 또는 `model_reasoning_effort`(Codex, `max`는 `xhigh`로 보냄)로 넘깁니다.
- CLI는 API 호출보다 시작이 느리고, `-v`에 토큰 사용량이 나오지 않습니다.
- CLI가 `PATH`에 없으면 설치 방법을 알려 줍니다. CLI가 실패하면(예: 로그인 안 됨) 그 오류를 보여 줍니다.

## 설정

```json
{
  "provider": "claude",
  "models": { "claude": "claude-opus-5-5", "openai": "gpt-6.1-terra" },
  "effort": "low",
  "mode": "conventional",
  "body": true,
  "ignore": ["*.svg", "docs/generated/", "migrations/*.sql"],
  "sensitive": ["secrets/", "*.secret"]
}
```

API 키는 이 파일에 들어가지 않습니다([키 보관 위치](#키-보관-위치) 참고). OS 자격 증명 저장소가 없는 환경에서만 `"keys"`와 `"key_store": "file"`이 함께 저장됩니다.

`ignore`와 `sensitive`는 [internal/git/diff.go](internal/git/diff.go)의 기본 목록에 더해집니다. `/`로 끝나는 패턴은 트리 어디에 있든 그 디렉터리를 제외하고, `/`가 들어 있는 패턴은 전체 경로와 비교하며, 나머지는 파일 이름과 비교합니다.

Claude에서는 시스템 프롬프트와 diff를 프롬프트 캐싱으로 보내므로, 5분 안에 `r`(다시 만들기)을 누르면 캐시에서 읽어 일반 입력 가격의 일부만 냅니다(Sonnet 5.5와 Opus 5.5에서 1/20). 첫 요청은 캐시를 쓰느라 입력 비용이 25% 정도 더 들어서, 한 번이라도 다시 만들면 이득입니다. 아주 작은 diff는 모델의 최소 캐시 크기보다 작아서 캐시 없이 보냅니다. `sumit -v`는 `cache write` / `cache read` 토큰 수를 보여 주므로 캐시가 동작하는지 확인할 수 있습니다.

건너뛴 파일도 이름은 (내용 없이) 모델에 전달하므로, lock 파일만 올린 커밋도 적절한 메시지를 받습니다. 약 120 KB보다 큰 diff는 잘라내고 모델에 그렇다고 알립니다.

## 라이선스

[MIT](LICENSE)
