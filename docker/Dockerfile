### Webapp build
FROM node:22-bookworm@sha256:a9d1a8d55c021ed343f07bf360b214da01a663c00e1ea1ab925e64b296611a31 AS nodebuild

WORKDIR /webapp
COPY webapp/package.json webapp/package-lock.json ./
RUN CYPRESS_INSTALL_BINARY=0 CPPFLAGS="-DPNG_ARM_NEON_OPT=0" npm ci --no-audit --no-fund

COPY webapp/ ./
RUN npm run pack

### Go build
FROM golang:1.26-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff AS gobuild

WORKDIR /go/src/focalboard
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download
COPY Makefile ./
COPY server/ ./server/

ARG TARGETOS
ARG TARGETARCH
ARG BUILD_HASH=unknown

RUN EXCLUDE_ENTERPRISE=true make server-docker os=${TARGETOS} arch=${TARGETARCH} BUILD_HASH=${BUILD_HASH}

## Final image
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e

RUN mkdir -p /opt/focalboard/data/files
RUN chown -R nobody:nogroup /opt/focalboard

WORKDIR /opt/focalboard

COPY --from=gobuild /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=nodebuild --chown=nobody:nogroup /webapp/pack pack/
COPY --from=gobuild --chown=nobody:nogroup /go/src/focalboard/bin/docker/focalboard-server bin/
COPY --chown=nobody:nogroup LICENSE.txt LICENSE.txt
COPY --chown=nobody:nogroup docker/server_config.json config.json

USER nobody

EXPOSE 8000/tcp 9092/tcp

VOLUME /opt/focalboard/data

CMD ["/opt/focalboard/bin/focalboard-server"]
