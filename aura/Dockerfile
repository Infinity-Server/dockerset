FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
ARG GOPROXY=https://proxy.golang.org,direct
RUN go mod download
COPY *.go ./
COPY assets ./assets
ARG TARGETARCH
RUN go test .
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /init .

FROM scratch
ENV API_VERSION=v1alpha1 API_GROUP=traefik.io API_CRD=ingressroutes
COPY --from=build /init /init
COPY custom /etc/caddy
CMD ["/init"]
