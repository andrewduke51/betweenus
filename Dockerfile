FROM docker.io/library/golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod main.go vault.go metrics.go ./
COPY web/ web/
RUN CGO_ENABLED=0 go build -trimpath -o /betweenus .
FROM scratch
COPY --from=build /betweenus /betweenus
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/betweenus"]
