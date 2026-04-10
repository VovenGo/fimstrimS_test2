FROM node:22-alpine AS build
WORKDIR /app/web
COPY web/package*.json ./
RUN npm install
COPY web .
ARG VITE_API_BASE=
ARG VITE_TURN_URL=turn:fimstrims.vovengo.com:3478
ARG VITE_TURN_USER=turnuser
ARG VITE_TURN_PASS=turnpass
ENV VITE_API_BASE=$VITE_API_BASE
ENV VITE_TURN_URL=$VITE_TURN_URL
ENV VITE_TURN_USER=$VITE_TURN_USER
ENV VITE_TURN_PASS=$VITE_TURN_PASS
RUN npm run build

FROM nginx:1.27-alpine
COPY --from=build /app/web/dist /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
