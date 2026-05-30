FROM golang:1.23-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/snailmail-sshd .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/snailmail-api ./cmd/snailmail-api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/snailmail-admin ./cmd/snailmail-admin
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/snailmail-worker ./cmd/snailmail-worker

FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates tzdata

RUN adduser -D -h /app snailmail
WORKDIR /app

COPY --from=build /out/snailmail-sshd /app/snailmail-sshd
COPY --from=build /out/snailmail-api /app/snailmail-api
COPY --from=build /out/snailmail-admin /app/snailmail-admin
COPY --from=build /out/snailmail-worker /app/snailmail-worker
COPY migrations /app/migrations

RUN mkdir -p /app/.ssh && chown -R snailmail:snailmail /app

USER snailmail

ENV SNAILMAIL_MIGRATIONS_DIR=/app/migrations

CMD ["/app/snailmail-api"]
