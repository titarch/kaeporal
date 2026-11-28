FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kaeporal ./cmd/kaeporal

FROM scratch
COPY --from=build /kaeporal /kaeporal
USER 1000:1000
ENTRYPOINT ["/kaeporal"]
CMD ["serve"]
