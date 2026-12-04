#!/usr/bin/env bash
set -Eeuo pipefail
umask 077

REPO=/data/projects/mayfly-go
DEPLOY=/data/projects/mayfly-go-deploy
COMPOSE="$DEPLOY/compose.yaml"
DB="$DEPLOY/data/mayfly-go.db"
BRANCH=feature/ver1.0
IMAGE_REPO=smc-mayfly-go
MODE=${1:-}
if [[ -n "$MODE" && "$MODE" != --check ]]; then
  echo "用法: $0 [--check]" >&2; exit 2
fi
log() { printf '[%s] %s\n' "$(date '+%F %T')" "$*"; }
fail() { log "错误: $*" >&2; exit 1; }
for cmd in git docker python3 flock curl; do command -v "$cmd" >/dev/null || fail "缺少命令: $cmd"; done
[[ -f "$COMPOSE" && -f "$DB" ]] || fail '未找到部署配置或 SQLite 数据库'
cd "$REPO"
exec 9>"$DEPLOY/launch.lock"
flock -n 9 || fail '另一个部署任务正在运行'
[[ $(git branch --show-current) == "$BRANCH" ]] || fail "当前分支不是 $BRANCH，请先处理本地分支"
untracked=$(git ls-files --others --exclude-standard | grep -vxF 'launch.sh' || true)
if ! git diff --quiet || ! git diff --cached --quiet || [[ -n "$untracked" ]]; then
  # With local changes, only allow a previously verified build of these exact sources.
  receipt="$DEPLOY/verified-build"
  [[ -r "$receipt" ]] || fail '工作区有未提交改动，且没有已验证的本地构建记录'
  read -r expected_source NEW_IMAGE expected_image < "$receipt"
  source_sum=$(git ls-files -co --exclude-standard -z -- frontend server | LC_ALL=C sort -zu | xargs -0 -r sha256sum -- | sha256sum | cut -d' ' -f1)
  [[ "$source_sum" == "$expected_source" ]] || fail '当前源码与已验证镜像不同，请先为这些改动构建并验证新镜像'
  [[ "$NEW_IMAGE" == "$IMAGE_REPO":* && "$(docker image inspect --format '{{.Id}}' "$NEW_IMAGE" 2>/dev/null)" == "$expected_image" ]] || fail '已验证镜像不存在或摘要已改变'
  OLD_IMAGE=$(docker inspect smc-mayfly-go --format '{{.Config.Image}}')
  log "本地源码与已验证镜像一致：$NEW_IMAGE"
  [[ "$MODE" != --check ]] || exit 0
  if [[ "$OLD_IMAGE" == "$NEW_IMAGE" ]] && [[ "$(docker inspect smc-mayfly-go --format '{{.State.Running}}')" == true ]] && curl -fsS --max-time 2 -o /dev/null http://192.168.102.104:18888/; then
    log '当前已运行该版本，HTTP 正常'
    exit 0
  fi
else
log "获取远端 $BRANCH"
git fetch origin "$BRANCH"
TARGET=$(git rev-parse "origin/$BRANCH^{commit}")
LOCAL=$(git rev-parse HEAD)
git merge-base --is-ancestor "$LOCAL" "$TARGET" || fail '本地分支无法快进到远端，未做更改'
OLD_IMAGE=$(docker inspect smc-mayfly-go --format '{{.Config.Image}}' 2>/dev/null || true)
OLD_ID=${OLD_IMAGE#"$IMAGE_REPO":}
BASE=''
if [[ "$OLD_IMAGE" == "$IMAGE_REPO":* ]] && git rev-parse --verify --quiet "${OLD_ID}^{commit}" >/dev/null; then
  BASE=$(git rev-parse "${OLD_ID}^{commit}")
fi
SHORT=$(git rev-parse --short=12 "$TARGET")
NEW_IMAGE="$IMAGE_REPO:$SHORT"
log "仓库版本: ${LOCAL:0:12}；远端版本: ${TARGET:0:12}；运行镜像: ${OLD_IMAGE:-未知}"
if [[ -n "$BASE" ]]; then
  log "前端文件变化: $(git diff --name-only "$BASE" "$TARGET" -- frontend | wc -l)"
  log "前端依赖文件变化: $(git diff --name-only "$BASE" "$TARGET" -- frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml | wc -l)"
  log "后端文件变化: $(git diff --name-only "$BASE" "$TARGET" -- server | wc -l)"
  log "后端依赖文件变化: $(git diff --name-only "$BASE" "$TARGET" -- server/go.mod server/go.sum | wc -l)"
  log "迁移文件变化: $(git diff --name-only "$BASE" "$TARGET" -- server/migration | wc -l)"
else
  log '无法确定当前镜像对应的提交，将保守构建新镜像'
fi
NEED_BUILD=1
if [[ -n "$BASE" ]] && docker image inspect "$OLD_IMAGE" >/dev/null 2>&1 && git diff --quiet "$BASE" "$TARGET" -- frontend server Dockerfile.sourcebuild; then NEED_BUILD=0; fi
if [[ "$MODE" == --check ]]; then
  log "检查完成：$([[ $NEED_BUILD == 1 ]] && echo 需要构建 || echo 当前版本可复用镜像)；未拉取工作区、构建或重启"
  exit 0
fi
log '快进更新本地分支'
git merge --ff-only "$TARGET"
if [[ "$NEED_BUILD" == 1 ]]; then
  BUILD_FILE=$(mktemp "$DEPLOY/.Dockerfile.launch.XXXXXX")
  trap 'rm -f "${BUILD_FILE:-}"' EXIT
  cat > "$BUILD_FILE" <<'DOCKERFILE'
FROM m.daocloud.io/docker.io/node:22-bookworm-slim AS fe-builder
WORKDIR /mayfly
COPY frontend/package.json frontend/pnpm-workspace.yaml ./
DOCKERFILE
  if [[ -f frontend/pnpm-lock.yaml ]]; then printf '%s\n' 'COPY frontend/pnpm-lock.yaml ./' >> "$BUILD_FILE"; fi
  cat >> "$BUILD_FILE" <<'DOCKERFILE'
RUN npm config set registry https://registry.npmmirror.com && corepack enable && pnpm install --no-frozen-lockfile
COPY frontend/ ./
RUN pnpm run build
FROM m.daocloud.io/docker.io/golang:1.27 AS be-builder
ENV GOPROXY=https://goproxy.cn
WORKDIR /mayfly
COPY server/go.* ./
RUN go mod download
COPY server/ ./
RUN go mod tidy && go mod download
COPY --from=fe-builder /mayfly/dist /mayfly/static/static
RUN GO111MODULE=on CGO_ENABLED=0 GOOS=linux go build -a -ldflags=-w -o mayfly-go main.go
FROM m.daocloud.io/docker.io/alpine:3.20.2
ARG TZ=Asia/Shanghai
RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone
WORKDIR /mayfly-go
COPY --from=be-builder /mayfly/mayfly-go /usr/local/bin/mayfly-go
CMD ["mayfly-go"]
DOCKERFILE
  log '构建新镜像；依赖及构建步骤由 Docker 缓存判断是否复用'
  docker build -f "$BUILD_FILE" --label "org.opencontainers.image.revision=$TARGET" -t "$NEW_IMAGE" .
else
  NEW_IMAGE="$OLD_IMAGE"
  log '应用构建相关文件未变化，复用当前镜像'
fi
fi
if [[ "$NEW_IMAGE" != "$OLD_IMAGE" ]]; then
  python3 - "$COMPOSE" "$OLD_IMAGE" <<'CHECK'
from pathlib import Path
import sys
s=Path(sys.argv[1]).read_text(); old=sys.argv[2]
if not old or s.count('image: '+old)!=1: raise SystemExit('运行镜像与 compose 配置不一致，未停止服务')
CHECK
fi
log '停止服务并备份数据库和部署配置'
docker compose -f "$COMPOSE" stop
if ! python3 - "$DEPLOY" <<'PY'
from pathlib import Path
from datetime import datetime
import sqlite3, shutil, sys
root=Path(sys.argv[1]); backup=root/'backups'/datetime.now().strftime('%Y%m%d-%H%M%S-%f')
backup.mkdir(parents=True, mode=0o700)
with sqlite3.connect(root/'data/mayfly-go.db') as src, sqlite3.connect(backup/'mayfly-go.db') as dst:
    src.backup(dst)
    if dst.execute('PRAGMA integrity_check').fetchone()[0] != 'ok':
        raise RuntimeError('SQLite 备份完整性检查失败')
shutil.copy2(root/'compose.yaml',backup/'compose.yaml')
print('备份目录:',backup)
PY
then
  log '备份失败，尝试恢复原服务'
  docker compose -f "$COMPOSE" up -d || true
  exit 1
fi
if [[ "$NEW_IMAGE" != "$OLD_IMAGE" ]]; then
  python3 - "$COMPOSE" "$OLD_IMAGE" "$NEW_IMAGE" <<'PY'
from pathlib import Path
import sys
p=Path(sys.argv[1]); old=sys.argv[2]; new=sys.argv[3]
s=p.read_text(); expected='image: '+old
if not old or s.count(expected)!=1: raise SystemExit('无法安全定位 compose 镜像配置，未更改')
p.write_text(s.replace(expected,'image: '+new,1))
PY
fi
log '启动服务；应用将自动执行尚未运行的数据库迁移'
if ! docker compose -f "$COMPOSE" up -d; then fail '服务启动失败，请检查日志和备份；未自动覆盖数据库'; fi
started_at=$(docker inspect smc-mayfly-go --format '{{.State.StartedAt}}')
for attempt in $(seq 1 30); do
  if [[ $(docker inspect smc-mayfly-go --format '{{.State.Running}}' 2>/dev/null || true) == true ]] && curl -fsS --max-time 2 -o /dev/null http://192.168.102.104:18888/ 2>/dev/null; then
    if docker logs --since "$started_at" smc-mayfly-go 2>&1 | grep 'migrations run success' >/dev/null; then
      log "部署完成：$NEW_IMAGE；数据库迁移成功；HTTP 正常"
      docker compose -f "$COMPOSE" ps
      exit 0
    fi
  fi
  sleep 2
done
fail '服务或迁移检查未通过，请查看 docker compose logs；备份已保留，未自动覆盖数据库'
