#!/bin/bash
set -uo pipefail

# One free Render instance hosts every SocialFlow process. The gRPC services and
# the gateway use the same loopback addresses the k8s manifests use, so the
# application code needs no changes beyond environment variables.

BASE_URL="${DATABASE_BASE_URL:?DATABASE_BASE_URL is required}"
if [ -n "${DB_SSLMODE-require}" ]; then
  SSL_SUFFIX="?sslmode=${DB_SSLMODE-require}"
else
  SSL_SUFFIX=""
fi
ADMIN_URL="${BASE_URL}/postgres${SSL_SUFFIX}"

echo "waiting for postgres"
for i in $(seq 1 60); do
  if psql "${ADMIN_URL}" -tAc "select 1" >/dev/null 2>&1; then
    echo "postgres ready after ${i}s"
    break
  fi
  sleep 1
done

provision() {
  local db="$1" svc="$2"
  local url="${BASE_URL}/${db}${SSL_SUFFIX}"
  if [ "$(psql "${ADMIN_URL}" -tAc "select 1 from pg_database where datname='${db}'")" != "1" ]; then
    psql "${ADMIN_URL}" -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"${db}\"" || return 1
    echo "created database ${db}"
  fi
  migrate -path "/app/migrations/${svc}" -database "${url}" up || return 1
  echo "migrated ${db}"
}

provision socialflow_users user-service || exit 1
provision socialflow_posts post-service || exit 1
provision socialflow_follows follow-service || exit 1
provision socialflow_notifications notification-service || exit 1
provision socialflow_moderation moderation-service || exit 1
provision socialflow_chat chat-service || exit 1

# Render's free tier has no managed Redis, so one runs beside the services.
# Everything here is cache- and fan-out-shaped: losing it on restart costs a
# warm path, not data, which is why persistence stays off.
start_redis() {
  if command -v redis-server >/dev/null 2>&1; then
    echo "starting redis on 127.0.0.1:6379"
    redis-server --bind 127.0.0.1 --port 6379 --save "" --appendonly no \
      --maxmemory 64mb --maxmemory-policy allkeys-lru --daemonize no \
      >/tmp/redis.log 2>&1 &
    for i in $(seq 1 30); do
      if redis-cli -h 127.0.0.1 -p 6379 ping >/dev/null 2>&1; then
        echo "redis ready after ${i}s"
        break
      fi
      sleep 1
    done
  else
    echo "redis-server missing; services will start without a cache" >&2
  fi
}
start_redis

export JWT_SECRET="${JWT_SECRET:?JWT_SECRET is required}"
# user-service signs with MYSECRETKEY while the gateway verifies JWT_SECRET
# first. One source of truth keeps the pair from drifting apart.
export MYSECRETKEY="${MYSECRETKEY:-${JWT_SECRET}}"
export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
export REDIS_DB="${REDIS_DB:-0}"
export ENV="${ENV:-production}"
export LOG_LEVEL="${LOG_LEVEL:-info}"
export ALLOWED_ORIGINS="${ALLOWED_ORIGINS:-*}"
export TRUST_PROXY_HEADERS="${TRUST_PROXY_HEADERS:-true}"

start() {
  local svc="$1" port="$2" admin="$3" db="$4"
  DATABASE_URL="${BASE_URL}/${db}${SSL_SUFFIX}" \
  DATABASE_READ_URL="${BASE_URL}/${db}${SSL_SUFFIX}" \
  PORT="${port}" \
  ADMIN_PORT="${admin}" \
  "/app/bin/${svc}" &
  echo "${svc} started on ${port}"
}

start user-service 50051 9091 socialflow_users
start post-service 50052 9092 socialflow_posts
start follow-service 50053 9093 socialflow_follows
start feed-service 50054 9094 socialflow_users
start notification-service 50055 9095 socialflow_notifications
start moderation-service 50056 9096 socialflow_moderation
start chat-service 50057 9097 socialflow_chat

sleep 3
echo "starting api-gateway"
PORT="${PORT:-10000}" ADMIN_PORT="${ADMIN_PORT:-9090}" /app/bin/api-gateway &
GATEWAY_PID=$!

trap 'kill 0' TERM INT
wait -n
STATUS=$?
echo "a service exited with status ${STATUS}" >&2
kill 0
