FROM golang:1.21-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o waybill-service ./cmd/waybill-service

FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /root/

COPY --from=builder /app/waybill-service .
COPY --from=builder /app/configs ./configs
COPY --from=builder /app/resources ./resources

EXPOSE 8082

CMD ["./waybill-service", "-config", "configs/config.yaml"]
