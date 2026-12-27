FROM golang:1.27-bookworm AS build
# Set Version explicitly so process-compose skips its online update check.
RUN CGO_ENABLED=0 go install -trimpath \
    -ldflags="-s -w -X github.com/f1bonacc1/process-compose/src/config.Version=1.130.0 -X github.com/f1bonacc1/process-compose/src/config.CheckForUpdates=false" \
    github.com/f1bonacc1/process-compose@v1.130.0

FROM nvidia/cuda:13.0.2-base-ubuntu24.04
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl xz-utils libstdc++6 tini && rm -rf /var/lib/apt/lists/*

# Keep the installer outside the persistent /nix mount.
RUN curl -fsSL --retry 3 https://releases.nixos.org/nix/nix-2.36.1/nix-2.36.1-x86_64-linux.tar.xz -o /opt/nix.tar.xz && \
    echo "f2e2db957cdd61d1553e1080e984044413cf46c714ce06ba2e2cc9b84297e678  /opt/nix.tar.xz" | sha256sum -c - && \
    mkdir -p /etc/nix /nix && \
    printf '%s\n' 'experimental-features = nix-command flakes' 'build-users-group =' 'sandbox = false' > /etc/nix/nix.conf

COPY --from=build /go/bin/process-compose /usr/local/bin/process-compose
ENV PATH="/root/.nix-profile/bin:/nix/var/nix/profiles/default/bin:${PATH}" \
    NIX_SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    PC_ADDRESS=127.0.0.1
WORKDIR /root
COPY init /init
ENTRYPOINT ["/usr/bin/tini", "--", "/init"]
