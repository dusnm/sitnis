# Builds the desktop app's packages (task desktop:package): the .deb and
# .rpm, and the Windows -setup.exe cross-compiled with cargo-xwin.
#
# Linux packages build on Ubuntu 22.04 for its older glibc: a package needs
# the glibc it was built against or newer, so one built there runs on
# Debian 12, Ubuntu 22.04 and later, Fedora and openSUSE. The Windows
# installer builds on BASE=ubuntu:24.04: Tauri's NSIS script needs NSIS
# 3.09 (Win\RestartManager.nsh), and 22.04 has 3.08.
ARG BASE=ubuntu:22.04

FROM node:22-bookworm-slim AS node

FROM ${BASE}

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
	&& apt-get install -y --no-install-recommends \
		build-essential ca-certificates curl file pkg-config \
		libwebkit2gtk-4.1-dev libgtk-3-dev librsvg2-dev libayatana-appindicator3-dev \
		patchelf rpm \
		nsis lld llvm clang \
	&& rm -rf /var/lib/apt/lists/*

# Node's own build targets glibc 2.28, so its binaries run here.
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
	&& ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx

# The toolchain is shared read-only; the build runs as the caller's user
# with CARGO_HOME and the target folder in a mounted cache.
ENV RUSTUP_HOME=/usr/local/rustup PATH=/usr/local/cargo/bin:$PATH
RUN curl -fsSL https://sh.rustup.rs \
	| CARGO_HOME=/usr/local/cargo sh -s -- -y --profile minimal --default-toolchain stable --no-modify-path \
	&& chmod -R a+rX /usr/local/rustup /usr/local/cargo

# Windows: the MSVC target, linked by LLVM (lld-link, llvm-rc, and
# clang-cl, which is clang under that name), with the Windows SDK and CRT
# that cargo-xwin downloads into XWIN_CACHE_DIR (in the mounted cache) on
# first use.
ARG CARGO_XWIN_VERSION=0.25.0
RUN ln -s "$(readlink -f "$(command -v clang)")" /usr/local/bin/clang-cl \
	&& rustup target add x86_64-pc-windows-msvc \
	&& curl -fsSL "https://github.com/rust-cross/cargo-xwin/releases/download/v${CARGO_XWIN_VERSION}/cargo-xwin-v${CARGO_XWIN_VERSION}.x86_64-unknown-linux-musl.tar.gz" \
		| tar -xz -C /usr/local/cargo/bin cargo-xwin \
	&& chmod -R a+rX /usr/local/rustup /usr/local/cargo
