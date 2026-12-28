# Build it from the repository root, where the lockfile is: docker build -f frontend/Dockerfile .
FROM node:26 AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY frontend/package.json frontend/
RUN npm ci
COPY frontend frontend
RUN npm run build -w frontend

# Nitro bundles the server and its dependencies into .output, so no node_modules here.
FROM node:26-slim
WORKDIR /app
COPY --from=build /app/frontend/.output ./
ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=3000
EXPOSE 3000
USER node
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s CMD node -e "fetch('http://localhost:3000/').then(r => process.exit(r.ok ? 0 : 1), () => process.exit(1))"

CMD ["node", "server/index.mjs"]
