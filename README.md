<p align="center">
  <h1 align="center" style="margin-bottom:0">Hammond</h1>

  <p align="center">
    A self-hosted vehicle expense tracking system with support for multiple users.
    <br />
    <a href="https://github.com/AlfHou/hammond"><strong>Explore the docs »</strong></a>
    <br />
    <br />
    <a href="https://github.com/AlfHou/hammond/issues">Report Bug</a>
    ·
    <a href="https://github.com/AlfHou/hammond/issues">Request Feature</a>
        ·
    <a href="Screenshots.md">Screenshots</a>
  </p>
</p>

<!-- TABLE OF CONTENTS -->

## Table of Contents

- [About the Project](#about-the-project)
  - [Motivation](#motivation)
  - [Built With](#built-with)
  - [Features](#features)
- [Installation](#installation)
- [Contributing](#contributing)
- [License](#license)
- [Roadmap](#roadmap)
- [Contact](#contact)

<!-- ABOUT THE PROJECT -->

## About The Project

Hammond is a self hosted vehicle management system to track fuel and other 
expenses related to all of your vehicles. 
It supports multiple users sharing multiple vehicles. 
It is the logical successor to Clarkson which has not been updated for quite some time now. 
This repo is again a fork of akhilrex's great [project](https://github.com/akhilrex/hammond).

### Motivation and Developer Notes

As mentioned, this project is a fork of 
akhilrex's [project](https://github.com/akhilrex/hammond) which is no longer active. 
To prevent the same from happeing to this project, we are seeking to add more 
maintainers/collaborators who have access to merge PRs.

We are trying our best to update with new features and feedback is very welcome.

The project is written using Go for the backend and Vuejs for the front end. 

![Product Name Screen Shot][product-screenshot] [More Screenshots](Screenshots.md)

### Built With

- [Go](https://golang.org/)
- [Go-Gin](https://github.com/gin-gonic/gin)
- [GORM](https://github.com/go-gorm/gorm)
- [SQLite](https://www.sqlite.org/index.html)
- [VueJS](https://vuejs.org/)
- [Vuex](https://vuex.vuejs.org/)
- [Buefy](https://buefy.org/)

### Features

- Migrate data from Clarkson
- Add/Manage multiple vehicles
- Add/Manage multiple users
- Track fuel and other expenses
- Share vehicles across multiple users
- Save attachment against vehicles
- Quick Entries (take a photo of a receipt or pump screen to make entry later)
- Vehicle level and overall reporting
- Import from Fuelly and Drivvo

## Installation

The easiest way to run Hammond is to run it as a docker container.

### Using Docker

Simple setup without mounted volumes (for testing and evaluation)

```sh
  docker run -d -p 3000:3000 --name=hammond ghcr.io/zhoob2004/hammond:latest
```

Binding local volumes to the container

```sh
   docker run -d -p 3000:3000 --name=hammond -v "/host/path/to/assets:/assets" -v "/host/path/to/config:/config"  ghcr.io/zhoob2004/hammond:latest
```

### Using Docker-Compose

Modify the docker compose file provided [here](https://github.com/alfhou/hammond/blob/master/docker-compose.yml) 
to update the volume and port binding and run the following command

```yaml
version: '2.1'
services:
  hammond:
    image: ghcr.io/zhoob2004/hammond:latest
    container_name: hammond
    volumes:
      - /path/to/config:/config
      - /path/to/data:/assets
    ports:
      - 3000:3000
    restart: unless-stopped
```

```sh
   docker-compose up -d
```

### Install on Kubernetes

You can install Hammond on Kubernetes by using Helm. The
[Helm chart for Hammond](https://github.com/djjudas21/charts/tree/main/charts/hammond)
is maintained by djjudas21.

Check out the default [`values.yaml`](https://github.com/djjudas21/charts/blob/main/charts/hammond/values.yaml)
to see what you can override.

```console
helm repo add djjudas21 https://djjudas21.github.io/charts/
helm repo update djjudas21
helm install djjudas21/hammond
```

### Build from Source / Ubuntu Installation

Although personally I feel that using the docker container is the best way of using 
and enjoying something like hammond, a lot of people in the community are still not 
comfortable with using Docker and wanted to host it natively on their Linux servers.
Follow the link below to get a guide on how to build hammond from source.

[Build from source / Ubuntu Guide](docs/ubuntu-install.md)

### Environment Variables

| Name | Description                                                                                                                | Default |
| ---- | -------------------------------------------------------------------------------------------------------------------------- | ------- |
| HAMMOND_ENABLE_CLARKSON_MIGRATION | Explicitly enable first-run Clarkson migration. | false |
| HAMMOND_CLARKSON_DSN | Exact allowed Clarkson MySQL connection string; required when migration is enabled. | (empty) |
| PORT | Change the internal port of the application. If you change this you might have to change your docker configuration as well | (empty) |

### Authentication and upgrading

Hammond uses 256-bit random access and refresh credentials, with only SHA-256 digests stored in the database. The login and refresh JSON response fields are unchanged; tokens are opaque, not JWTs. Existing JWT sessions are invalidated on upgrade, so sign in again. The `JWT_SECRET` environment variable is no longer used and may be removed. Startup creates the session tables automatically.

API clients should supply the access token in the `Authorization: Bearer <token>` header (the historical raw Authorization value is also supported). Refresh with `POST /api/refresh` and the refresh token in the JSON body; an expired access token is not required. Access grants expire after at most 72 hours and refresh sessions expire after 20 days, without sliding renewal. `POST /api/logout` with the refresh token revokes that session. Password changes and disabling a user revoke all their sessions. Passwords must be 8 to 72 UTF-8 bytes for new registrations and changes. The browser uses host-only HttpOnly, Secure, SameSite=Lax cookies and a same-origin CSRF header. Existing browser sessions must sign in again when upgrading to this version. For a deliberately HTTP-only local installation, set `HAMMOND_INSECURE_HTTP=true`; this disables OIDC and trusted proxy authentication. Leave it unset behind an HTTPS reverse proxy.

Vehicle records and imports require membership; vehicle settings, deletion and sharing require ownership. Administrators do not implicitly gain access to other users' vehicles or receipts. The user directory returns only IDs and names to non-administrators. Attachments are downloaded via an authenticated header; anonymous assets and URL query access tokens are no longer supported. See [authentication audit](docs/auth-audit.md) for the detailed policy and follow-up scope.

### Optional OpenID Connect (Authelia)

Local authentication works without an identity provider. To enable SSO, configure the following environment variables:

| Variable | Value |
| --- | --- |
| `HAMMOND_PUBLIC_URL` | Canonical HTTPS origin of Hammond, e.g. `https://hammond.example.com` |
| `HAMMOND_OIDC_ENABLED` | `true` |
| `HAMMOND_OIDC_ISSUER` | Exact OIDC issuer, e.g. `https://auth.example.com` |
| `HAMMOND_OIDC_CLIENT_ID` | Registered client ID |
| `HAMMOND_OIDC_CLIENT_SECRET` | Plain client secret, supplied via a secret/environment mechanism |
| `HAMMOND_OIDC_LABEL` | Login button label (default `Authelia`) |
| `HAMMOND_OIDC_AUTO_LINK` | `false` by default; `true` permits first-login linking by a trusted provider's verified email |
| `HAMMOND_OIDC_AUTO_PROVISION` | `false` by default; `true` permits new verified-email users with USER role |
| `HAMMOND_OIDC_TOKEN_AUTH_METHOD` | `client_secret_basic` (default) or `client_secret_post` |

See [OIDC configuration and account linking](docs/oidc.md) for Authelia client registration, migration, testing and security details. No identity-provider role or group changes Hammond roles or vehicle ownership.

### Optional trusted reverse-proxy authentication

For transparent SSO with Authelia/Traefik or another trusted authentication proxy, enable the following settings. No OIDC client registration is needed.

| Variable | Value |
| --- | --- |
| `HAMMOND_PUBLIC_URL` | Canonical HTTPS origin |
| `HAMMOND_PROXY_AUTH_ENABLED` | `true` (disabled by default) |
| `HAMMOND_PROXY_AUTH_TRUSTED_PROXIES` | Comma-separated IP addresses/CIDRs of the actual immediate proxy peers |
| `HAMMOND_PROXY_AUTH_NAMESPACE` | Stable identity namespace (default `authelia`) |
| `HAMMOND_PROXY_AUTH_USER_HEADER` | Authenticated username header (default `Remote-User`) |
| `HAMMOND_PROXY_AUTH_EMAIL_HEADER` | Authenticated email header (default `Remote-Email`) |
| `HAMMOND_PROXY_AUTH_AUTO_LINK` | `true` to link unique existing local emails (default `false`) |
| `HAMMOND_PROXY_AUTH_AUTO_PROVISION` | `true` to create ordinary users (default `false`) |
| `HAMMOND_PROXY_AUTH_LOGOUT_URL` | Optional HTTPS URL for the proxy's logout UI |

**Required trust boundary:** restrict backend network access and strip client-supplied identity headers before the forward-auth middleware adds authenticated values. Only trust specific proxy peers, not the entire client network. See [trusted proxy configuration](docs/proxy-auth.md) for the complete deployment requirements, identity precedence, recovery route and Traefik example.

### Setup

When you open Hammond for the first time after a fresh install, you will be presented with the option to either import data from an existing Clarkson instance or setup a fresh instance.

#### Migration from Clarkson

You will have to ensure that the Clarkson database is accessible from the Hammond deployment. In case it is not directly possible, you can always take a backup of the Clarkson database and host it somewhere accessible to Hammond using a temporary container. If the access problem is sorted, you will have to enter the connection string the Clarkson database in the following format.

```
        user:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4&parseTime=True&loc=Local
```

You can check the connectivity from the screen as well.

Clarkson migration is disabled by default. Set both `HAMMOND_ENABLE_CLARKSON_MIGRATION=true` and `HAMMOND_CLARKSON_DSN` to the exact allowed connection string before starting the application. The supplied URL must match that value, and the local database must contain no accounts. Compatible bcrypt password hashes are preserved; unsupported legacy password formats fail the migration atomically rather than installing a shared default password.

#### Fresh setup

You will have to provide your name, email and password so that an admin user can be created for you.

Once done you will be taken to the login page.

Go through the settings page once and change relevant settings before you start adding vehicles and expenses.

## CI and development

See [CI and testing](docs/ci.md) for toolchain versions, synthetic test data, coverage and image tags. See [development backlog](docs/backlog.md) for known issues and planned changes.

## Contributing

### Dev Setup

If you want to contribute to the project you need to set it up
for development first.

Fork and clone the project. Once you have it on your own machine,
open up a terminal and navigate to the `server/` directory.

In the `server/` directory run the command `go run main.go`.
After some initial
setup, the server should be listening on at port `3000`.

Next, open a new terminal. Navigate to the `ui/` directory and run `npm ci`.
This will install all the dependencies for the frontend.
After the command is done running, run `npm run dev`. After some output, the
frontend should be accessible at `http://localhost:8080`.

If you are sent straight to the login screen, try closing the page and opening
it again. You should be greeted with a setup wizard the first time you run the
project.

Now, simply follow the instructions in order to set up your fresh install.

## License

Distributed under the GPL-3.0 License. See `LICENSE` for more information.

## Roadmap

- [ ] More reports
- [ ] Vehicle specific reminders (servicing etc)
- [ ] Native installer for Windows/Linux/MacOS

<!-- CONTACT -->

## Contact

Project Link: [https://github.com/AlfHou/hammond](https://github.com/AlfHou/hammond)

[product-screenshot]: images/screenshot.jpg
