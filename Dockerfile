# syntax=docker/dockerfile:1

# ---------- 前端构建 ----------
FROM node:22-alpine AS frontend-builder
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./frontend/
RUN cd frontend && npm ci
COPY frontend/ ./frontend/
COPY internal/web/ ./internal/web/
RUN cd frontend && npm run build

# ---------- 后端构建 ----------
FROM golang:1.26-bookworm AS backend-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend-builder /src/internal/web/static ./internal/web/static
RUN CGO_ENABLED=0 go build -trimpath -o /app/groupguard .

# ---------- qrbind 依赖 ----------
FROM node:22-alpine AS qrbind-deps
WORKDIR /src/qrbind
COPY qrbind/package.json qrbind/package-lock.json ./
RUN npm ci --omit=dev

# ---------- 运行镜像（含 Node.js 供扫码绑定、Tesseract 供 OCR、ffmpeg 供视频截帧） ----------
FROM node:22-bookworm-slim
RUN apt-get update \
  && apt-get install -y --no-install-recommends tesseract-ocr tesseract-ocr-chi-sim tesseract-ocr-eng ffmpeg ca-certificates fonts-unifont \
  && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend-builder /app/groupguard ./groupguard
COPY qrbind/package.json qrbind/package-lock.json ./qrbind/
COPY qrbind/index.mjs ./qrbind/index.mjs
COPY --from=qrbind-deps /src/qrbind/node_modules ./qrbind/node_modules
RUN mkdir -p /app/data
EXPOSE 8090
VOLUME ["/app/data"]
ENTRYPOINT ["./groupguard"]
CMD ["-config", "config.yaml"]
