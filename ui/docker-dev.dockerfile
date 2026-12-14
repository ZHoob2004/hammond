FROM node:22-bookworm
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci --no-audit --no-fund
EXPOSE 8080
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]
