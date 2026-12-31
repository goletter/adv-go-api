#!/bin/sh
# 在两个 API 实例之间切换，网关始终占用同一个宿主机端口。
set -eu
cd "$(dirname "$0")"

if ! mkdir .deploy.lock 2>/dev/null; then
    echo "无法获取 .deploy.lock，请确认没有其他发布任务。" >&2
    exit 1
fi
trap 'rmdir .deploy.lock' EXIT
trap 'exit 1' HUP INT TERM

probe() {
    docker compose exec -T gateway wget -q -T 2 -O - "http://$1"
}

current_slot() {
    probe 127.0.0.1:9090
}

check_route() {
    [ "$(current_slot)" = "$1" ] &&
        probe 127.0.0.1:8080/healthz >/dev/null
}

restore_route() {
    # 还原切换前的完整配置，即使磁盘上的 Caddyfile 已更改也能回退。
    printf '%s' "$previous_config" | docker compose exec -T gateway \
        caddy reload --address 127.0.0.1:2019 --config - &&
        check_route "$active"
}

docker compose config -q
# API 使用 --no-deps 发布，需先启动已配置的共享服务。
if docker compose config --services | grep -qx rabbitmq; then
    docker compose up -d --wait --wait-timeout 150 redis rabbitmq
else
    docker compose up -d --wait --wait-timeout 60 redis
fi
docker compose up -d --no-deps --no-recreate gateway

# 从运行中的网关读取目标，避免本地记录在发布中断或机器重启后失效。
attempt=0
until active=$(current_slot); do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 15 ]; then
        echo "无法确认网关状态，未改动 API。" >&2
        exit 1
    fi
    sleep 1
done

case "$active" in
    api) next=api-next ;;
    api-next) next=api ;;
    *) echo "网关目标未知，未改动 API。" >&2; exit 1 ;;
esac

# 首次部署或 compose down 后，直接启动网关当前指向的实例。
existing=$(docker compose ps --all --quiet "$active")
if [ -z "$existing" ]; then
    next=$active
fi

echo "构建并启动 $next"
if ! docker compose up -d --no-deps --build --force-recreate --wait --wait-timeout 60 "$next" ||
    ! probe "$next:8080/healthz" >/dev/null; then
    echo "$next 启动或健康检查失败，未切换流量。" >&2
    if [ "$next" != "$active" ] && [ "$(current_slot)" = "$active" ]; then
        docker compose stop "$next"
    fi
    exit 1
fi

if [ "$(current_slot)" != "$active" ]; then
    echo "发布期间网关目标发生变化，保留两个实例以便检查。" >&2
    exit 1
fi

previous_config=$(probe 127.0.0.1:2019/config/)
if ! docker compose exec -T -e "API_SLOT=$next" gateway \
    caddy reload --config - --adapter caddyfile < Caddyfile || ! check_route "$next"; then
    echo "网关切换或入口健康检查失败。" >&2
    if [ "$next" != "$active" ] && probe "$active:8080/healthz" >/dev/null && restore_route; then
        echo "已恢复到 $active。" >&2
        docker compose stop "$next"
    else
        echo "未能确认入口状态，请检查网关和 API 日志，未停止任何实例。" >&2
    fi
    exit 1
fi

if [ "$next" != "$active" ]; then
    docker compose stop "$active"
fi
echo "发布成功，当前服务为 $next。"
