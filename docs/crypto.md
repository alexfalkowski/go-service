# 🔑 Cryptography

[← Back to README](../README.md)

The crypto root config is `crypto.Config` and supports multiple key types. Most fields are source strings.

Example:

```yaml
crypto:
  aes:
    key: file:test/secrets/aes
  ed25519:
    public: file:test/secrets/ed25519_public
    private: file:test/secrets/ed25519_private
  hmac:
    key: file:test/secrets/hmac
  rsa:
    public: file:test/secrets/rsa_public
    private: file:test/secrets/rsa_private
```

> [!NOTE]
>
> - AES keys must be 16/24/32 bytes after resolving the source string.
> - HMAC keys must resolve to at least 32 bytes. Use a high-entropy secret and keep it private.
> - RSA keys expect PKCS#1 PEM blocks (`RSA PUBLIC KEY` / `RSA PRIVATE KEY`) and must be at least 4096 bits.
> - Ed25519 expects PKIX `PUBLIC KEY` and PKCS#8 `PRIVATE KEY` PEM blocks.

AES and RSA encryption APIs accept `crypto.Message`. `Data` is encrypted or
decrypted, while `Meta` is authenticated context that must match during
decryption. AES-GCM uses `Meta` as associated data; RSA-OAEP uses it as the
OAEP label.

## AES-GCM key rotation

Rotate each key before it reaches [2³² encryptions](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce).
Count all processes and restarts that use the same key. Each call generates a
random 96-bit nonce and the library does not track the total. Keep the old key
available for decryption until you have re-encrypted or retired its ciphertext.

## HMAC-SHA-512 keys

Before upgrading, rotate any key shorter than 32 bytes on both signers and
verifiers. Previously generated 32-character keys still work.

`hmac.Generator.Generate` returns a random 64-character alphanumeric key.
Store the key unchanged in the file or environment variable referenced by
`crypto.hmac.key`. A `file:` source trims leading and trailing whitespace.
An `env:` source or a literal preserves it, including any trailing newline.
The signer checks the 32-byte minimum after resolving the source and uses
those bytes verbatim.

## Random text

`rand.Generator.Text()` returns a 26-character string using `A–Z` and `2–7`,
matching the alphabet of [Go's rand.Text](https://pkg.go.dev/crypto/rand#Text).
It reads from the generator's configured source and returns an error if the
read fails. Use `GenerateText(size)` for alphanumeric strings of a chosen length.

## Dependencies

![Dependencies](../assets/crypto.png)
