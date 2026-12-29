FROM node:24-alpine AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26.12-alpine AS compile
WORKDIR /src
ENV CGO_ENABLED=0 GOMAXPROCS=2
COPY go.mod go.sum ./
RUN go mod download
COPY *.go *.json schema.sql ./
COPY --from=ui /ui/dist/ web/dist/
RUN go test ./... && go vet ./... && go build -trimpath -ldflags="-s -w" -o /out/tianbao .

FROM compile AS notices
COPY scripts/collect-licenses.go /collector.go
RUN go mod download all && go run /collector.go /notices
COPY --from=ui /ui/node_modules/vue/LICENSE /notices/frontend/vue-LICENSE
COPY --from=ui /ui/node_modules/lucide-vue-next/LICENSE /notices/frontend/lucide-LICENSE
COPY licenses/ /notices/frontend/

FROM scratch AS runtime
COPY --from=compile /out/tianbao /tianbao
COPY --from=notices /notices /licenses
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/tianbao"]
