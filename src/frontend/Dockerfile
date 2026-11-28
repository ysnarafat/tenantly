# Build stage
FROM node:24-alpine AS builder

WORKDIR /app

COPY package*.json ./

RUN npm ci && npm cache clean --force

COPY . .

# Default to production
ARG BUILD_CONFIGURATION=production
ARG ANGULAR_PROJECT=customer-portal

RUN npx ng build "${ANGULAR_PROJECT}" --configuration="${BUILD_CONFIGURATION}"

# Production stage
FROM nginx:alpine

ARG ANGULAR_PROJECT=customer-portal
COPY --from=builder /app/dist/${ANGULAR_PROJECT}/browser /usr/share/nginx/html

COPY nginx.conf /etc/nginx/nginx.conf

# Run as the image's built-in non-root nginx user. Listens on 8080 (not 80)
# since binding a privileged port requires root.
RUN chown -R nginx:nginx /usr/share/nginx/html /var/cache/nginx /var/run /var/log/nginx

USER nginx

EXPOSE 8080

CMD ["nginx", "-g", "daemon off;"]
