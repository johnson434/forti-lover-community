FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.* ./
COPY cmd/ cmd/
COPY internal/ internal/
RUN go mod tidy && go test ./... && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/forti-lover ./cmd/http

FROM debian:bookworm-slim AS runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/forti-lover /usr/local/bin/forti-lover
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/forti-lover"]

FROM runtime AS lambda
COPY --from=public.ecr.aws/awsguru/aws-lambda-adapter:1.1.0 /lambda-adapter /opt/extensions/lambda-adapter
ENV AWS_LWA_PORT=8080 AWS_LWA_READINESS_CHECK_PATH=/healthz AWS_LWA_READINESS_CHECK_HEALTHY_STATUS=200

FROM runtime AS kubernetes
USER 65532:65532