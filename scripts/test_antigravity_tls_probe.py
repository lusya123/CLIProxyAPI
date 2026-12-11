import json
import socket
import ssl
import threading
import unittest

import antigravity_tls_probe as probe


def hello():
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    context.set_alpn_protocols(['h2', 'http/1.1'])
    incoming, outgoing = ssl.MemoryBIO(), ssl.MemoryBIO()
    client = context.wrap_bio(incoming, outgoing, server_side=False, server_hostname='private.example')
    try:
        client.do_handshake()
    except ssl.SSLWantReadError:
        pass
    return outgoing.read()


class ProbeTests(unittest.TestCase):
    def test_client_hello_reports_protocols_without_sni_random_or_ticket(self):
        result = probe.parse_client_hello(hello())
        self.assertIsNotNone(result)
        self.assertEqual(result['alpn'], ['h2', 'http/1.1'])
        self.assertIn(772, result['supported_versions'])
        self.assertTrue(result['cipher_suites'])
        self.assertNotIn('private.example', json.dumps(result))
        self.assertEqual(set(result), {'legacy_version', 'cipher_suites', 'extensions', 'alpn', 'supported_versions', 'supported_groups'})

    def test_partial_and_malformed_input_cannot_be_reported_as_a_valid_hello(self):
        wire = hello()
        self.assertIsNone(probe.parse_client_hello(wire[:20]))
        self.assertIsNone(probe.parse_client_hello(b'GET / HTTP/1.1\r\n\r\n'))
        # One handshake split across two TLS records.
        payload = wire[5:]
        first = wire[:3] + (17).to_bytes(2, 'big') + payload[:17]
        second = wire[:3] + len(payload[17:]).to_bytes(2, 'big') + payload[17:]
        result = probe.parse_client_hello(first + second)
        self.assertIsNotNone(result)
        self.assertEqual(result['alpn'], ['h2', 'http/1.1'])

    def test_connect_tunnel_preserves_encrypted_bytes_and_redacts_proxy_headers(self):
        upstream = socket.socket()
        upstream.bind(('127.0.0.1', 0))
        upstream.listen(1)
        received = []
        def respond():
            conn, _ = upstream.accept()
            with conn:
                data = conn.recv(65536)
                received.append(data)
                conn.sendall(b'opaque-encrypted-response')
            upstream.close()
        thread = threading.Thread(target=respond)
        thread.start()
        events = []
        server = probe.make_server(0, {upstream.getsockname()}, events.append)
        worker = threading.Thread(target=server.serve_forever)
        worker.start()
        wire = hello()
        try:
            with socket.create_connection(server.server_address) as client:
                client.sendall(('CONNECT 127.0.0.1:%d HTTP/1.1\r\nProxy-Authorization: secret-value\r\n\r\n' % upstream.getsockname()[1]).encode())
                self.assertTrue(client.recv(4096).startswith(b'HTTP/1.1 200'))
                client.sendall(wire)
                self.assertEqual(client.recv(4096), b'opaque-encrypted-response')
            thread.join(2)
            self.assertEqual(received, [wire])
        finally:
            server.shutdown(); server.server_close(); worker.join(2)
        serialized = json.dumps(events)
        self.assertNotIn('secret-value', serialized)
        self.assertNotIn('private.example', serialized)
        self.assertTrue(any(e.get('event') == 'client_hello' for e in events))


if __name__ == '__main__':
    unittest.main()
