# syntax=docker/dockerfile:1

# TongStock 官网静态站点镜像（Astro/Starlight 产物 + nginx）。
# 构建上下文为 site/（CI 见 .github/workflows/docker-images.yml 的 build-site）。
# 站点只有静态页面：无后端、无 API、无 Web UI。

FROM node:24-bookworm-slim AS build

# 部署位置由构建期注入；默认值对应自托管域名（根路径）。
ARG SITE_URL=https://tongstock.wnbgj.com
ARG SITE_BASE=/
ARG REPO_URL=https://github.com/sjzsdu/tongstock

ENV SITE_URL=${SITE_URL} \
    SITE_BASE=${SITE_BASE} \
    REPO_URL=${REPO_URL} \
    ASTRO_TELEMETRY_DISABLED=1

WORKDIR /site
RUN npm install -g pnpm@10

COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY . .

# gen-downloads 拿不到 GitHub Releases 时会写空清单，不会阻塞构建。
RUN pnpm build

FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /site/dist /usr/share/nginx/html

EXPOSE 80
