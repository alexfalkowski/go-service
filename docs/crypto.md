# 🔑 Cryptography

[← Back to README](../README.md)

Configure the keys your service needs under `crypto`. Store them in files or environment variables and use [source strings](configuration.md#source-strings) in the configuration. With `module.Server` or `module.Client`, request the corresponding dependency in your component's constructor.

| Task | Request from the service bundle | Key material |
| --- | --- | --- |
| Encrypt and decrypt with AES-GCM | `*aes.Cipher` | 16, 24 or 32 bytes |
| Sign or verify with a shared secret | `*hmac.Signer` | At least 32 bytes of high-entropy secret material |
| Sign or verify with Ed25519 | `*ed25519.Signer` or `*ed25519.Verifier` | PKCS#8 `PRIVATE KEY` for signing or PKIX `PUBLIC KEY` for verification, in PEM format |
| Encrypt or decrypt with RSA | `*rsa.Encryptor` or `*rsa.Decryptor` | PKCS#1 PEM `RSA PUBLIC KEY` for encryption or `RSA PRIVATE KEY` for decryption, at least 4096 bits |

For example, mount the keys under `/run/secrets` and include only the entries you use.

```yaml
crypto:
  aes:
    key: file:/run/secrets/aes
  ed25519:
    public: file:/run/secrets/ed25519_public
    private: file:/run/secrets/ed25519_private
  hmac:
    key: file:/run/secrets/hmac
  rsa:
    public: file:/run/secrets/rsa_public
    private: file:/run/secrets/rsa_private
```

For AES and RSA, put the content you want to encrypt in `crypto.Message.Data`. Use `Meta` to bind the ciphertext to a context such as a tenant ID. You need the same `Meta` value to decrypt it.

## AES-GCM key rotation

Rotate each key before it reaches [2³² encryptions](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce). Track usage across all processes and restarts that share the key. Keep the old key available for decryption until you have re-encrypted or retired its ciphertext.

## HMAC-SHA-512 keys

Before upgrading, rotate any key shorter than 32 bytes on both signers and verifiers. Previously generated 32-character keys still work.

Make sure every signer and verifier reads the same bytes. A `file:` source trims leading and trailing whitespace. An `env:` source preserves it, including any trailing newline. Check for this difference if verification fails after moving a key between sources.

## Random text

Request `*rand.Generator` from `crypto/rand` in your constructor. Use `Text()` for 26 characters from the alphabet `A–Z` and `2–7`, or `GenerateText(size)` for an alphanumeric string of a chosen length. Check the error before using the result.
