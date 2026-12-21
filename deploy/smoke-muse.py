import json
import ssl
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def serve():
    tasks = {}

    class Muse(BaseHTTPRequestHandler):
        def authorized(self):
            return self.headers.get('Authorization') == 'Bearer smoke-muse-upstream'

        def reply(self, status, body, content_type='application/json'):
            if isinstance(body, dict):
                body = json.dumps(body).encode()
            self.send_response(status)
            self.send_header('Content-Type', content_type)
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_POST(self):
            if not self.authorized() or self.path != '/v1/videos':
                self.reply(403, {})
                return
            data = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
            if data.get('model') != 'muse-video-2.0':
                self.reply(400, {'error': {'code': 'invalid_request'}})
                return
            task_id = 'upstream_' + str(len(tasks) + 1)
            tasks[task_id] = {'seconds': data.get('duration', 6), 'failed': data['prompt'] == 'fail', 'polled': 0}
            self.reply(200, {'id': task_id, 'task_id': task_id, 'status': 'queued', 'progress': 10})

        def do_GET(self):
            if not self.authorized():
                self.reply(403, {})
                return
            if self.path == '/v1/models':
                self.reply(200, {'data': [{'id': 'muse-video-2.0'}]})
                return
            parts = self.path.split('/')
            task_id = parts[3] if len(parts) >= 4 and parts[:3] == ['', 'v1', 'videos'] else ''
            task = tasks.get(task_id)
            if task is None:
                self.reply(404, {})
                return
            if self.path.endswith('/content'):
                self.reply(200, bytes.fromhex('00000018') + b'ftypmp42smoke', 'video/mp4')
                return
            task['polled'] += 1
            if task['polled'] == 1:
                self.reply(200, {'id': task_id, 'status': 'processing', 'phase': 'accepted', 'progress': 40})
            elif task['failed']:
                self.reply(200, {'id': task_id, 'status': 'failed', 'error_code': 'content_rejected'})
            else:
                self.reply(200, {'id': task_id, 'status': 'completed', 'video': {
                    'duration_ms': task['seconds'] * 1000, 'width': 1280, 'height': 720,
                    'url': 'https://upstream.invalid/private.mp4',
                }})

    httpd = HTTPServer(('0.0.0.0', 8443), Muse)
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain('/fixture/cert.pem', '/fixture/key.pem')
    httpd.socket = tls.wrap_socket(httpd.socket, server_side=True)
    httpd.serve_forever()


def smoke(base, token, upstream):
    import time

    def call(path, bearer=token, data=None, expected=200):
        headers = {'Authorization': 'Bearer ' + bearer}
        if data is not None:
            headers['Content-Type'] = 'application/json'
            data = json.dumps(data).encode()
        try:
            response = urlopen(Request(base + path, data=data, headers=headers), timeout=20)
        except HTTPError as error:
            response = error
        with response:
            body = response.read()
            assert response.status == expected, (path, response.status, body[:500])
            if response.headers.get_content_type() == 'video/mp4':
                return body
            return json.loads(body)

    def admin(path, body):
        response = call('/api/v1/admin/' + path, data=body)
        assert response['code'] == 0, (path, response)
        return response['data']

    # The Docker smoke admin and database are created for this run only.
    compliance = call('/api/v1/admin/compliance')['data']
    if compliance['required']:
        admin('compliance/accept', {'phrase': compliance['ack_phrase_en'], 'language': 'en'})
    owner_id = call('/api/v1/user/profile')['data']['id']
    admin('users/' + str(owner_id) + '/balance', {'operation': 'set', 'balance': 2})
    group = admin('groups', {'name': 'Muse smoke', 'platform': 'muse', 'rate_multiplier': 1})
    admin('accounts', {'name': 'Muse smoke upstream', 'platform': 'muse', 'type': 'apikey',
                       'credentials': {'base_url': upstream, 'api_key': 'smoke-muse-upstream'},
                       'group_ids': [group['id']], 'concurrency': 3, 'priority': 1})
    groups = call('/api/v1/groups/available')['data']
    assert any(item['id'] == group['id'] and item['platform'] == 'muse' for item in groups)

    def new_key(name, quota):
        return call('/api/v1/keys', data={'name': name, 'group_id': group['id'], 'quota': quota})['data']

    key = new_key('Muse primary', 0.72)
    other = new_key('Muse other', 1)
    bearer = key['key']
    assert call('/v1/models', bearer)['data'][0]['id'] == 'muse-video-2.0'

    body = {'model': 'muse-video-2.0', 'prompt': 'a blue paper boat'}
    first = call('/v1/videos', bearer, body)
    assert first['status'] == 'queued' and first['id'] == first['task_id']
    first_path = '/v1/videos/' + first['id']
    assert call(first_path + '/content', bearer, expected=409)['error']['code'] == 'video_not_ready'
    call(first_path, other['key'], expected=404)
    second = call('/v1/videos/generations', bearer, {**body, 'duration': 30, 'resolution': '1080p'})
    third = call('/v1/videos', other['key'], {**body, 'prompt': 'fail'})
    call('/v1/videos', bearer, body, expected=429)

    def get_key(key):
        return call('/api/v1/keys/' + str(key['id']))['data']

    # No downstream polling until both successful videos have been billed.
    for _ in range(32):
        if abs(get_key(key)['quota_used'] - 0.72) < 0.000001:
            break
        time.sleep(1)
    else:
        raise AssertionError('background settlement did not bill 6 and 30 seconds')

    for task, seconds, path in [(first, 6, first_path), (second, 30, '/v1/videos/generations/' + second['id'])]:
        status = call(path, bearer)
        assert status['status'] == 'completed' and status['video']['duration_ms'] == seconds * 1000
        assert status['url'] == '/v1/videos/' + task['id'] + '/content'
        assert 'upstream.invalid' not in json.dumps(status)
        assert b'ftypmp42' in call(path + '/content', bearer)
        assert b'ftypmp42' in call(path + '/content', bearer)
    third_path = '/v1/videos/' + third['id']
    for _ in range(18):
        failed = call(third_path, other['key'])
        if failed.get('status') == 'failed':
            break
        time.sleep(1)
    assert failed.get('status') == 'failed' and failed.get('error_code') == 'content_rejected', failed
    call(third_path + '/content', other['key'], expected=409)
    assert get_key(other)['quota_used'] == 0
    assert abs(get_key(key)['quota_used'] - 0.72) < 0.000001
    profile = call('/api/v1/user/profile')['data']
    assert abs(profile['balance'] - 1.28) < 0.000001, profile['balance']
    print('Muse smoke passed: group/account/keys, background settlement, owner isolation, downloads, and failure without charges')


if __name__ == '__main__':
    import sys

    if sys.argv[1] == 'serve':
        serve()
    else:
        smoke(*sys.argv[2:])
