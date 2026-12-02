FROM node:latest AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:latest
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html

# Backend address on dokploy-network (its fixed alias), and the API host it expects...
ENV API_UPSTREAM=http://prelude-backend:8000 \
    API_HOST=localhost
EXPOSE 80
