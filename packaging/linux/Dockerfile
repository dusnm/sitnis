# Builds the desktop app's .deb and .rpm (task desktop:release). Ubuntu
# 22.04 for its older glibc: a package needs the glibc it was built against
# or newer, so one built here runs on Debian 12, Ubuntu 22.04 and later,
# Fedora and openSUSE.
FROM node:22-bookworm-slim AS node

FROM ubuntu:22.04

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
	&& apt-get install -y --no-install-recommends \
		build-essential ca-certificates curl file pkg-config \
		libwebkit2gtk-4.1-dev libgtk-3-dev librsvg2-dev libayatana-appindicator3-dev \
		patchelf rpm \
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
