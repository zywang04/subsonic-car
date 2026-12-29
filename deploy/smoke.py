"""Linux CI: exercise an image without any real library, account or host data."""
import http.client
import http.cookies
import json
import re
import secrets
import ssl
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path


def docker(*args):
    # Never echo CLI output, pairing codes, session cookies or revoke arguments.
    result = subprocess.run(['docker', *args], capture_output=True, text=True, timeout=60)
    if result.returncode:
        raise RuntimeError('Docker operation failed: ' + args[0])
    return result.stdout.strip()


class Proxy(BaseHTTPRequestHandler):
    """Ephemeral TLS terminator for a loopback-only container port."""
    def log_message(self, *args):
        pass

    def do_GET(self):
        upstream = http.client.HTTPConnection('127.0.0.1', self.server.upstream, timeout=5)
        try:
            body = self.rfile.read(int(self.headers.get('Content-Length', '0')))
            upstream.request(self.command, self.path, body, dict(self.headers))
            response = upstream.getresponse()
            self.send_response(response.status)
            for key in ['Content-Type', 'Set-Cookie']:
                if response.getheader(key):
                    self.send_header(key, response.getheader(key))
            self.end_headers()
            self.wfile.write(response.read())
        finally:
            upstream.close()

    do_POST = do_GET


def verify(proxy, trust, start, cli):
    origin = f'https://127.0.0.1:{proxy.server_port}'
    cookie = ''

    def request(path, expected, data=None):
        client = http.client.HTTPSConnection('127.0.0.1', proxy.server_port, context=trust, timeout=10)
        try:
            headers = {'Origin': origin, 'Content-Type': 'application/json'}
            if cookie:
                headers['Cookie'] = cookie
            client.request('POST' if data else 'GET', path, json.dumps(data) if data else None, headers)
            response = client.getresponse()
            if response.status != expected:
                raise RuntimeError(f'{path}: expected {expected}, got {response.status}')
            return response.read(), response.getheader('Set-Cookie')
        finally:
            client.close()

    proxy.upstream = start(origin)
    if b'<div id="app"' not in request('/', 200)[0]:
        raise RuntimeError('missing embedded UI')
    request('/healthz', 200)
    request('/readyz', 200)
    request('/api/library/check', 401)
    request('/media/audio', 401)
    code = re.search(r'[0-9]{8}', cli('pair'))
    if not code:
        raise RuntimeError('no pairing code')
    _, header = request('/api/pair', 204, {'code': code.group()})
    session = http.cookies.SimpleCookie(header)['__Host-sc_session']
    if not (session['secure'] and session['httponly'] and session['samesite'].lower() == 'strict'
            and session['path'] == '/' and not session['domain']):
        raise RuntimeError('unsafe cookie')
    cookie = session.key + '=' + session.value
    device = json.loads(request('/api/session', 200)[0])['deviceId']
    request('/api/library/check', 409)  # authorized but deliberately unconfigured
    proxy.upstream = start(origin)
    if json.loads(request('/api/session', 200)[0])['deviceId'] != device:
        raise RuntimeError('session not preserved')
    cli('revoke', device)
    request('/api/session', 401)
    proxy.upstream = start(origin)
    request('/api/session', 401)
    request('/media/audio', 401)
    print('HTTPS, authorization, volume recreation and revocation OK')


def smoke(image, arch):
    if docker('image', 'inspect', '-f', '{{.Os}}/{{.Architecture}} {{.Config.User}}', image) != f'linux/{arch} 10001:10001':
        raise RuntimeError('unexpected image platform or user')
    name = 'sc-ci-' + secrets.token_hex(8)
    volume = name + '-data'
    running = False

    def stop():
        nonlocal running
        if running:
            docker('stop', '-t', '10', name)
            docker('rm', name)
            running = False

    def start(origin):
        nonlocal running
        stop()
        docker('run', '-d', '--name', name, '--read-only', '--cap-drop=ALL',
               '--security-opt=no-new-privileges:true', '--health-interval=2s',
               '-p', '127.0.0.1::8080', '-v', volume + ':/data', '-e', 'PUBLIC_ORIGIN=' + origin, image)
        running = True
        for _ in range(30):
            if docker('inspect', '-f', '{{.State.Health.Status}}', name) == 'healthy':
                break
            time.sleep(1)
        else:
            raise RuntimeError('healthcheck did not pass')
        return int(docker('port', name, '8080/tcp').split(':')[-1])

    def cli(*args):
        return docker('exec', name, '/subsonic-car', *args)

    docker('volume', 'create', volume)
    try:
        with tempfile.TemporaryDirectory() as folder, HTTPServer(('127.0.0.1', 0), Proxy) as proxy:
            cert, key = Path(folder)/'cert.pem', Path(folder)/'key.pem'
            subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
                            '-subj', '/CN=localhost', '-addext', 'subjectAltName=IP:127.0.0.1',
                            '-keyout', key, '-out', cert], capture_output=True, check=True)
            ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            ctx.load_cert_chain(cert, key)
            proxy.socket = ctx.wrap_socket(proxy.socket, server_side=True)
            thread = threading.Thread(target=proxy.serve_forever, daemon=True)
            thread.start()
            try:
                verify(proxy, ssl.create_default_context(cafile=str(cert)), start, cli)
            finally:
                proxy.shutdown()
                thread.join()
    finally:
        try:
            stop()
        finally:
            docker('volume', 'rm', volume)


if __name__ == '__main__':
    smoke(*sys.argv[1:])
