ARG GO_VERSION=1
FROM golang:${GO_VERSION}-bookworm as builder

WORKDIR /usr/src/app
COPY go.mod ./
# go.sum currently not required as no non-standard-package dependencies required.
# COPY go.sum ./
ENV CGO_ENABLED=0
RUN go mod download && go mod verify
COPY . .
RUN go build -v -o /caltopo-tracker-sync ./cmd/caltopo-tracker-sync

FROM scratch

COPY --from=builder /caltopo-tracker-sync /caltopo-tracker-sync
COPY --from=builder /etc/ssl/ /etc/ssl/
CMD ["/caltopo-tracker-sync"]
