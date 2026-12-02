FROM node:latest AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:latest
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html

# Backend address inside the stack, and the API host it expects (see compose.prod.yml)...
ENV API_UPSTREAM=http://backend:8000 \
    API_HOST=localhost
EXPOSE 80
