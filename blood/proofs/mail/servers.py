"""Test mail servers for proof 1, on OpenSSL. Prints "NAME PORT" for each and runs until stopped."""
import socket, ssl, subprocess, sys, threading, time
from pathlib import Path

folder = Path(sys.argv[1])


def openssl(*arguments):
    subprocess.run(["openssl", *arguments], cwd=folder, check=True, capture_output=True)


def certificate(name, key, subject, dates=None, issuer="ca"):
    kind = ["-newkey", "rsa:2048"] if key == "rsa" else ["-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256"]
    openssl("req", *kind, "-nodes", "-keyout", f"{name}.key", "-out", f"{name}.csr", "-subj", f"/CN={subject}")
    (folder / f"{name}.ext").write_text(
        f"subjectAltName=DNS:{subject}\nextendedKeyUsage=serverAuth\nkeyUsage=digitalSignature\nbasicConstraints=CA:FALSE\n")
    if dates:
        (folder / "index.txt").write_text("")
        (folder / "ca.cnf").write_text("[ca]\ndefault_ca=d\n[d]\ndatabase=index.txt\nnew_certs_dir=.\ndefault_md=sha256\npolicy=p\nrand_serial=yes\n[p]\ncommonName=supplied\n")
        openssl("ca", "-batch", "-config", "ca.cnf", "-in", f"{name}.csr", "-cert", f"{issuer}.pem", "-keyfile", f"{issuer}.key", "-notext",
                "-startdate", dates[0], "-enddate", dates[1], "-extfile", f"{name}.ext", "-out", f"{name}.pem")
        return
    openssl("x509", "-req", "-in", f"{name}.csr", "-CA", f"{issuer}.pem", "-CAkey", f"{issuer}.key", "-CAcreateserial",
            "-days", "3650", "-extfile", f"{name}.ext", "-out", f"{name}.pem")


for authority in ("ca", "stranger"):
    openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", f"{authority}.key", "-out", f"{authority}.pem", "-days", "3650",
            "-subj", f"/CN={authority}", "-addext", "keyUsage=critical,keyCertSign", "-addext", "basicConstraints=critical,CA:TRUE")
certificate("rsa", "rsa", "localhost")
certificate("ec", "ec", "localhost")
certificate("wrong-name", "ec", "mail.example.test")
certificate("expired", "ec", "localhost", dates=("20200101000000Z", "20210101000000Z"))
certificate("unknown", "ec", "localhost", issuer="stranger")


def serve(name, certificate_name, starts_later=False, version=None, is_silent=False, drops=False):
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(folder / f"{certificate_name}.pem", folder / f"{certificate_name}.key")
    if version:
        context.minimum_version = context.maximum_version = version
    else:
        context.minimum_version = ssl.TLSVersion.TLSv1_3
    listener = socket.create_server(("127.0.0.1", 0))
    print(name, listener.getsockname()[1], flush=True)

    def answer(plain):
        try:
            if is_silent:
                time.sleep(30)
            if drops:
                return
            if starts_later:
                plain.sendall(b"* OK [CAPABILITY IMAP4rev1 STARTTLS] Test server ready\r\n")
                plain.recv(100)
                # Something slipped in before TLS starts must not be read as sent inside it.
                plain.sendall(b"A1 OK go on\r\n" + (b"* BAD slipped in\r\n" if name == "starttls-injected" else b""))
                time.sleep(0.1)
            with context.wrap_socket(plain, server_side=True) as secure:
                if starts_later:
                    secure.recv(100)
                    secure.sendall(b"* CAPABILITY IMAP4rev1 AUTH=PLAIN\r\n")
                else:
                    secure.sendall(b"* OK Test server ready\r\n")
        except (OSError, ssl.SSLError):
            pass
        finally:
            plain.close()

    def loop():
        while True:
            threading.Thread(target=answer, args=(listener.accept()[0],), daemon=True).start()

    threading.Thread(target=loop, daemon=True).start()


serve("direct-rsa", "rsa")
serve("direct-ec", "ec")
serve("starttls", "ec", starts_later=True)
serve("starttls-injected", "ec", starts_later=True)
serve("wrong-name", "wrong-name")
serve("expired", "expired")
serve("unknown-issuer", "unknown")
serve("tls-1.2-only", "ec", version=ssl.TLSVersion.TLSv1_2)
serve("starttls-1.2-only", "ec", starts_later=True, version=ssl.TLSVersion.TLSv1_2)
serve("silent", "ec", is_silent=True)
serve("drops", "ec", drops=True)
print("ready", flush=True)
time.sleep(600)
