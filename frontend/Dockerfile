# Build it from the repository root, where the lockfile is: docker build -f frontend/Dockerfile .
FROM node:26 AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY frontend/package.json frontend/
RUN npm ci
COPY frontend frontend
RUN npm run build -w frontend

# Static files only: see nginx.conf.
FROM nginx:alpine-slim
COPY frontend/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/frontend/dist /usr/share/nginx/html
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s CMD wget -qO /dev/null http://127.0.0.1:3000/ || exit 1
