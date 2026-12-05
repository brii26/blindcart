# API Documentation Site

Published at <https://brii26.github.io/blindcart/>. Tools: Swagger UI (`swagger-ui-dist` 5.36.0 from jsDelivr) and GitHub Pages.

| Part | Source |
| --- | --- |
| Introduction | `docs/site/index.html` |
| API reference | `docs/site/api.html` |
| Server API | `docs/openapi.yaml` |
| Local client API | `docs/openapi-client.yaml` |

- Local preview: `make api-docs` (address from `BLINDCART_DOCS_ADDR`).
- Deploy: automatic through `.github/workflows/docs.yml` on a push to `main` that changes `docs/` or `scripts/docs/`, or manual from the Actions tab. The GitHub Pages source must be **GitHub Actions**.
- `go test ./...` checks that the API definitions still match the code.
