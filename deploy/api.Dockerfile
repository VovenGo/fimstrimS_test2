FROM golang:1.24 AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/fimstrims-api ./cmd/api

FROM gcr.io/distroless/static-debian12
COPY --from=builder /bin/fimstrims-api /fimstrims-api
EXPOSE 8080
ENTRYPOINT ["/fimstrims-api"]
