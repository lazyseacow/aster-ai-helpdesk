# ---- Build stage ----
FROM node:22-alpine AS build
WORKDIR /app

# Install dependencies first so Docker layer cache is reused when only sources change.
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
RUN npm run build

# ---- Runtime stage ----
FROM nginx:1.31-alpine AS runtime

# SPA fallback + /api reverse proxy configuration.
COPY nginx.conf /etc/nginx/conf.d/default.conf

# Static build output.
RUN rm -rf /usr/share/nginx/html/*
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=5 \
  CMD wget -q -O /dev/null http://127.0.0.1/healthz || exit 1

CMD ["nginx", "-g", "daemon off;"]
