FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /server ./cmd/server

# Alpine, not an empty image, because it has the certificates for https.
FROM alpine:3
RUN adduser -D -u 10001 app
USER app
COPY --from=build /server /server
EXPOSE 8082
ENTRYPOINT ["/server"]
