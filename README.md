# Forti Lover Community

Go 1.26+와 표준 라이브러리 `net/http`로 만든 API입니다. 홈에서 솔루션별 게시판과 전파인증 검색을 사용할 수 있고, `GET /healthz`로 서버의 준비 상태를 확인할 수 있습니다. HTTP 핸들러는 로컬, k3s, Lambda에서 공통으로 사용합니다.

| 경로 | 역할 |
| --- | --- |
| `cmd/http/` | HTTP 서버 실행 |
| `internal/app/` | 라우팅과 HTTP 핸들러 테스트 |
| `Dockerfile` | k3s용 기본 이미지와 Lambda Web Adapter를 포함하는 Lambda용 이미지 |
| `k8s/api.yaml` | k3s Deployment 및 ClusterIP Service |
| `serverless.yml` | Serverless Framework v4로 ECR, Lambda, API Gateway HTTP API 및 DynamoDB 배포 |

## 실행 환경

| 환경 | 실행 위치 | 구분 |
| --- | --- | --- |
| `dev` | 로컬 PC와 미니 PC k3s | k3s 네임스페이스 `forti-lover-dev`, 이미지 태그 `:dev` |
| `prod` | AWS Lambda + API Gateway | Serverless 스테이지 `prod`, 서울 리전 |

AWS에서 개발 환경을 확인할 때는 별도 스택인 `go-dev`를 사용합니다. 기존 스테이지 이름을 유지하므로 이전 개발 스택이 있으면 같은 스택에 배포합니다. 로컬 기본값은 `dev`이고, 앱 시작 로그에서 `APP_ENV`를 확인할 수 있습니다.

## 로컬 개발과 TDD

새 기능의 기대 동작을 `*_test.go`에 작성하고 실패를 확인합니다. 최소 구현으로 테스트를 통과시킨 후 리팩터링하고 전체 테스트를 다시 실행합니다. HTTP 핸들러는 `httptest`로 검증하므로 Docker나 AWS 계정 없이 테스트할 수 있습니다.

```sh
go mod tidy
go test ./...
go run ./cmd/http
```

브라우저에서 `http://localhost:8080`을 열면 홈이 표시됩니다.

## dev 배포 · 미니 PC k3s

Docker BuildKit이 필요합니다. 아래 예시는 k3s 노드가 x86-64라고 가정합니다. ARM 노드면 `linux/arm64`를 사용합니다.

```sh
docker build --platform linux/amd64 -t forti-lover-community:dev .
docker save -o forti-lover-community.tar forti-lover-community:dev
```

tar 파일을 Pod가 스케줄될 수 있는 k3s 노드에 복사하고, 각 노드에서 containerd에 가져옵니다. 예제 매니페스트는 이 로컬 이미지를 사용합니다.

```sh
sudo k3s ctr images import forti-lover-community.tar
```

k3s에 연결된 터미널에서 배포합니다.

```sh
kubectl apply -f k8s/api.yaml
kubectl apply -f k8s/dynamodb.yaml
kubectl -n forti-lover-dev wait --for=condition=complete job/seed-posts --timeout=180s
kubectl -n forti-lover-dev rollout status deployment/forti-lover-community
kubectl -n forti-lover-dev port-forward svc/forti-lover-community 8080:8080
```

다른 터미널에서 `curl -fsS -o /dev/null http://localhost:8080/healthz`로 확인합니다. 같은 `:dev` 태그로 다시 빌드하면 각 노드에 새 이미지를 가져온 뒤 `kubectl -n forti-lover-dev rollout restart deployment/forti-lover-community`를 실행합니다.

## prod 배포 · AWS Lambda

Docker(BuildKit), Serverless Framework v4 로그인, 배포 권한이 있는 AWS 자격 증명이 필요합니다. 기존 `fortilover` 조직과 앱 설정을 사용합니다. Lambda는 ARM64 이미지로 서울 리전에 배포되며, Serverless가 Lambda용 이미지를 빌드해 ECR에 올립니다. 운영 배포는 `prod`를 명시합니다. 스테이지를 생략하면 기본값인 `go-dev`를 사용합니다.

```sh
serverless deploy --stage prod
```

배포 출력의 API Gateway URL을 열면 홈 화면이 표시됩니다. AWS 개발 환경이 필요한 경우 `serverless deploy --stage go-dev`로 별도 배포합니다.

## Fortinet 전파인증 데이터

`internal/certification` 패키지에서 `LoadSnapshot()`으로 기본 JSON을 읽거나 `Parse(data)`로 갱신한 JSON을 읽습니다. `catalog.Search("FG-3000G-TAA")`는 기본 모델, 파생 모델, 기자재명칭에서 검색어가 포함된 기록을 찾으며 대소문자는 구분하지 않습니다. 파생 모델로 일치해도 해당 인증번호와 인증 상태를 함께 반환합니다. 빈 결과는 제공된 데이터에 일치하는 기록이 없다는 뜻입니다.

새로 내려받은 국립전파연구원 XLS 내보내기 파일은 다음과 같이 변환합니다.

```sh
python3 scripts/convert_rra_exports.py Device_list.xls Device_list1.xls > /tmp/fortinet-certifications.json &&
  mv /tmp/fortinet-certifications.json internal/certification/fortinet-certifications.json
```

기본 JSON은 빌드할 때 포함됩니다. 파일을 교체한 뒤 기본 JSON을 사용하는 바이너리나 이미지를 다시 빌드하세요.

## 솔루션 게시판

게시글 메타데이터는 `internal/app/content.go`에, 본문은 `internal/app/content/<솔루션>/<글>.md`에 추가합니다. 본문은 `##` 제목, 문단, 글머리표를 지원합니다.

## 게시글 DB와 검색

로컬에서 DB 환경변수 없이 실행하면 내장 예시 글을 사용합니다. k3s의 `dynamodb-local`은 PVC에 데이터를 저장합니다. `seed-posts` Job은 테이블과 예시 글을 만들며, 같은 키의 기존 글은 덮어쓰지 않습니다. Job을 다시 실행해야 할 때는 기존 Job을 삭제하고 `k8s/dynamodb.yaml`을 다시 적용합니다.

Lambda는 스테이지별 DynamoDB On-Demand 테이블을 사용합니다. 새 테이블은 비어 있으며, 운영에 예시 글이 필요하면 쓰기 권한이 있는 AWS 자격 증명으로 다음 명령을 한 번 실행할 수 있습니다.

```sh
AWS_REGION=ap-northeast-2 POSTS_TABLE=forti-lover-community-prod-posts go run ./cmd/http -seed-posts
```

솔루션 게시판에서 제목이나 Markdown 본문에 검색어가 포함된 글을 찾을 수 있습니다. 검색은 대소문자를 무시하며 선택한 분류도 함께 적용합니다. 현재 규모에서는 솔루션별로 DynamoDB를 조회한 뒤 Go에서 텍스트를 비교합니다.

## FortiGate 사이징

`/tools/sizing`에서 조건을 입력하면 Product Matrix 데이터에서 입력한 조건을 모두 만족하는 후보를 보여줍니다. `GET /api/v1/sizing?category=FortiGate&storage=480&redundant_power=yes`로 같은 조건을 조회할 수 있습니다.

## Tools 게시판

`/solutions/tools`에서 도구 소개와 사용법을 볼 수 있습니다. 새 글은 `internal/app/content/tools/`에 Markdown 본문을 추가하고 `internal/app/content.go`의 예시 글 목록에 등록합니다. DynamoDB를 사용하는 환경에서는 배포 후 README의 예시 글 초기화 명령을 다시 실행해 추가한 글을 넣을 수 있습니다. 기존 글은 유지됩니다.

## 커뮤니티와 Google 로그인

로컬에서는 프로젝트 루트에서 실행합니다.

```sh
docker compose up -d dynamodb
export APP_ENV=dev AWS_REGION=ap-northeast-2
export AWS_ACCESS_KEY_ID=local AWS_SECRET_ACCESS_KEY=local
export DYNAMODB_ENDPOINT=http://localhost:8000 POSTS_TABLE=forti-lover-community-dev-posts
go run ./cmd/http -seed-posts
```

프로젝트 루트의 `.env`에 로컬 설정을 저장하면 `go run ./cmd/http`와 `-seed-posts`가 자동으로 읽습니다. 한 줄에 `KEY=value`를 적고, Google 로그인 설정 네 개는 함께 입력합니다. 이미 설정된 환경변수가 우선하며 `APP_ENV=prod`로 실행할 때는 파일을 읽지 않습니다.

Google OAuth 웹 애플리케이션에서 개발용 클라이언트를 만들고 콜백 주소를 `http://localhost:8080/auth/callback`으로 등록합니다. 앱을 실행하는 셸에 `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `PUBLIC_BASE_URL=http://localhost:8080`, `SESSION_KEY`를 설정한 뒤 `go run ./cmd/http`를 실행합니다. 세션 키는 `openssl rand -hex 32`로 생성할 수 있습니다. 로그인 후 내 프로필에 표시되는 Google 계정 ID를 `ADMIN_GOOGLE_SUBJECTS`에 넣고 앱을 다시 시작하면 글 작성·수정 권한이 적용됩니다. 여러 관리자는 쉼표로 구분합니다.

k3s에서는 인증 환경변수를 `forti-lover-dev` 네임스페이스의 `community-auth` Secret으로 제공합니다. 운영에서는 별도 Google 클라이언트, 세션 키, 관리자 목록과 HTTPS `PUBLIC_BASE_URL`을 설정한 셸에서 `serverless deploy --stage prod`를 실행합니다. 운영 Google 콜백은 공개 주소에 `/auth/callback`을 붙인 주소입니다. 스테이지별 DynamoDB 테이블을 사용하며 운영에는 `DYNAMODB_ENDPOINT`를 설정하지 않습니다.

관리자는 내 프로필의 새 글 작성 링크를 사용합니다. 글에서는 제목, 목록, 문단, 코드 블록과 이미지 Markdown을 사용할 수 있습니다. 이미지를 선택하면 크기 검사와 미리보기가 바로 표시됩니다. 한 번에 한 장, 최대 1 MiB를 지원합니다. 본문에 삽입된 이미지 표시를 옮겨 위치를 조정할 수 있습니다. 회원은 프로필에서 닉네임과 사진 주소를 바꾸고, 글에 댓글과 한 단계 답글을 달 수 있습니다. 댓글 추천은 계정별로 한 번 집계하고, 최상위 댓글을 추천순으로 표시합니다. 등급은 회원과 관리자입니다.
