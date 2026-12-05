# syntax=docker/dockerfile:1.7
#
# All-in-one image for free-tier hosting. Render's free plan has no private
# services, so every gRPC service and the GraphQL gateway share one container
# and talk over loopback. PostgreSQL and Redis stay managed services.
#
#   docker build -f Dockerfile.allinone -t socialflow:allinone .

FROM golang:1.26.2-alpine AS build
RUN apk add --no-cache git
WORKDIR /src
ENV CGO_ENABLED=0 \
    GOOS=linux

COPY go.work go.work.sum ./
COPY backend ./backend

RUN set -eux; \
    for svc in user-service post-service follow-service feed-service notification-service moderation-service chat-service; do \
        go build -trimpath -ldflags="-s -w" -o "/out/${svc}" "./backend/${svc}/cmd/server"; \
    done; \
    go build -trimpath -ldflags="-s -w" -o /out/api-gateway ./backend/api-gateway

FROM alpine:3.21
RUN apk add --no-cache bash postgresql-client ca-certificates tzdata redis

COPY --from=migrate/migrate:v4.18.1 /usr/local/bin/migrate /usr/local/bin/migrate
COPY --from=build /out /app/bin

COPY backend/user-service/migrations /app/migrations/user-service
COPY backend/post-service/migrations /app/migrations/post-service
COPY backend/follow-service/migrations /app/migrations/follow-service
COPY backend/notification-service/migrations /app/migrations/notification-service
COPY backend/moderation-service/migrations /app/migrations/moderation-service
COPY backend/chat-service/migrations /app/migrations/chat-service

COPY deploy/docker/entrypoint-allinone.sh /app/entrypoint.sh
RUN sed -i 's/\r$//' /app/entrypoint.sh && chmod +x /app/entrypoint.sh

EXPOSE 10000
CMD ["bash", "/app/entrypoint.sh"]
