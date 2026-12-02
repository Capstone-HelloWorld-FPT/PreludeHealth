FROM node:latest AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:latest
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html

# Internal address of the backend service, e.g. http://<dokploy-app-name>:8000...
ENV API_UPSTREAM=http://backend:8000
EXPOSE 80
