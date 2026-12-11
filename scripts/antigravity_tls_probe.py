#!/usr/bin/env python3
"""Loopback CONNECT observer. Relays TLS unchanged; never decrypts application data."""
import argparse
import datetime
import itertools
import json
import os
import select
import socket
import socketserver
import threading


class Cursor:
    def __init__(self, data):
        self.data, self.offset = data, 0

    def take(self, size):
        if size < 0 or self.offset + size > len(self.data):
            raise ValueError('incomplete vector')
        result = self.data[self.offset:self.offset + size]
        self.offset += size
        return result

    def number(self, size):
        return int.from_bytes(self.take(size), 'big')

    def vector(self, width):
        return self.take(self.number(width))


def numbers(data):
    if len(data) % 2:
        raise ValueError('odd vector length')
    return [int.from_bytes(data[i:i + 2], 'big') for i in range(0, len(data), 2)]


def parse_client_hello(data):
    """Return only public protocol metadata, or None for incomplete/invalid input."""
    try:
        records, handshake = Cursor(data), bytearray()
        while records.offset < len(data):
            kind = records.number(1)
            records.take(2)
            length = records.number(2)
            if kind != 22 or length > 18432:
                return None
            handshake.extend(records.take(length))
            if len(handshake) < 4:
                continue
            if handshake[0] != 1:
                return None
            expected = int.from_bytes(handshake[1:4], 'big') + 4
            if expected > 65536:
                return None
            if len(handshake) >= expected:
                break
        else:
            return None
        body = Cursor(handshake[4:expected])
        result = {'legacy_version': body.number(2)}
        body.take(32)  # Never retain random, session ID, SNI, tickets, or key shares.
        body.vector(1)
        result['cipher_suites'] = numbers(body.vector(2))
        body.vector(1)
        extensions = Cursor(body.vector(2))
        result.update(extensions=[], alpn=[], supported_versions=[], supported_groups=[])
        while extensions.offset < len(extensions.data):
            kind = extensions.number(2)
            value = Cursor(extensions.vector(2))
            result['extensions'].append(kind)
            if kind == 16:
                protocols = Cursor(value.vector(2))
                while protocols.offset < len(protocols.data):
                    # Only recognized protocol names are published.
                    protocol = bytes(protocols.vector(1))
                    result['alpn'].append(protocol.decode() if protocol in (b'h2', b'http/1.1') else 'other')
            elif kind == 43:
                result['supported_versions'] = numbers(value.vector(1))
            elif kind == 10:
                result['supported_groups'] = numbers(value.vector(2))
        if body.offset != len(body.data):
            return None
        return result
    except (ValueError, IndexError):
        return None


class ConnectHandler(socketserver.BaseRequestHandler):
    def handle(self):
        remote = None
        connection = next(self.server.ids)
        try:
            header = bytearray()
            while not header.endswith(b'\r\n\r\n'):
                chunk = self.request.recv(1)
                if not chunk or len(header) >= 8192:
                    return
                header.extend(chunk)
            line = bytes(header).split(b'\r\n', 1)[0].decode('ascii')
            method, authority, version = line.split(' ')
            host, port_text = authority.rsplit(':', 1)
            target = (host.lower(), int(port_text))
            if method != 'CONNECT' or version not in ('HTTP/1.0', 'HTTP/1.1') or target not in self.server.allowed:
                self.request.sendall(b'HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n')
                return
            header.clear()
            remote = socket.create_connection(target, timeout=20)
            remote.settimeout(None)
            self.request.sendall(b'HTTP/1.1 200 Connection Established\r\n\r\n')
            base = {'connection': connection, 'host': target[0], 'port': target[1]}
            self.server.emit(dict(base, event='connected'))
            first, inspected = bytearray(), False
            while True:
                ready, _, _ = select.select([self.request, remote], [], [])
                for source in ready:
                    data = source.recv(65536)
                    if not data:
                        return
                    if source is self.request and not inspected:
                        first.extend(data)
                        parsed = parse_client_hello(first)
                        if parsed is not None:
                            self.server.emit(dict(base, event='client_hello', **parsed))
                            inspected = True
                        elif len(first) >= 65536:
                            self.server.emit(dict(base, event='unparsed_client_hello'))
                            inspected = True
                        if inspected:
                            first.clear()
                    destination = remote if source is self.request else self.request
                    destination.sendall(data)
        except (OSError, ValueError):
            self.server.emit({'connection': connection, 'event': 'tunnel_error'})
        finally:
            if remote is not None:
                remote.close()


class Observer(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def make_server(port, allowed, emit):
    server = Observer(('127.0.0.1', port), ConnectHandler)
    server.allowed, server.emit, server.ids = set(allowed), emit, itertools.count(1)
    return server


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--port', type=int, default=18443)
    parser.add_argument('--allow-host', action='append', required=True, help='Exact hostname; only port 443 is allowed')
    parser.add_argument('--output', required=True, help='New JSONL output file (must not already exist)')
    args = parser.parse_args()
    lock = threading.Lock()
    fd = os.open(args.output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'w') as output:
        def emit(event):
            event['time_utc'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
            with lock:
                output.write(json.dumps(event) + '\n')
                output.flush()
        with make_server(args.port, {(h.lower(), 443) for h in args.allow_host}, emit) as server:
            print(f'CONNECT observer listening on 127.0.0.1:{server.server_address[1]}', flush=True)
            try:
                server.serve_forever()
            except KeyboardInterrupt:
                pass


if __name__ == '__main__':
    main()
