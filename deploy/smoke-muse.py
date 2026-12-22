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
            if data.get('prompt') == 'workbench multiple reference smoke':
                images = data.get('images', [])
                if len(images) != 2 or not all(image.startswith('data:image/png;base64,') for image in images):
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

    def call(path, bearer=token, data=None, expected=200, method=None, extra_headers=None):
        headers = {'Authorization': 'Bearer ' + bearer}
        headers.update(extra_headers or {})
        if data is not None:
            headers['Content-Type'] = 'application/json'
            data = json.dumps(data).encode()
        try:
            response = urlopen(Request(base + path, data=data, headers=headers, method=method), timeout=20)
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

    # Promotional credit must neither admit a video nor subsidize its settlement.
    admin('users/' + str(owner_id) + '/bonus-balance', {'operation': 'set', 'balance': 10})
    admin('users/' + str(owner_id) + '/balance', {'operation': 'subtract', 'balance': 2})
    call('/v1/videos', other['key'], body, expected=400)
    admin('users/' + str(owner_id) + '/balance', {'operation': 'set', 'balance': 0.01})
    call('/v1/videos/generations', other['key'], body, expected=400)
    admin('users/' + str(owner_id) + '/balance', {'operation': 'set', 'balance': 2})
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
    wallet = call('/api/v1/admin/users/' + str(owner_id))['data']
    assert abs(wallet['bonus_balance'] - 10) < 0.000001, wallet['bonus_balance']

    import uuid
    import base64
    workbench = '/api/v1/video-workbench'
    project_id, shot_id = str(uuid.uuid4()), str(uuid.uuid4())
    project = {'id': project_id, 'name': 'Storyboard smoke', 'revision': 0, 'shots': [
        {'id': shot_id, 'name': 'Opening', 'prompt': 'a blue paper boat', 'duration': 4,
         'aspect_ratio': '16:9', 'resolution': '720p'}]}
    project = call(workbench + '/projects/' + project_id, data=project, method='PUT')['data']
    assert project['revision'] == 1
    stale = dict(project)
    project['name'] = 'Saved storyboard'
    project = call(workbench + '/projects/' + project_id, data=project, method='PUT')['data']
    call(workbench + '/projects/' + project_id, data=stale, method='PUT', expected=409)
    assert call(workbench + '/projects')['data'][0]['name'] == 'Saved storyboard'
    assert call(workbench + '/estimate?key_id=' + str(other['id']))['data']['720p'] == 0.02

    png = base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=')
    boundary = 'workbench-upload-boundary'
    multipart = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="reference.png"\r\nContent-Type: image/png\r\n\r\n'.encode() + png + f'\r\n--{boundary}--\r\n'.encode())
    request = Request(base + workbench + '/assets', data=multipart, headers={
        'Authorization': 'Bearer ' + token, 'Content-Type': 'multipart/form-data; boundary=' + boundary})
    with urlopen(request, timeout=20) as response:
        asset = json.load(response)['data']
    assert asset['size_bytes'] == len(png) and 'content' not in asset
    with urlopen(Request(base + workbench + '/assets/' + asset['id'] + '/content', headers={'Authorization': 'Bearer ' + token}), timeout=20) as response:
        assert response.read() == png

    admin('users', {'email': 'workbench-owner@example.com', 'password': 'WorkbenchSmoke-834829!', 'role': 'user', 'balance': 1, 'concurrency': 1})
    secondary_token = call('/api/v1/auth/login', data={'email': 'workbench-owner@example.com', 'password': 'WorkbenchSmoke-834829!'})['data']['access_token']
    assert call(workbench + '/projects', secondary_token)['data'] == []
    assert call(workbench + '/assets', secondary_token)['data'] == []
    assert call(workbench + '/history', secondary_token)['data'] == []
    call(workbench + '/assets/' + asset['id'] + '/content', secondary_token, expected=404)
    call(workbench + '/estimate?key_id=' + str(other['id']), secondary_token, expected=404)
    call(workbench + '/projects/' + project_id, secondary_token, stale, method='PUT', expected=409)

    with urlopen(request, timeout=20) as response:
        second_asset = json.load(response)['data']
    project['shots'][0]['asset_ids'] = [asset['id'], second_asset['id']]
    project = call(workbench + '/projects/' + project_id, data=project, method='PUT')['data']
    storyboard_body = {**body, 'prompt': 'workbench multiple reference smoke', 'duration': 4, 'asset_ids': [asset['id'], second_asset['id']]}
    headers = {'X-Video-Project-ID': project_id, 'X-Video-Shot-ID': shot_id}
    created = call('/v1/videos', other['key'], storyboard_body, extra_headers=headers)
    call('/v1/videos', other['key'], storyboard_body, extra_headers=headers, expected=429)
    for _ in range(32):
        records = call(workbench + '/history?project_id=' + project_id)['data']
        if records and records[0]['response']['status'] == 'completed':
            break
        time.sleep(1)
    record = records[0]
    assert record['id'] == created['id'] and record['shot_id'] == shot_id
    assert record['request']['asset_ids'] == [asset['id'], second_asset['id']] and 'data:image' not in json.dumps(record)
    assert abs(record['billed_cost'] - 0.08) < 0.000001
    profile = call('/api/v1/user/profile')['data']
    assert abs(profile['balance'] - 1.20) < 0.000001, profile['balance']
    wallet = call('/api/v1/admin/users/' + str(owner_id))['data']
    assert abs(wallet['bonus_balance'] - 10) < 0.000001, wallet['bonus_balance']
    call(workbench + '/assets/' + asset['id'], method='DELETE')
    call(workbench + '/assets/' + second_asset['id'], method='DELETE')
    call(workbench + '/projects/' + project_id, method='DELETE')
    assert call(workbench + '/projects')['data'] == []
    assert any(row['id'] == created['id'] for row in call(workbench + '/history')['data'])
    print('Workbench smoke passed: projects, revisions, private image upload, owner isolation, shot tasks, history and estimates')
    print('Muse smoke passed: group/account/keys, background settlement, owner isolation, downloads, and failure without charges')


if __name__ == '__main__':
    import sys

    if sys.argv[1] == 'serve':
        serve()
    else:
        smoke(*sys.argv[2:])
