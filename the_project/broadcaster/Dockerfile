FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /todo_broadcaster .

FROM gcr.io/distroless/static
COPY --from=build /todo_broadcaster /todo_broadcaster

CMD ["/todo_broadcaster"]
