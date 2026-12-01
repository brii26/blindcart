# Situs dokumentasi API

Tools: Swagger UI (`swagger-ui-dist` 5.36.0 dari jsDelivr) dan GitHub Pages.

| Bagian | Sumber |
| --- | --- |
| Pengantar | `docs/site/index.html` |
| Referensi API | `docs/site/api.html` |
| Server API | `docs/openapi.yaml` |
| API lokal klien | `docs/openapi-client.yaml` |

- Preview lokal: `make api-docs` (alamat dari `BLINDCART_DOCS_ADDR`).
- Deploy: otomatis lewat `.github/workflows/docs.yml` saat ada push ke `main` yang mengubah `docs/` atau `scripts/docs/`, atau manual dari tab Actions. Source GitHub Pages harus **GitHub Actions**.
- `go test ./...` mengecek definisi API tetap sesuai dengan kode.
