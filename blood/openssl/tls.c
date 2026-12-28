// The few OpenSSL calls Scritto needs, in a form that is safe to call from Blood: every text and certificate is copied, so
// neither side keeps an address of the other's memory. Handles are numbers, 0 when there is none.
//
// OpenSSL checks the certificates, by its own rules. This file only says which authorities to trust, which name to expect
// and which certificates the computer refuses.
#include <errno.h>
#include <openssl/err.h>
#include <openssl/pem.h>
#include <openssl/ssl.h>
#include <openssl/x509v3.h>
#include <stdint.h>
#include <string.h>
#include <sys/socket.h>

// What a call did. tls.blood has the same numbers.
enum { DONE = 0, WANTS_READ = -1, WANTS_WRITE = -2, ENDED = -3, CUT_OFF = -4, FAILED = -5 };

// Why it failed. tls.blood has the same numbers.
enum { OTHER, OLD_TLS, UNKNOWN_ISSUER, WRONG_NAME, EXPIRED, NOT_YET_VALID, BAD_CERTIFICATE };

// Only what gives forward secrecy, for servers that stop at TLS 1.2. TLS 1.3 has nothing else.
static const char TLS_1_2_CIPHERS[] = "ECDHE+AESGCM:ECDHE+CHACHA20:DHE+AESGCM:ECDHE+AES";

typedef struct {
    SSL_CTX *settings;
    STACK_OF(X509) *refused;
} Trust;

typedef struct {
    SSL *ssl;
    int socket;
    int is_cut_off;
    STACK_OF(X509) *refused;
} Session;

static Trust *trust_of(uint64_t handle) { return (Trust *)(uintptr_t)handle; }
static Session *session_of(uint64_t handle) { return (Session *)(uintptr_t)handle; }

// The socket. OpenSSL's own would end the app with SIGPIPE when the server is gone.

static int after_socket_call(BIO *bio, ssize_t moved, int try_again) {
    BIO_clear_retry_flags(bio);
    if (moved > 0) return (int)moved;
    if (moved < 0 && (errno == EAGAIN || errno == EWOULDBLOCK || errno == EINTR)) BIO_set_flags(bio, try_again | BIO_FLAGS_SHOULD_RETRY);
    else ((Session *)BIO_get_data(bio))->is_cut_off = 1;
    return -1;
}

static int socket_write(BIO *bio, const char *from, int length) {
#ifdef MSG_NOSIGNAL
    int flags = MSG_NOSIGNAL;
#else
    int flags = 0; // On the Mac the socket itself is set so, in scritto_tls_open.
#endif
    return after_socket_call(bio, send(((Session *)BIO_get_data(bio))->socket, from, (size_t)length, flags), BIO_FLAGS_WRITE);
}

static int socket_read(BIO *bio, char *to, int room) {
    return after_socket_call(bio, recv(((Session *)BIO_get_data(bio))->socket, to, (size_t)room, 0), BIO_FLAGS_READ);
}

static long socket_control(BIO *bio, int command, long number, void *pointer) {
    (void)bio, (void)number, (void)pointer;
    return command == BIO_CTRL_FLUSH;
}

static BIO_METHOD *socket_method;

static void make_socket_method(void) {
    socket_method = BIO_meth_new(BIO_get_new_index() | BIO_TYPE_SOURCE_SINK, "Scritto's socket");
    if (!socket_method) return;
    BIO_meth_set_write(socket_method, socket_write);
    BIO_meth_set_read(socket_method, socket_read);
    BIO_meth_set_ctrl(socket_method, socket_control);
}

// Which authorities to trust.

void scritto_tls_trust_free(uint64_t handle) {
    Trust *t = trust_of(handle);
    if (!t) return;
    SSL_CTX_free(t->settings);
    sk_X509_pop_free(t->refused, X509_free);
    OPENSSL_free(t);
}

static int check_certificate(int is_good, X509_STORE_CTX *check) {
    SSL *ssl = X509_STORE_CTX_get_ex_data(check, SSL_get_ex_data_X509_STORE_CTX_idx());
    STACK_OF(X509) *refused = ((Session *)SSL_get_app_data(ssl))->refused;
    X509 *certificate = X509_STORE_CTX_get_current_cert(check);
    for (int i = 0; is_good && certificate && i < sk_X509_num(refused); i++) {
        if (X509_cmp(certificate, sk_X509_value(refused, i)) != 0) continue;
        X509_STORE_CTX_set_error(check, X509_V_ERR_CERT_REJECTED);
        return 0;
    }
    return is_good;
}

// Trusts nobody yet.
uint64_t scritto_tls_trust_new(void) {
    static CRYPTO_ONCE once = CRYPTO_ONCE_STATIC_INIT;
    if (!CRYPTO_THREAD_run_once(&once, make_socket_method) || !socket_method) return 0;
    Trust *t = OPENSSL_zalloc(sizeof *t);
    if (!t) return 0;
    uint64_t handle = (uint64_t)(uintptr_t)t;
    t->refused = sk_X509_new_null();
    t->settings = SSL_CTX_new(TLS_client_method());
    if (!t->refused || !t->settings || !SSL_CTX_set_min_proto_version(t->settings, TLS1_2_VERSION) ||
        !SSL_CTX_set_cipher_list(t->settings, TLS_1_2_CIPHERS)) {
        scritto_tls_trust_free(handle);
        return 0;
    }
    SSL_CTX_set_options(t->settings, SSL_OP_NO_RENEGOTIATION | SSL_OP_NO_COMPRESSION);
    SSL_CTX_set_mode(t->settings, SSL_MODE_ENABLE_PARTIAL_WRITE | SSL_MODE_ACCEPT_MOVING_WRITE_BUFFER);
    SSL_CTX_set_session_cache_mode(t->settings, SSL_SESS_CACHE_OFF);
    SSL_CTX_set_verify(t->settings, SSL_VERIFY_PEER, check_certificate);
    return handle;
}

// Trusts every certificate of a PEM file. One that OpenSSL can't read is left out.
void scritto_tls_trust_pem(uint64_t handle, const uint8_t *pem, size_t length) {
    BIO *file = length <= INT32_MAX ? BIO_new_mem_buf(pem, (int)length) : NULL;
    while (file) {
        ERR_clear_error();
        X509 *certificate = PEM_read_bio_X509(file, NULL, NULL, NULL);
        if (certificate) X509_STORE_add_cert(SSL_CTX_get_cert_store(trust_of(handle)->settings), certificate);
        else if (ERR_GET_REASON(ERR_peek_last_error()) == PEM_R_NO_START_LINE) break;
        X509_free(certificate);
    }
    BIO_free(file);
}

// With `only_authorities`, a certificate that isn't its own issuer's or can't issue others is left out.
void scritto_tls_trust_certificate(uint64_t handle, const uint8_t *der, size_t length, int32_t only_authorities) {
    X509 *certificate = d2i_X509(NULL, &der, (long)length);
    if (certificate && (!only_authorities || (X509_check_ca(certificate) == 1 && X509_self_signed(certificate, 0) == 1)))
        X509_STORE_add_cert(SSL_CTX_get_cert_store(trust_of(handle)->settings), certificate);
    X509_free(certificate);
}

// Never trusts this one, wherever it is in a server's chain.
void scritto_tls_trust_refuse(uint64_t handle, const uint8_t *der, size_t length) {
    X509 *certificate = d2i_X509(NULL, &der, (long)length);
    if (certificate && !sk_X509_push(trust_of(handle)->refused, certificate)) X509_free(certificate);
}

// One secure connection.

// Wipes the keys. The socket stays open.
void scritto_tls_free(uint64_t handle) {
    Session *s = session_of(handle);
    if (!s) return;
    SSL_free(s->ssl);
    sk_X509_pop_free(s->refused, X509_free);
    OPENSSL_free(s);
}

static int expect(SSL *ssl, const char *host) {
    ASN1_OCTET_STRING *address = a2i_IPADDRESS(host);
    int is_address = address != NULL;
    ASN1_OCTET_STRING_free(address);
    X509_VERIFY_PARAM *rules = SSL_get0_param(ssl);
    X509_VERIFY_PARAM_set_hostflags(rules, X509_CHECK_FLAG_NEVER_CHECK_SUBJECT | X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS);
    if (is_address) return X509_VERIFY_PARAM_set1_ip_asc(rules, host);
    return X509_VERIFY_PARAM_set1_host(rules, host, 0) && SSL_set_tlsext_host_name(ssl, host);
}

// For a socket that doesn't block. `host` is the name or IP address that the certificate must have. `protocol` may name
// what is spoken inside, such as "http/1.1".
uint64_t scritto_tls_open(uint64_t trust, int32_t socket, const uint8_t *host, size_t host_length, const uint8_t *protocol, size_t protocol_length) {
    char name[256];
    unsigned char offer[32];
    if (host_length == 0 || host_length >= sizeof name || memchr(host, 0, host_length) || protocol_length >= sizeof offer) return 0;
    memcpy(name, host, host_length);
    name[host_length] = 0;
    Session *s = OPENSSL_zalloc(sizeof *s);
    if (!s) return 0;
    uint64_t handle = (uint64_t)(uintptr_t)s;
    s->socket = socket;
    s->refused = X509_chain_up_ref(trust_of(trust)->refused);
    s->ssl = SSL_new(trust_of(trust)->settings);
    BIO *bio = s->ssl ? BIO_new(socket_method) : NULL;
    if (bio) {
        BIO_set_data(bio, s);
        BIO_set_init(bio, 1);
        SSL_set_bio(s->ssl, bio, bio);
        SSL_set_app_data(s->ssl, s);
        SSL_set_connect_state(s->ssl);
    }
    offer[0] = (unsigned char)protocol_length;
    if (protocol_length) memcpy(offer + 1, protocol, protocol_length);
    if (!bio || !s->refused || !expect(s->ssl, name) ||
        (protocol_length && SSL_set_alpn_protos(s->ssl, offer, (unsigned)protocol_length + 1) != 0)) {
        scritto_tls_free(handle);
        return 0;
    }
#ifdef SO_NOSIGPIPE
    int yes = 1;
    setsockopt(socket, SOL_SOCKET, SO_NOSIGPIPE, &yes, sizeof yes);
#endif
    return handle;
}

static int32_t after(Session *s, int answer) {
    if (answer > 0) return DONE;
    switch (SSL_get_error(s->ssl, answer)) {
    case SSL_ERROR_WANT_READ: return WANTS_READ;
    case SSL_ERROR_WANT_WRITE: return WANTS_WRITE;
    case SSL_ERROR_ZERO_RETURN: return ENDED;
    default: return s->is_cut_off ? CUT_OFF : FAILED;
    }
}

int32_t scritto_tls_shake_hands(uint64_t handle) {
    ERR_clear_error();
    return after(session_of(handle), SSL_do_handshake(session_of(handle)->ssl));
}

// How many bytes it read, or what it needs first.
int64_t scritto_tls_read(uint64_t handle, uint8_t *to, size_t room) {
    size_t moved = 0;
    ERR_clear_error();
    int32_t what = after(session_of(handle), SSL_read_ex(session_of(handle)->ssl, to, room, &moved));
    return what == DONE ? (int64_t)moved : what;
}

// How many bytes it wrote, or what it needs first; then call it again with the same bytes.
int64_t scritto_tls_write(uint64_t handle, const uint8_t *from, size_t length) {
    size_t moved = 0;
    ERR_clear_error();
    int32_t what = after(session_of(handle), SSL_write_ex(session_of(handle)->ssl, from, length, &moved));
    return what == DONE ? (int64_t)moved : what;
}

// Tells the server that nothing follows, if the socket takes it at once.
void scritto_tls_say_goodbye(uint64_t handle) {
    ERR_clear_error();
    SSL_shutdown(session_of(handle)->ssl);
}

static int32_t why_refused(long result) {
    switch (result) {
    case X509_V_ERR_UNABLE_TO_GET_ISSUER_CERT:
    case X509_V_ERR_UNABLE_TO_GET_ISSUER_CERT_LOCALLY:
    case X509_V_ERR_UNABLE_TO_VERIFY_LEAF_SIGNATURE:
    case X509_V_ERR_DEPTH_ZERO_SELF_SIGNED_CERT:
    case X509_V_ERR_SELF_SIGNED_CERT_IN_CHAIN:
    case X509_V_ERR_CERT_REJECTED:
    case X509_V_ERR_CERT_UNTRUSTED: return UNKNOWN_ISSUER;
    case X509_V_ERR_HOSTNAME_MISMATCH:
    case X509_V_ERR_IP_ADDRESS_MISMATCH: return WRONG_NAME;
    case X509_V_ERR_CERT_HAS_EXPIRED: return EXPIRED;
    case X509_V_ERR_CERT_NOT_YET_VALID: return NOT_YET_VALID;
    default: return BAD_CERTIFICATE;
    }
}

// Why the last call failed, and OpenSSL's words for it. Ask it right after that call, on the same thread.
int32_t scritto_tls_why(uint64_t handle, uint8_t *words, size_t room, uint64_t *length) {
    long result = SSL_get_verify_result(session_of(handle)->ssl);
    unsigned long error = ERR_peek_error();
    const char *text = result != X509_V_OK ? X509_verify_cert_error_string(result) : ERR_reason_error_string(error);
    if (!text) text = "unknown";
    *length = strlen(text) < room ? strlen(text) : room;
    memcpy(words, text, *length);
    if (result != X509_V_OK) return why_refused(result);
    switch (ERR_GET_LIB(error) == ERR_LIB_SSL ? ERR_GET_REASON(error) : 0) {
    // A server that knows no version or cipher that is still safe may say either.
    case SSL_R_TLSV1_ALERT_PROTOCOL_VERSION:
    case SSL_R_SSLV3_ALERT_HANDSHAKE_FAILURE:
    case SSL_R_UNSUPPORTED_PROTOCOL: return OLD_TLS;
    default: return OTHER;
    }
}
