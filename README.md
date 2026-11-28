# blindcart

## CKKS profiles

Blindcart uses [Lattigo v6.2.0](https://pkg.go.dev/github.com/tuneinsight/lattigo/v6@v6.2.0/schemes/ckks)
with the standard ring, the library’s default secret and error distributions,
and its built-in NTT. The shared parameters live in `config/profiles.yaml`.

| Profile | LogN | LogQ | LogP | log₂(QP), approx. | Scale | Slots | Depth | 128-bit log₂(QP) cap |
| --- | ---: | --- | --- | ---: | ---: | ---: | ---: | ---: |
| P1 | 14 | 60, 42, 42 | 60 | 204 | 2³⁶ | 8,192 | 2 | 438 |
| P2 | 15 | 60, 42, 42, 42 | 60, 60 | 306 | 2³⁶ | 16,384 | 3 | 881 |

Both profiles support an absolute value up to 8,000,000. The server checks
both profiles at startup against the 128-bit classical limits for uniform
ternary secrets in the [Homomorphic Encryption Standard v1.1](https://homomorphicencryption.org/wp-content/uploads/2024/08/Homomorphic-Encryption-Standard-v1.1.pdf).

`BLINDCART_PROFILE=P2` selects P2 without a rebuild. Set
`BLINDCART_PROFILES_FILE` to use a different YAML file.
