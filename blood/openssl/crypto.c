// Seals and opens with AES-256-GCM, and checks Ed25519 signatures. Each returns 1 when it worked, and 0 also when a length is
// wrong.
#include <limits.h>
#include <openssl/evp.h>
#include <openssl/rand.h>
#include <stdint.h>

enum { KEY_LENGTH = 32, NONCE_LENGTH = 12, TAG_LENGTH = 16, SIGNATURE_LENGTH = 64 };

// `to` gets a new random nonce, the sealed bytes, then the tag.
int32_t scritto_crypto_seal(const uint8_t *key, size_t key_length, const uint8_t *plain, size_t length, uint8_t *to, size_t room) {
    if (key_length != KEY_LENGTH || length > INT_MAX || room != NONCE_LENGTH + length + TAG_LENGTH) return 0;
    uint8_t *sealed = to + NONCE_LENGTH;
    int moved = 0, rest = 0;
    EVP_CIPHER_CTX *work = EVP_CIPHER_CTX_new();
    int works = work && RAND_bytes(to, NONCE_LENGTH) == 1 && EVP_EncryptInit_ex(work, EVP_aes_256_gcm(), NULL, key, to) == 1 &&
        EVP_EncryptUpdate(work, sealed, &moved, plain, (int)length) == 1 && EVP_EncryptFinal_ex(work, sealed + moved, &rest) == 1 &&
        EVP_CIPHER_CTX_ctrl(work, EVP_CTRL_AEAD_GET_TAG, TAG_LENGTH, sealed + length) == 1;
    EVP_CIPHER_CTX_free(work);
    return works;
}

// Reads what seal wrote. When it fails, because of another key or a changed byte, `to` holds nothing to trust.
int32_t scritto_crypto_unseal(const uint8_t *key, size_t key_length, const uint8_t *all, size_t length, uint8_t *to, size_t room) {
    if (key_length != KEY_LENGTH || room > INT_MAX || length != NONCE_LENGTH + room + TAG_LENGTH) return 0;
    const uint8_t *sealed = all + NONCE_LENGTH;
    int moved = 0, rest = 0;
    EVP_CIPHER_CTX *work = EVP_CIPHER_CTX_new();
    int works = work && EVP_DecryptInit_ex(work, EVP_aes_256_gcm(), NULL, key, all) == 1 &&
        EVP_CIPHER_CTX_ctrl(work, EVP_CTRL_AEAD_SET_TAG, TAG_LENGTH, (void *)(sealed + room)) == 1 &&
        EVP_DecryptUpdate(work, to, &moved, sealed, (int)room) == 1 && EVP_DecryptFinal_ex(work, to + moved, &rest) == 1;
    EVP_CIPHER_CTX_free(work);
    return works;
}

int32_t scritto_crypto_is_signed(const uint8_t *key, size_t key_length, const uint8_t *text, size_t length,
    const uint8_t *signature, size_t signature_length) {
    if (key_length != KEY_LENGTH || signature_length != SIGNATURE_LENGTH) return 0;
    EVP_PKEY *signer = EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, NULL, key, key_length);
    EVP_MD_CTX *work = signer ? EVP_MD_CTX_new() : NULL;
    int works = work && EVP_DigestVerifyInit(work, NULL, NULL, NULL, signer) == 1 &&
        EVP_DigestVerify(work, signature, signature_length, text, length) == 1;
    EVP_MD_CTX_free(work);
    EVP_PKEY_free(signer);
    return works;
}
