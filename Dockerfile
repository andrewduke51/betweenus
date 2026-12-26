FROM docker.io/library/golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod main.go vault.go ./
COPY web/ web/
RUN CGO_ENABLED=0 go build -trimpath -o /betweenus .
FROM scratch
COPY --from=build /betweenus /betweenus
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/betweenus"]
