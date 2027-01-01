"""Use only the local native API with a service-owned certificate and bounded JSON."""
import http.client
import json
import ssl


class SatisfactoryAPIError(Exception):
    def __init__(self, code):
        # Native error messages may contain credentials or request bodies.
        self.code = code if isinstance(code, str) and len(code) < 80 else 'invalid_response'
        super().__init__('SATISFACTORY_API_UNAVAILABLE')


class SatisfactoryAPI:
    def __init__(self, port, certificate, token=''):
        self.port, self.token = port, token
        self.context = ssl.create_default_context(cadata=certificate)
        if not self.context.check_hostname or self.context.verify_mode != ssl.CERT_REQUIRED:
            raise SatisfactoryAPIError('tls_required')

    def call(self, function, data=None, token=None):
        allowed = {'HealthCheck', 'PasswordlessLogin', 'PasswordLogin', 'ClaimServer',
                   'RunCommand', 'QueryServerState', 'RenameServer', 'SetClientPassword',
                   'SetAdminPassword', 'CreateNewGame', 'SetAutoLoadSessionName', 'SaveGame', 'Shutdown'}
        if function not in allowed:
            raise SatisfactoryAPIError('function_not_allowed')
        connection = http.client.HTTPSConnection('localhost', self.port, context=self.context, timeout=5)
        headers = {'Content-Type': 'application/json'}
        authorization = self.token if token is None else token
        if authorization:
            headers['Authorization'] = 'Bearer ' + authorization
        try:
            connection.request('POST', '/api/v1/', json.dumps({'function':function, 'data':data or {}}), headers)
            response = connection.getresponse()
            raw = response.read(1048577)
            if len(raw) > 1048576:
                raise SatisfactoryAPIError('response_too_large')
            value = json.loads(raw) if raw else {}
            if not isinstance(value, dict) or response.status not in (200, 201, 202, 204):
                raise SatisfactoryAPIError(function + '_http_' + str(response.status))
            if value.get('errorCode'):
                raise SatisfactoryAPIError(value['errorCode'])
            result = value.get('data', {})
            if result is None:
                return {}
            if not isinstance(result, dict):
                raise SatisfactoryAPIError('invalid_response')
            return result
        finally:
            connection.close()
