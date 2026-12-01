# API documentation site

| Part | Source |
| --- | --- |
| Introduction | `docs/site/index.html` |
| API reference | `docs/site/api.html`, rendered by Swagger UI (`swagger-ui-dist` 5.36.0 from jsDelivr) |
| Server API | `docs/openapi.yaml` |
| Client local API | `docs/openapi-client.yaml` |
| Hosting | GitHub Pages, deployed by `.github/workflows/docs.yml` |

## Preview

```bash
make api-docs
```

This builds the site into `dist/docs` and serves it on `BLINDCART_DOCS_ADDR`.

## Rebuild and deploy

A push to `main` that changes `docs/`, `scripts/docs/` or the workflow deploys the site again. The workflow can also be started by hand from the Actions tab. GitHub Pages must use **GitHub Actions** as its source in the repository settings.

`go test ./...` checks that both API definitions match the Go types and that the introduction lists every error code.
