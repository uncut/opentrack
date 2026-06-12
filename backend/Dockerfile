FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/tracker-api ./cmd/api

FROM alpine:3.21
RUN adduser -D -H tracker
USER tracker
COPY --from=build /out/tracker-api /tracker-api
# Matches the port docker-compose runs the service on (PORT=4444).
EXPOSE 4444
ENTRYPOINT ["/tracker-api"]

