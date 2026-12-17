FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
LABEL org.opencontainers.image.source="https://github.com/3164481170/CageX"
ENV LANG=C.UTF-8 DISPLAY=:1 HOME=/home/cage
COPY --chmod=755 session /usr/local/bin/session
COPY --chmod=644 desk.py timezone.py horizon.svg /usr/local/bin/
ARG CX_MODE=full
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    --mount=type=cache,target=/var/lib/apt/lists,sharing=locked \
    --mount=type=cache,target=/root/.npm,sharing=locked \
    set -eu; rm -f /etc/apt/apt.conf.d/docker-clean; \
    printf 'Acquire::Retries "4";\nAcquire::http::Timeout "30";\nAcquire::https::Timeout "30";\n' > /etc/apt/apt.conf.d/90cagex; export DEBIAN_FRONTEND=noninteractive; \
    apt-get -o Acquire::Retries=3 update; \
    apt-get install -y --no-install-recommends ca-certificates tzdata curl git openssh-client \
      tigervnc-standalone-server tigervnc-tools xauth x11-utils x11-xserver-utils \
      novnc websockify dbus-x11 openbox lxpanel pcmanfm xterm fonts-noto-cjk \
      chromium chromium-sandbox; \
    test -f /usr/share/novnc/vnc.html; \
    useradd --create-home --shell /bin/bash cage; \
    install -d -o cage -g cage /home/cage/Projects; \
    if [ "$CX_MODE" = full ]; then export HOME=/root; \
    curl -fsSL --retry 4 --connect-timeout 15 --max-time 90 https://downloads.claude.ai/claude-desktop/key.asc -o /etc/apt/keyrings/anthropic.asc; \
    echo 'bd70a5e4a268002704024ceba7f8446024114e94f3f0bdd11c23a9e592be81c6  /etc/apt/keyrings/anthropic.asc' | sha256sum -c -; \
    echo 'deb [signed-by=/etc/apt/keyrings/anthropic.asc] https://downloads.claude.ai/claude-desktop/apt/stable stable main' > /etc/apt/sources.list.d/anthropic.list; \
    apt-get -o Acquire::Retries=3 -o APT::Update::Error-Mode=any update; \
    apt-get install -y --no-install-recommends claude-desktop npm; \
    npm install -g --no-audit --no-fund @anthropic-ai/claude-code; \
    claude --version; fi
USER cage
ENTRYPOINT ["/usr/local/bin/session"]
