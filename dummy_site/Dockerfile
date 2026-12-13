FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /dummysite-controller .

FROM gcr.io/distroless/static:nonroot
COPY --from=build /dummysite-controller /dummysite-controller

ENTRYPOINT ["/dummysite-controller"]
